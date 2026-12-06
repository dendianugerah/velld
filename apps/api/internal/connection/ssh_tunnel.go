package connection

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/dendianugerah/velld/internal/settings"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type SSHTunnel struct {
	server    string
	remote    string
	config    *ssh.ClientConfig
	client    *ssh.Client
	listener  *net.TCPListener
	closeOnce sync.Once
}

// NewSSHTunnel creates a new SSH tunnel configuration
func NewSSHTunnel(sshHost string, sshPort int, sshUsername, sshPassword, sshPrivateKey string, remoteHost string, remotePort int) (*SSHTunnel, error) {
	if err := settings.ValidateDataHost(sshHost, sshPort); err != nil {
		return nil, fmt.Errorf("invalid SSH jump host: %w", err)
	}
	if err := settings.ValidateDataHost(remoteHost, remotePort); err != nil {
		return nil, fmt.Errorf("invalid SSH destination: %w", err)
	}

	var authMethods []ssh.AuthMethod

	if sshPassword != "" {
		authMethods = append(authMethods, ssh.Password(sshPassword))
	}

	if sshPrivateKey != "" {
		signer, err := ssh.ParsePrivateKey([]byte(sshPrivateKey))
		if err != nil {
			return nil, fmt.Errorf("failed to parse private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}

	if len(authMethods) == 0 {
		return nil, fmt.Errorf("no SSH authentication method provided (password or private key required)")
	}

	verify, err := knownSSHHostKeys()
	if err != nil {
		return nil, err
	}
	hostKeys := ssh.SupportedAlgorithms().HostKeys
	ed25519Index := slices.Index(hostKeys, ssh.KeyAlgoED25519)
	hostKeys[0], hostKeys[ed25519Index] = hostKeys[ed25519Index], hostKeys[0]
	return &SSHTunnel{
		server: net.JoinHostPort(sshHost, strconv.Itoa(sshPort)),
		remote: net.JoinHostPort(remoteHost, strconv.Itoa(remotePort)),
		config: &ssh.ClientConfig{
			User: sshUsername, Auth: authMethods, HostKeyCallback: verify, HostKeyAlgorithms: hostKeys,
		},
	}, nil
}

func knownSSHHostKeys() (ssh.HostKeyCallback, error) {
	path := os.Getenv("VELLD_SSH_KNOWN_HOSTS")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("set VELLD_SSH_KNOWN_HOSTS to a trusted OpenSSH known_hosts file: %w", err)
		}
		path = filepath.Join(home, ".ssh", "known_hosts")
	}
	verify, err := knownhosts.New(path)
	if err != nil {
		return nil, fmt.Errorf("cannot load SSH known_hosts; set VELLD_SSH_KNOWN_HOSTS to an OpenSSH file with the jump host key verified out of band: %w", err)
	}
	return func(host string, addr net.Addr, key ssh.PublicKey) error {
		err := verify(host, addr, key)
		var mismatch *knownhosts.KeyError
		if errors.As(err, &mismatch) {
			if len(mismatch.Want) == 0 {
				return fmt.Errorf("SSH host %s is not enrolled; verify its public key out of band and add it to the API server's known_hosts file: %w", host, err)
			}
			return fmt.Errorf("SSH host key changed for %s; verify the new key out of band before updating known_hosts: %w", host, err)
		}
		return err
	}, nil
}

// Start establishes the SSH tunnel until Stop is called.
func (tunnel *SSHTunnel) Start() error {
	return tunnel.StartContext(context.Background())
}

// StartContext establishes the SSH tunnel and closes it when ctx is done.
func (tunnel *SSHTunnel) StartContext(ctx context.Context) error {
	startupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := (&net.Dialer{}).DialContext(startupCtx, "tcp", tunnel.server)
	if err != nil {
		return fmt.Errorf("failed to dial SSH server: %w", err)
	}
	stop := context.AfterFunc(startupCtx, func() { _ = raw.Close() })
	conn, chans, reqs, err := ssh.NewClientConn(raw, tunnel.server, tunnel.config)
	stopped := stop()
	if err != nil || !stopped || startupCtx.Err() != nil {
		_ = raw.Close()
		if startupCtx.Err() != nil {
			return startupCtx.Err()
		}
		return fmt.Errorf("SSH handshake failed: %w", err)
	}
	tunnel.client = ssh.NewClient(conn, chans, reqs)

	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		tunnel.client.Close()
		return fmt.Errorf("failed to listen on local port: %w", err)
	}
	tunnel.listener = listener
	if err := startupCtx.Err(); err != nil {
		_ = tunnel.Stop()
		return err
	}

	// Start forwarding in background
	go func() {
		stopOnCancel := context.AfterFunc(ctx, func() { _ = tunnel.Stop() })
		defer stopOnCancel()
		defer listener.Close()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go tunnel.forward(conn)
		}
	}()

	return nil
}

// forward handles forwarding of a single connection
func (tunnel *SSHTunnel) forward(localConn net.Conn) {
	remoteConn, err := tunnel.client.Dial("tcp", tunnel.remote)
	if err != nil {
		localConn.Close()
		return
	}

	// Copy data bidirectionally
	go func() {
		defer localConn.Close()
		defer remoteConn.Close()
		io.Copy(remoteConn, localConn)
	}()

	go func() {
		defer localConn.Close()
		defer remoteConn.Close()
		io.Copy(localConn, remoteConn)
	}()
}

// Stop closes the SSH tunnel
func (tunnel *SSHTunnel) Stop() error {
	var err error
	tunnel.closeOnce.Do(func() {
		if tunnel.listener != nil {
			err = tunnel.listener.Close()
		}
		if tunnel.client != nil {
			err = errors.Join(err, tunnel.client.Close())
		}
	})
	return err
}

// GetLocalPort returns just the local port number
func (tunnel *SSHTunnel) GetLocalPort() int {
	return tunnel.listener.Addr().(*net.TCPAddr).Port
}
