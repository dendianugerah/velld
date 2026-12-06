package backup

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dendianugerah/velld/internal/connection"
	"github.com/dendianugerah/velld/internal/settings"
	"github.com/google/uuid"
)

func addPastBackup(t *testing.T, s *BackupService, conn connection.StoredConnection, source string, age time.Duration) *Backup {
	t.Helper()
	id, now := uuid.New(), time.Now().Add(-age)
	artifact := &Backup{ID: id, ConnectionID: conn.ID, DatabaseName: &source, Status: "completed",
		Path: filepath.Join(s.backupDir, id.String()+".sql"), StartedTime: now, CreatedAt: now, UpdatedAt: now}
	if err := os.WriteFile(artifact.Path, []byte("old copy"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.backupRepo.CreateBackup(artifact); err != nil {
		t.Fatal(err)
	}
	return artifact
}

func TestScheduledPartialRunPrunesOnlySuccessfulSource(t *testing.T) {
	s := newTestBackupService(t)
	clients := useTestClientDir(t)
	writeTestClient(t, clients, "mysqldump", "#!/bin/sh\nexit 1\n")
	conn := saveTestConnection(t, s, connection.StoredConnection{
		Type: "mysql", Host: "localhost", Port: 3306,
	})
	if err := s.connStorage.UpdateSelectedDatabases(&conn, []string{"works", "broken"}); err != nil {
		t.Fatal(err)
	}
	first := addPastBackup(t, s, conn, "works", 72*time.Hour)
	oldestBad := addPastBackup(t, s, conn, "broken", 96*time.Hour)
	secondBad := addPastBackup(t, s, conn, "broken", 72*time.Hour)
	if err := s.ScheduleBackup(&ScheduleBackupRequest{ConnectionID: conn.ID, CronSchedule: "0 0 0 1 1 *", RetentionDays: 1}); err != nil {
		t.Fatal(err)
	}
	job := s.cronManager.Entry(s.cronEntries[conn.ID]).Job
	job.Run()
	job.Run()
	var failures int
	if err := s.backupRepo.db.QueryRow("SELECT count(*) FROM backup_runs WHERE status = 'failed' AND completed_count = 0").Scan(&failures); err != nil || failures != 2 {
		t.Fatalf("failed run count = %d, %v", failures, err)
	}
	for _, old := range []*Backup{first, oldestBad, secondBad} {
		if _, err := os.Stat(old.Path); err != nil {
			t.Fatalf("failed runs removed %s: %v", old.Path, err)
		}
	}

	writeTestClient(t, clients, "mysqldump", `#!/bin/sh
while [ "$1" != "-r" ]; do shift; done
shift
if [ "$3" = "broken" ]; then echo "dump failed" >&2; exit 1; fi
printf 'new copy' > "$1"
`)
	job.Run()
	var partialID string
	if err := s.backupRepo.db.QueryRow("SELECT id FROM backup_runs WHERE status = 'partial' AND completed_count = 1 AND expected_count = 2").Scan(&partialID); err != nil {
		t.Fatal(err)
	}
	var completed, failed int
	if err := s.backupRepo.db.QueryRow(`SELECT SUM(status = 'completed'), SUM(status = 'failed' AND error_message IS NOT NULL)
		FROM backups WHERE run_id = ?`, partialID).Scan(&completed, &failed); err != nil || completed != 1 || failed != 1 {
		t.Fatalf("partial attempt outcomes = %d, %d, %v", completed, failed, err)
	}
	if _, err := os.Stat(first.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replaced old copy was retained: %v", err)
	}
	for _, old := range []*Backup{oldestBad, secondBad} {
		if _, err := os.Stat(old.Path); err != nil {
			t.Fatalf("unsuccessful source lost %s: %v", old.Path, err)
		}
	}
}

type backupUploadFunc func(context.Context, string, string) (string, error)

func (f backupUploadFunc) UploadFileWithPath(ctx context.Context, path, folder string) (string, error) {
	return f(ctx, path, folder)
}

func TestUploadedBackupStaysLocalUntilRemoteMetadataIsCommitted(t *testing.T) {
	s := newTestBackupService(t)
	conn := saveTestConnection(t, s, connection.StoredConnection{Type: "sqlite"})
	backup := addPastBackup(t, s, conn, "file", 0)
	if err := s.backupRepo.saveBackupSync(backup, nil, remotePending, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.backupRepo.db.Exec(`CREATE TRIGGER deny_remote_metadata BEFORE UPDATE OF s3_object_key ON backups
		WHEN NEW.s3_object_key IS NOT NULL BEGIN SELECT RAISE(ABORT, 'metadata write blocked'); END`); err != nil {
		t.Fatal(err)
	}
	key, calls := "test/object.sql", 0
	store := backupUploadFunc(func(_ context.Context, path, _ string) (string, error) {
		calls++
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
		return key, nil
	})
	if err := s.uploadBackup(t.Context(), store, backup, "test", true); err == nil || !strings.Contains(err.Error(), "metadata write blocked") {
		t.Fatalf("upload returned %v", err)
	}
	current, err := s.backupRepo.GetBackup(backup.ID.String())
	if err != nil || current.S3ObjectKey != nil || *current.RemoteStatus != remotePending {
		t.Fatalf("sync state not recoverable: %#v, %v", current, err)
	}
	if _, err := os.Stat(backup.Path); err != nil {
		t.Fatalf("local copy was lost: %v", err)
	}
	if _, err := s.backupRepo.db.Exec("DROP TRIGGER deny_remote_metadata"); err != nil {
		t.Fatal(err)
	}
	if err := s.uploadBackup(t.Context(), store, backup, "test", true); err != nil {
		t.Fatal(err)
	}
	current, err = s.backupRepo.GetBackup(backup.ID.String())
	if err != nil || current.S3ObjectKey == nil || *current.S3ObjectKey != key || *current.RemoteStatus != remoteSynced || calls != 2 {
		t.Fatalf("retry did not commit object identity: %#v, calls=%d, %v", current, calls, err)
	}
	if _, err := os.Stat(backup.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("local copy was not purged after retry: %v", err)
	}
}

func TestRetentionKeepsMetadataUntilRemoteDeletionSucceeds(t *testing.T) {
	s := newTestBackupService(t)
	conn := saveTestConnection(t, s, connection.StoredConnection{Type: "sqlite", S3CleanupOnRetention: true})
	old := addPastBackup(t, s, conn, "file", 72*time.Hour)
	replacement := addPastBackup(t, s, conn, "file", 48*time.Hour)
	var canDelete atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			if canDelete.Load() {
				w.WriteHeader(http.StatusNoContent)
			} else {
				w.WriteHeader(http.StatusForbidden)
			}
		default:
			http.Error(w, "unexpected request", http.StatusBadRequest)
		}
	}))
	defer server.Close()
	enabled, insecure := true, false
	endpoint, bucket, key, secret := strings.TrimPrefix(server.URL, "http://"), "backup-test", "test-key", "test-secret"
	if _, err := s.settingsService.UpdateUserSettings(conn.UserID, &settings.UpdateSettingsRequest{
		S3Enabled: &enabled, S3UseSSL: &insecure, S3Endpoint: &endpoint, S3Bucket: &bucket, S3AccessKey: &key, S3SecretKey: &secret,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.backupRepo.UpdateBackupS3ObjectKey(old.ID.String(), "old.sql"); err != nil {
		t.Fatal(err)
	}
	s.cleanupOldBackups(conn.ID, 1, 0)
	if _, err := s.backupRepo.GetBackup(old.ID.String()); err != nil {
		t.Fatalf("lost deletion retry state: %v", err)
	}
	if _, err := os.Stat(old.Path); err != nil {
		t.Fatalf("lost local copy on remote delete failure: %v", err)
	}
	canDelete.Store(true)
	s.cleanupOldBackups(conn.ID, 1, 0)
	if _, err := s.backupRepo.GetBackup(old.ID.String()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("old metadata remains after successful deletion: %v", err)
	}
	if _, err := s.backupRepo.GetBackup(replacement.ID.String()); err != nil {
		t.Fatalf("the newest copy was removed by age-only retention: %v", err)
	}
}

func TestConcurrentScheduleLifecycle(t *testing.T) {
	s := newTestBackupService(t)
	conn := saveTestConnection(t, s, connection.StoredConnection{Type: "sqlite"})
	req := ScheduleBackupRequest{ConnectionID: conn.ID, CronSchedule: "0 0 0 1 1 *", RetentionDays: 1}
	if err := s.ScheduleBackup(&req); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range 12 {
		group.Go(func() {
			for _, change := range []func() error{
				func() error { return s.ScheduleBackup(&req) },
				func() error { return s.DisableBackupSchedule(conn.ID) },
				func() error {
					return s.UpdateBackupSchedule(conn.ID, &UpdateScheduleRequest{CronSchedule: "0 1 0 1 1 *", RetentionDays: 2})
				},
			} {
				if err := change(); err != nil {
					t.Error(err)
				}
			}
		})
	}
	group.Wait()
	if err := s.DisableBackupSchedule(conn.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBackupSchedule(conn.ID, &UpdateScheduleRequest{CronSchedule: "0 1 0 1 1 *", RetentionDays: 2}); err != nil {
		t.Fatal(err)
	}
	stored, err := s.backupRepo.GetBackupSchedule(conn.ID)
	if err != nil || stored.Enabled || stored.NextRunTime != nil || len(s.cronEntries) != 0 {
		t.Fatalf("disabled schedule was not reconciled: %#v, entries=%v, %v", stored, s.cronEntries, err)
	}
	if err := s.ScheduleBackup(&req); err != nil {
		t.Fatal(err)
	}
	active, err := s.backupRepo.GetAllActiveSchedules()
	if err != nil || len(active) != 1 || len(s.cronEntries) != 1 || !s.cronManager.Entry(s.cronEntries[conn.ID]).Valid() {
		t.Fatalf("unexpected active schedules: %v, entries=%v, %v", active, s.cronEntries, err)
	}
}
