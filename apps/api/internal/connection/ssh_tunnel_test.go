package connection

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func sshTestHostKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestSSHTunnelVerifiesKnownHostAtConfiguredPort(t *testing.T) {
	key := sshTestHostKey(t)
	path := filepath.Join(t.TempDir(), "known_hosts")
	t.Setenv("VELLD_SSH_KNOWN_HOSTS", path)
	if _, err := NewSSHTunnel("jump.test", 2222, "jump", "placeholder", "", "db.test", 5432); err == nil {
		t.Fatal("accepted a missing trust store")
	}
	if err := os.WriteFile(path, []byte(knownhosts.Line([]string{"[jump.test]:2222"}, key)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tunnel, err := NewSSHTunnel("jump.test", 2222, "jump", "placeholder", "", "db.test", 5432)
	if err != nil {
		t.Fatal(err)
	}
	addr := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 2222}
	verify := tunnel.config.HostKeyCallback
	if err := verify(tunnel.server, addr, key); err != nil {
		t.Fatalf("rejected known host: %v", err)
	}
	if err := verify(tunnel.server, addr, sshTestHostKey(t)); err == nil {
		t.Fatal("accepted changed host key")
	}
	if err := verify("jump.test:22", addr, key); err == nil {
		t.Fatal("accepted the right host key on an unenrolled port")
	}
}

func TestSSHTunnelUsesEnrolledEd25519KeyAndClosesListener(t *testing.T) {
	t.Run("stop", func(t *testing.T) { testSSHTunnelClosesListener(t, false) })
	t.Run("cancel", func(t *testing.T) { testSSHTunnelClosesListener(t, true) })
}

func testSSHTunnelClosesListener(t *testing.T, cancelContext bool) {
	t.Helper()
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) {
		return nil, nil
	}}
	for _, privateKey := range []any{ecdsaKey, edKey} {
		signer, err := ssh.NewSignerFromKey(privateKey)
		if err != nil {
			t.Fatal(err)
		}
		config.AddHostKey(signer)
	}
	enrolled, err := ssh.NewPublicKey(edKey.Public())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "known_hosts")
	t.Setenv("VELLD_SSH_KNOWN_HOSTS", path)
	if err := os.WriteFile(path, []byte(knownhosts.Line([]string{listener.Addr().String()}, enrolled)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	serverResult := make(chan error, 1)
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		socket, err := listener.AcceptTCP()
		if err != nil {
			serverResult <- err
			return
		}
		defer socket.Close()
		conn, _, _, err := ssh.NewServerConn(socket, config)
		serverResult <- err
		if err == nil {
			_ = conn.Wait()
		}
	}()
	tunnel, err := NewSSHTunnel("127.0.0.1", listener.Addr().(*net.TCPAddr).Port, "jump", "placeholder", "", "db.test", 5432)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := tunnel.StartContext(ctx); err != nil {
		t.Fatal(err)
	}
	defer tunnel.Stop()
	if err := <-serverResult; err != nil {
		t.Fatal(err)
	}
	addr := tunnel.listener.Addr().String()
	if cancelContext {
		cancel()
		select {
		case <-serverDone:
		case <-time.After(3 * time.Second):
			t.Fatal("cancel did not close the SSH client")
		}
	} else if err := tunnel.Stop(); err != nil {
		t.Fatal(err)
	}
	if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		conn.Close()
		t.Fatal("SSH listener still accepts connections after stop")
	}
	if err := tunnel.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestSSHTunnelStartContextCancelsStalledHandshake(t *testing.T) {
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := listener.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "known_hosts")
	t.Setenv("VELLD_SSH_KNOWN_HOSTS", path)
	line := knownhosts.Line([]string{listener.Addr().String()}, sshTestHostKey(t))
	if err := os.WriteFile(path, []byte(line+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tunnel, err := NewSSHTunnel("127.0.0.1", listener.Addr().(*net.TCPAddr).Port, "jump", "placeholder", "", "db.test", 5432)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- tunnel.StartContext(ctx) }()

	socket, err := listener.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	if err := socket.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := socket.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SSH handshake did not stop on cancellation")
	}
}
