package response

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/google/uuid"
)

type Pagination struct {
	Total      int `json:"total"`
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	TotalPages int `json:"total_pages"`
}

type Response struct {
	Message    string      `json:"message"`
	Data       interface{} `json:"data,omitempty"`
	Pagination *Pagination `json:"pagination,omitempty"`
}

func SendSuccess(w http.ResponseWriter, message string, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(Response{
		Message: message,
		Data:    data,
	})
}

func SendPaginatedSuccess(w http.ResponseWriter, message string, data interface{}, page, limit, total int) {
	totalPages := (total + limit - 1) / limit
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(Response{
		Message: message,
		Data:    data,
		Pagination: &Pagination{
			Total:      total,
			Page:       page,
			Limit:      limit,
			TotalPages: totalPages,
		},
	})
}

func SendError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(Response{
		Message: message,
	})
}

func SendLoggedError(w http.ResponseWriter, r *http.Request, code int, message string) {
	logDiagnostic(w, r, code, message)
	SendError(w, code, message)
}

func SendPublicError(w http.ResponseWriter, r *http.Request, code int, message string, diagnostic error) {
	if diagnostic != nil {
		logDiagnostic(w, r, code, diagnostic.Error())
	}
	SendError(w, code, message)
}

var (
	bearerPattern    = regexp.MustCompile(`(?i)\bbearer[ \t]+[^\s"'<>;,]+`)
	urlCredentials   = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^\s/@]+@([a-z0-9\[])`)
	mysqlCredentials = regexp.MustCompile(`(?i)[^\s:=/@]+:[^\s@]+@((?:tcp|unix)\()`)
	passwordPattern  = regexp.MustCompile(`(?i)(["']?[\w.-]*(?:password|passwd|pwd)[\w.-]*["']?\s*[:=]\s*)(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[^\s,;&]+)`)
	hexKeyPattern    = regexp.MustCompile(`(?i)\b[0-9a-f]{32,}\b`)
)

func redactDiagnostic(message string) string {
	message = bearerPattern.ReplaceAllString(message, "Bearer [redacted]")
	message = urlCredentials.ReplaceAllString(message, "${1}[redacted]@${2}")
	message = mysqlCredentials.ReplaceAllString(message, "[redacted]@${1}")
	message = passwordPattern.ReplaceAllString(message, "${1}[redacted]")
	return hexKeyPattern.ReplaceAllString(message, "[redacted]")
}

func logDiagnostic(w http.ResponseWriter, r *http.Request, code int, diagnostic string) {
	diagnostic = redactDiagnostic(diagnostic)
	if rw, ok := w.(*loggedResponse); ok {
		rw.reason = diagnostic
	} else {
		log.Printf("%s %q status=%d error=%q request_id=%s", r.Method, redactDiagnostic(r.URL.Path), code, diagnostic, RequestID(r.Context()))
	}
}

type loggedResponse struct {
	http.ResponseWriter
	status int
	reason string
}

func (w *loggedResponse) WriteHeader(status int) {
	if w.status == 0 && status >= 200 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *loggedResponse) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (w *loggedResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type requestIDKey struct{}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func LogRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := uuid.NewString()
		w.Header().Set("X-Request-Id", id)
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
		rw := &loggedResponse{ResponseWriter: w}
		next.ServeHTTP(rw, r)
		if rw.status == 0 {
			rw.status = http.StatusOK
		}
		if rw.status >= 400 {
			if rw.reason == "" {
				rw.reason = http.StatusText(rw.status)
			}
			log.Printf("%s %q status=%d duration=%s error=%q request_id=%s", r.Method, redactDiagnostic(r.URL.Path), rw.status, time.Since(start).Round(time.Millisecond), rw.reason, id)
		} else {
			log.Printf("%s %q status=%d duration=%s request_id=%s", r.Method, redactDiagnostic(r.URL.Path), rw.status, time.Since(start).Round(time.Millisecond), id)
		}
	})
}
