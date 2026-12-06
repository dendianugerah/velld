package response

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
