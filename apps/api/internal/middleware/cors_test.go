package middleware

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
)

func TestCORS(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	if err := os.Unsetenv("CORS_ALLOWED_ORIGINS"); err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	defaultCORS := CORS(next)
	t.Setenv("CORS_ALLOWED_ORIGINS", " https://velld.example, *, https://*.example , https://other.example:8443 ")
	customCORS := CORS(next)
	for _, tc := range []struct {
		name   string
		h      http.Handler
		method string
		origin string
		allow  bool
		status int
	}{
		{"localhost", defaultCORS, "GET", "http://localhost:3000", true, 204},
		{"loopback", defaultCORS, "GET", "http://127.0.0.1:3000", true, 204},
		{"disallowed actual request", defaultCORS, "GET", "http://localhost:8080", false, 204},
		{"no origin", defaultCORS, "GET", "", false, 204},
		{"allowed preflight", defaultCORS, "OPTIONS", "http://localhost:3000", true, 200},
		{"disallowed preflight", defaultCORS, "OPTIONS", "https://untrusted.example", false, 403},
		{"no-origin OPTIONS", defaultCORS, "OPTIONS", "", false, 200},
		{"custom origin", customCORS, "GET", "https://velld.example", true, 204},
		{"custom port", customCORS, "OPTIONS", "https://other.example:8443", true, 200},
		{"custom disables defaults", customCORS, "GET", "http://localhost:3000", false, 204},
		{"exact match", customCORS, "GET", "https://velld.example.attacker.example", false, 204},
		{"ignore wildcard", customCORS, "OPTIONS", "*", false, 403},
		{"ignore partial wildcard", customCORS, "OPTIONS", "https://unknown.example", false, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tc.method, "/api/auth/login", nil)
			w.Header().Add("Vary", "Accept-Encoding")
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.method == "OPTIONS" {
				r.Header.Set("Access-Control-Request-Method", "POST")
				r.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type")
			}
			tc.h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
			headers := w.Result().Header
			vary := headers.Values("Vary")
			if !slices.Contains(vary, "Origin") || !slices.Contains(vary, "Accept-Encoding") {
				t.Fatalf("Vary = %v", vary)
			}
			if tc.method == "OPTIONS" && (!slices.Contains(vary, "Access-Control-Request-Method") || !slices.Contains(vary, "Access-Control-Request-Headers")) {
				t.Fatalf("preflight Vary = %v", vary)
			}
			if tc.allow && headers.Get("Access-Control-Allow-Origin") != tc.origin {
				t.Fatal("allowed origin was not echoed")
			}
			if tc.method == "OPTIONS" && tc.allow {
				if headers.Get("Access-Control-Allow-Headers") != "Content-Type, Authorization" || headers.Get("Access-Control-Allow-Methods") == "" {
					t.Fatal("missing preflight allow headers")
				}
			}
			if !tc.allow {
				for _, header := range []string{"Origin", "Headers", "Methods"} {
					if headers.Get("Access-Control-Allow-"+header) != "" {
						t.Errorf("unexpected Access-Control-Allow-%s", header)
					}
				}
			}
		})
	}
}
