package connection

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type probeTestConnector struct {
	closed   *atomic.Int64
	pingErr  error
	queryErr error
}

func (c probeTestConnector) Driver() driver.Driver { return nil }
func (c probeTestConnector) Connect(context.Context) (driver.Conn, error) {
	return &probeTestConn{c}, nil
}

type probeTestConn struct{ probeTestConnector }

func (*probeTestConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (*probeTestConn) Begin() (driver.Tx, error)    { return nil, errors.New("unexpected begin") }
func (c *probeTestConn) Ping(context.Context) error { return c.pingErr }
func (c *probeTestConn) Close() error {
	c.closed.Add(1)
	return nil
}
func (c *probeTestConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return nil, c.queryErr
}

func TestConcurrentProbesOwnTheirConnections(t *testing.T) {
	const probes = 20
	var closed atomic.Int64
	manager := &ConnectionManager{openSQL: func(context.Context, ConnectionConfig) (*sql.DB, error) {
		return sql.OpenDB(probeTestConnector{closed: &closed}), nil
	}}
	conn := ConnectionConfig{ID: "same-id", Type: "postgresql", Host: "localhost", Port: 5432}
	var wg sync.WaitGroup
	wg.Add(probes)
	for range probes {
		go func() {
			defer wg.Done()
			probe, err := manager.connect(t.Context(), conn)
			if err != nil {
				t.Error(err)
				return
			}
			probe.close()
			probe.close()
		}()
	}
	wg.Wait()
	if closed.Load() != probes {
		t.Fatalf("closed %d handles for %d probes", closed.Load(), probes)
	}
}

func TestProbePreservesErrorsAndClosesHandles(t *testing.T) {
	probeErr := errors.New("driver error")
	conn := ConnectionConfig{Type: "postgresql", Host: "localhost", Port: 5432}
	for _, tc := range []struct {
		name     string
		pingErr  error
		queryErr error
	}{
		{"ping", probeErr, nil},
		{"size query", nil, probeErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var closed atomic.Int64
			manager := &ConnectionManager{openSQL: func(context.Context, ConnectionConfig) (*sql.DB, error) {
				return sql.OpenDB(probeTestConnector{closed: &closed, pingErr: tc.pingErr, queryErr: tc.queryErr}), nil
			}}
			service := NewConnectionService(nil, manager)
			_, err := service.checkConnection(t.Context(), conn)
			if !errors.Is(err, probeErr) || closed.Load() != 1 {
				t.Fatalf("got err=%v, closed=%d; want driver error and one closed handle", err, closed.Load())
			}
		})
	}
}

func TestPostgresProbeCancellationDuringHandshake(t *testing.T) {
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		service := NewConnectionService(nil, NewConnectionManager())
		_, err := service.testConnection(ctx, ConnectionConfig{
			Type: "postgresql", Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Username: "probe",
		})
		result <- err
	}()
	if err := listener.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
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
		t.Fatal("PostgreSQL handshake did not stop on cancellation")
	}
}
