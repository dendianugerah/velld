package middleware

import (
	"net/http"
	"os"
	"strings"
)

func CORS(next http.Handler) http.Handler {
	origins, configured := os.LookupEnv("CORS_ALLOWED_ORIGINS")
	if !configured {
		origins = "http://localhost:3000,http://127.0.0.1:3000"
	}
	allowed := make(map[string]bool)
	for _, value := range strings.Split(origins, ",") {
		origin := strings.TrimSpace(value)
		if origin != "" && !strings.Contains(origin, "*") {
			allowed[origin] = true
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		headers.Add("Vary", "Origin")
		origin := r.Header.Get("Origin")

		if r.Method == "OPTIONS" {
			headers.Add("Vary", "Access-Control-Request-Method")
			headers.Add("Vary", "Access-Control-Request-Headers")
			if origin != "" && !allowed[origin] {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if allowed[origin] {
				headers.Set("Access-Control-Allow-Origin", origin)
				headers.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				headers.Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			}
			w.WriteHeader(http.StatusOK)
			return
		}

		if allowed[origin] {
			headers.Set("Access-Control-Allow-Origin", origin)
		}
		next.ServeHTTP(w, r)
	})
}
