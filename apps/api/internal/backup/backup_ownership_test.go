package backup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dendianugerah/velld/internal/connection"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

func backupRequestAs(r *http.Request, userID uuid.UUID) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), "user", jwt.MapClaims{"user_id": userID.String()}))
}

func TestBackupRoutesScopeOwnerBeforeArtifactAccess(t *testing.T) {
	s := newTestBackupService(t)
	h := NewBackupHandler(s)
	owner := saveTestConnection(t, s, connection.StoredConnection{Type: "sqlite"})
	otherID := uuid.New()
	if _, err := s.backupRepo.db.Exec("INSERT INTO users (id, username, password) VALUES (?, ?, ?)", otherID, "second-owner", "unused"); err != nil {
		t.Fatal(err)
	}
	other := saveTestConnection(t, s, connection.StoredConnection{Type: "sqlite", UserID: otherID})
	backupID, now := uuid.New(), time.Now()
	if err := s.backupRepo.CreateBackup(&Backup{ID: backupID, ConnectionID: owner.ID, Status: "completed",
		Path: filepath.Join(t.TempDir(), "outside-backup-root"), StartedTime: now, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, body string
		owner      uuid.UUID
		handler    http.HandlerFunc
		vars       map[string]string
	}{
		{"download backup", "", otherID, h.DownloadBackup, map[string]string{"id": backupID.String()}},
		{"restore outside owner source", `{"backup_id":"` + backupID.String() + `","connection_id":"` + other.ID + `"}`, otherID, h.RestoreBackup, nil},
		{"restore outside owner target", `{"backup_id":"` + backupID.String() + `","connection_id":"` + other.ID + `"}`, owner.UserID, h.RestoreBackup, nil},
		{"create", `{"connection_id":"` + owner.ID + `"}`, otherID, h.CreateBackup, nil},
		{"schedule", `{"connection_id":"` + owner.ID + `","cron_schedule":"0 0 0 1 1 *","retention_days":1}`, otherID, h.ScheduleBackup, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := backupRequestAs(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body)), tc.owner)
			rec := httptest.NewRecorder()
			tc.handler(rec, mux.SetURLVars(req, tc.vars))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestScheduleRoutesReportMissingSchedule(t *testing.T) {
	s := newTestBackupService(t)
	h := NewBackupHandler(s)
	conn := saveTestConnection(t, s, connection.StoredConnection{Type: "sqlite"})
	for _, tc := range []struct {
		method, body string
		handler      http.HandlerFunc
	}{
		{http.MethodPut, `{"cron_schedule":"0 0 0 1 1 *","retention_days":1}`, h.UpdateBackupSchedule},
		{http.MethodPost, "", h.DisableBackupSchedule},
	} {
		req := backupRequestAs(httptest.NewRequest(tc.method, "/", strings.NewReader(tc.body)), conn.UserID)
		rec := httptest.NewRecorder()
		tc.handler(rec, mux.SetURLVars(req, map[string]string{"connection_id": conn.ID}))
		if rec.Code != http.StatusNotFound || rec.Body.String() != "{\"message\":\"No active schedule found\"}\n" {
			t.Fatalf("%s: status=%d body=%s", tc.method, rec.Code, rec.Body)
		}
	}
}
