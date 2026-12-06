package backup

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dendianugerah/velld/internal/connection"
	"github.com/google/uuid"
	_ "github.com/mattn/go-sqlite3"
)

func TestSQLiteBackupRestoreAndRestoreCheckWithoutDocker(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "missing.sock"))
	s := newTestBackupService(t)

	dbDir := t.TempDir()
	srcPath := filepath.Join(dbDir, "app.db")
	db, err := sql.Open("sqlite3", srcPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY, label TEXT); INSERT INTO items (label) VALUES ('one'), ('two');`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()

	conn := saveTestConnection(t, s, connection.StoredConnection{
		Name:         "Local SQLite",
		Type:         "sqlite",
		Host:         srcPath,
		DatabaseName: srcPath,
	})

	created, err := s.CreateBackup(conn.ID)
	if err != nil {
		t.Fatalf("CreateBackup failed: %v", err)
	}
	if !strings.HasSuffix(created.Path, ".db") {
		t.Fatalf("expected .db backup path, got %s", created.Path)
	}
	if created.Size == 0 {
		t.Fatal("expected non-empty SQLite backup")
	}

	assertRestoreCheck(t, s, created.ID.String(), VerificationPassed, "1 tables, 2 rows restored")

	// Restore into a second SQLite target connection.
	targetPath := filepath.Join(dbDir, "restored.db")
	targetDB, err := sql.Open("sqlite3", targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := targetDB.Exec(`CREATE TABLE old_table (id INTEGER);`); err != nil {
		targetDB.Close()
		t.Fatal(err)
	}
	targetDB.Close()

	targetConn := saveTestConnection(t, s, connection.StoredConnection{
		Name:         "Target SQLite",
		UserID:       conn.UserID,
		Type:         "sqlite",
		Host:         targetPath,
		DatabaseName: targetPath,
	})
	if err := s.RestoreBackup(created.ID.String(), targetConn.ID); err != nil {
		t.Fatalf("RestoreBackup failed: %v", err)
	}
	checkDB, err := sql.Open("sqlite3", targetPath)
	if err != nil {
		t.Fatal(err)
	}
	defer checkDB.Close()
	var count int
	if err := checkDB.QueryRow(`SELECT count(*) FROM items`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("expected 2 restored rows in target SQLite DB, got (%d, %v)", count, err)
	}

	// Corrupt backup file should fail restore check.
	badID, now := uuid.New(), time.Now()
	badPath := filepath.Join(s.backupDir, badID.String()+".db")
	if err := os.WriteFile(badPath, []byte("not sqlite"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.backupRepo.CreateBackup(&Backup{
		ID: badID, ConnectionID: conn.ID, Status: "completed",
		Path: badPath, StartedTime: now, CompletedTime: &now, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	assertRestoreCheck(t, s, badID.String(), VerificationFailed, "not a valid SQLite database")
}
