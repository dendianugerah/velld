package response

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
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
	if rw, ok := w.(*loggedResponse); ok {
		rw.reason = message
	} else {
		log.Printf("%s %q status=%d error=%q", r.Method, r.URL.Path, code, message)
	}
	SendError(w, code, message)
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

func LogRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &loggedResponse{ResponseWriter: w}
		next.ServeHTTP(rw, r)
		if rw.status == 0 {
			rw.status = http.StatusOK
		}
		if rw.status >= 400 {
			if rw.reason == "" {
				rw.reason = http.StatusText(rw.status)
			}
			log.Printf("%s %q status=%d duration=%s error=%q", r.Method, r.URL.Path, rw.status, time.Since(start).Round(time.Millisecond), rw.reason)
		} else {
			log.Printf("%s %q status=%d duration=%s", r.Method, r.URL.Path, rw.status, time.Since(start).Round(time.Millisecond))
		}
	})
}
