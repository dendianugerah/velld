package response

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestLogRequests(t *testing.T) {
	var output bytes.Buffer
	original := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(original) })

	router := http.NewServeMux()
	router.HandleFunc("/restore", func(w http.ResponseWriter, r *http.Request) {
		SendLoggedError(w, r, http.StatusInternalServerError, `psql: extension "postgis" is not available`)
	})
	router.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	handler := LogRequests(router)
	for _, path := range []string{"/restore?secret=hidden", "/health", "/missing"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	for _, expected := range []string{`GET "/restore" status=500`, `psql: extension \"postgis\" is not available`,
		`GET "/health" status=200`, `GET "/missing" status=404`} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("missing %q in logs: %s", expected, output.String())
		}
	}
	if strings.Contains(output.String(), "secret=hidden") || strings.Count(output.String(), `GET "/restore"`) != 1 {
		t.Fatalf("unexpected logs: %s", output.String())
	}
}

func TestPublicErrorRedactsDiagnosticsAndIncludesRequestID(t *testing.T) {
	var output bytes.Buffer
	original := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(original) })

	const message = "Could not complete the request"
	secrets := []string{"private-bearer", "private-password", "private-json", "private-env",
		"private-user", "private-dsn", "private-mysql-user", "private-mysql-pass", strings.Repeat("dE", 32)}
	diagnostic := errors.New(`upstream failed: Bearer ` + secrets[0] +
		` password='two words ` + secrets[1] + `' {"password":"` + secrets[2] + `"} ADMIN_PASSWORD_CREDENTIAL=` + secrets[3] +
		` postgres://` + secrets[4] + ":" + secrets[5] + `@localhost/db ` + secrets[6] + ":" + secrets[7] +
		`@tcp(localhost:3306)/db key=` + secrets[8])
	var contextID string
	handler := LogRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contextID = RequestID(r.Context())
		SendPublicError(w, r, http.StatusBadGateway, message, diagnostic)
	}))
	req := httptest.NewRequest(http.MethodGet, "/example", nil)
	req.Header.Set("X-Request-Id", "client-value")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	id := w.Result().Header.Get("X-Request-Id")
	if _, err := uuid.Parse(id); err != nil || id != contextID || !strings.Contains(output.String(), "request_id="+id) {
		t.Fatalf("inconsistent request ID: header = %q, context = %q, log = %q", id, contextID, output.String())
	}
	if w.Code != http.StatusBadGateway || w.Body.String() != `{"message":"Could not complete the request"}`+"\n" {
		t.Fatalf("public error = %d, %q", w.Code, w.Body.String())
	}
	if !strings.Contains(output.String(), "upstream failed") || !strings.Contains(output.String(), "[redacted]") {
		t.Fatal("missing redacted internal diagnostics")
	}
	for _, secret := range secrets {
		if strings.Contains(w.Body.String(), secret) || strings.Contains(output.String(), secret) {
			t.Fatal("diagnostic secret leaked")
		}
	}
}

func TestSendLoggedErrorRedactsLogWithoutChangingLegacyResponse(t *testing.T) {
	var output bytes.Buffer
	original := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(original) })

	const message = "connection failed: password=private-legacy-password"
	handler := LogRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SendLoggedError(w, r, http.StatusBadRequest, message)
	}))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/legacy", nil))
	if !strings.Contains(w.Body.String(), message) || strings.Contains(output.String(), "private-legacy-password") ||
		!strings.Contains(output.String(), "password=[redacted]") {
		t.Fatal("legacy public response changed or log was not redacted")
	}
}
