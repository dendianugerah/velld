package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dendianugerah/velld/internal"
)

func TestHealthResponse(t *testing.T) {
	original := internal.Version
	t.Cleanup(func() { internal.Version = original })
	for _, tc := range []struct {
		name, version    string
		closed, canceled bool
		status           int
	}{
		{name: "up without build version", status: http.StatusOK},
		{name: "up with injected build version", version: "v1.2.3", status: http.StatusOK},
		{name: "closed database", closed: true, status: http.StatusServiceUnavailable},
		{name: "canceled request", canceled: true, status: http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			internal.Version = tc.version
			db, err := sql.Open("sqlite3", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if tc.closed {
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			w := httptest.NewRecorder()
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/health", nil)
			internal.NewHealthHandler(db).CheckHealth(w, r)
			result := w.Result()
			defer result.Body.Close()
			if result.StatusCode != tc.status || result.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("health HTTP status/type = %d, %q", result.StatusCode, result.Header.Get("Content-Type"))
			}
			var report struct {
				Status  string
				Version *string
				Details internal.HealthDetails
			}
			if err := json.NewDecoder(result.Body).Decode(&report); err != nil {
				t.Fatal(err)
			}
			wantStatus := "up"
			if tc.status == http.StatusServiceUnavailable {
				wantStatus = "down"
			}
			if report.Status != wantStatus || report.Details.Database.Status != wantStatus {
				t.Fatalf("overall/database status = %q/%q", report.Status, report.Details.Database.Status)
			}
			if tc.version == "" && report.Version != nil || tc.version != "" && (report.Version == nil || *report.Version != tc.version) {
				t.Fatal("response version not omitted or injected as configured")
			}
		})
	}
}

func TestHealthBoundsDatabasePing(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	w := httptest.NewRecorder()
	handler := internal.NewHealthHandler(db)
	r := httptest.NewRequest(http.MethodGet, "/health", nil)
	done := make(chan struct{})
	go func() {
		handler.CheckHealth(w, r)
		close(done)
	}()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-done:
		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("health with busy pool = %d", w.Code)
		}
	case <-timer.C:
		t.Fatal("database ping did not time out")
	}
}
