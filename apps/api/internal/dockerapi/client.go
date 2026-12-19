package dockerapi

import (
	"context"
	"io"
	"net"
	"net/http"
	"time"
)

func NewClient(socket string, timeout time.Duration) *http.Client {
	dialer := &net.Dialer{}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		}},
	}
}

func Request(ctx context.Context, client *http.Client, method, path, contentType string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return client.Do(req)
}

const (
	DefaultSocket  = "/var/run/docker.sock"
	ContainersPath = "/containers/json"
)

func InspectPath(id string) string { return "/containers/" + id + "/json" }
