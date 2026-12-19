package backup

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type notificationRoundTrip func(*http.Request) (*http.Response, error)

func (f notificationRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type notificationBody struct {
	io.Reader
	closed atomic.Bool
}

func (b *notificationBody) Close() error {
	b.closed.Store(true)
	return nil
}

func TestFailureDeliveryKeepsEmailPayloadIndependent(t *testing.T) {
	t.Setenv("VELLD_NOTIFICATION_ALLOWED_HOSTS", "notify.example")
	body := &notificationBody{Reader: strings.NewReader("upstream error")}
	metadata := map[string]interface{}{"error": "lost connection", "event": notificationBackupFailed, "database_name": "inventory"}
	emailReading := make(chan struct{})
	client := &http.Client{Transport: notificationRoundTrip(func(r *http.Request) (*http.Response, error) {
		var payload map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			return nil, err
		}
		if !strings.Contains(payload["text"].(string), "inventory: lost connection") {
			t.Error("missing webhook text")
		}
		return &http.Response{StatusCode: http.StatusBadGateway, Body: body, Header: make(http.Header)}, nil
	})}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	sendEmail := func(context.Context) error {
		close(emailReading)
		for range 5000 {
			if _, ok := metadata["text"]; ok {
				t.Error("webhook modified the email payload")
				break
			}
		}
		return errors.New("mock SMTP failed")
	}
	err := deliverFailure(ctx, func(ctx context.Context) error {
		<-emailReading
		return sendWebhookNotification(ctx, client, "https://notify.example", metadata)
	}, sendEmail)
	if err == nil || !strings.Contains(err.Error(), "502") || !strings.Contains(err.Error(), "mock SMTP failed") || !body.closed.Load() {
		t.Fatalf("delivery failures/body closure not surfaced: %v, closed = %t", err, body.closed.Load())
	}
}

func TestWebhookRevalidatesEveryRedirect(t *testing.T) {
	t.Setenv("VELLD_NOTIFICATION_ALLOWED_HOSTS", "notify.example, relay.example")
	t.Setenv("VELLD_ALLOW_HTTP_WEBHOOKS", "false")
	var hosts []string
	client := &http.Client{
		CheckRedirect: checkWebhookRedirect,
		Transport: notificationRoundTrip(func(r *http.Request) (*http.Response, error) {
			hosts = append(hosts, r.URL.Host)
			header := make(http.Header)
			if r.URL.Host == "notify.example" {
				header.Set("Location", "https://relay.example/next")
			} else {
				header.Set("Location", "https://disallowed.example/stop")
			}
			return &http.Response{StatusCode: http.StatusTemporaryRedirect, Body: http.NoBody, Header: header}, nil
		}),
	}
	err := sendWebhookNotification(t.Context(), client, "https://notify.example/start", map[string]interface{}{})
	if err == nil || !strings.Contains(err.Error(), "VELLD_NOTIFICATION_ALLOWED_HOSTS") ||
		strings.Join(hosts, ",") != "notify.example,relay.example" {
		t.Fatalf("redirect requests = %v, err = %v", hosts, err)
	}
}
