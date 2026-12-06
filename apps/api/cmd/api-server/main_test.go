package main

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunRejectsBlankAdminOnFirstStartup(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("DB_PATH", filepath.Join(dir, "velld.db"))
	t.Setenv("JWT_SECRET", strings.Repeat("test-signing-material", 2))
	t.Setenv("ENCRYPTION_KEY", strings.Repeat("ab", 32))
	t.Setenv("ADMIN_USERNAME_CREDENTIAL", "")
	t.Setenv("ADMIN_PASSWORD_CREDENTIAL", "")

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := run(ctx)
	if err == nil || !strings.Contains(err.Error(), "ADMIN_USERNAME_CREDENTIAL and ADMIN_PASSWORD_CREDENTIAL are required to bootstrap an empty user database") {
		t.Fatalf("first startup with no admin credentials returned %v", err)
	}
}

func TestHTTPServerConfiguration(t *testing.T) {
	server := newHTTPServer(http.NotFoundHandler())
	if server.Addr != ":8080" || server.ReadHeaderTimeout <= 0 || server.ReadTimeout <= 0 || server.IdleTimeout <= 0 {
		t.Fatal("server is missing its listen address or read/idle deadlines")
	}
	if server.WriteTimeout != 0 {
		t.Fatal("a global write deadline limits backup downloads")
	}
}

func TestServeHTTPDrainsActiveRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	active, release, shuttingDown := make(chan struct{}), make(chan struct{}), make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	server := newHTTPServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(active)
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	server.RegisterOnShutdown(func() { close(shuttingDown) })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	defer server.Close()
	result := make(chan error, 1)
	go func() { result <- serveHTTP(ctx, server, listener) }()
	client := &http.Client{Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	response := make(chan int, 1)
	go func() {
		res, err := client.Get("http://" + listener.Addr().String())
		if err != nil {
			response <- 0
			return
		}
		defer res.Body.Close()
		response <- res.StatusCode
	}()
	timer := time.After(5 * time.Second)
	select {
	case <-active:
	case <-timer:
		t.Fatal("request did not reach server")
	}
	cancel()
	select {
	case <-shuttingDown:
	case <-timer:
		t.Fatal("cancellation did not start shutdown")
	}
	select {
	case err := <-result:
		t.Fatalf("server returned before draining active request: %v", err)
	default:
	}
	close(release)
	select {
	case status := <-response:
		if status != http.StatusNoContent {
			t.Fatalf("active request status = %d", status)
		}
	case <-timer:
		t.Fatal("active request did not finish")
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-timer:
		t.Fatal("shutdown did not finish")
	}
}
