package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func createSampleDB(t *testing.T, path string, wal bool) {
	t.Helper()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if wal {
		if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`
		CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
		INSERT INTO users (name) VALUES ('alice'), ('bob');
		CREATE TABLE events (id INTEGER PRIMARY KEY, kind TEXT NOT NULL);
		INSERT INTO events (kind) VALUES ('login');
	`); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizePath(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		wantErr   bool
	}{
		{"/var/lib/app/data.db", "/var/lib/app/data.db", false},
		{"sqlite:///var/lib/app/data.db", "/var/lib/app/data.db", false},
		{"sqlite3:///var/lib/app/data.db", "/var/lib/app/data.db", false},
		{"file:/var/lib/app/data.db?mode=ro", "/var/lib/app/data.db", false},
		{"relative/data.db", "", true},
		{":memory:", "", true},
		{"sqlite://remote.host/data.db", "", true},
		{"", "", true},
	} {
		got, err := NormalizePath(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizePath(%q) expected error, got %q", tc.raw, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("NormalizePath(%q) = (%q, %v), want (%q, nil)", tc.raw, got, err, tc.want)
		}
	}
}

func TestValidateFile(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	createSampleDB(t, dbPath, false)

	size, err := ValidateFile(context.Background(), dbPath)
	if err != nil || size <= 0 {
		t.Fatalf("ValidateFile(valid) = (%d, %v), want positive size and nil error", size, err)
	}

	if _, err := ValidateFile(context.Background(), dir); err == nil {
		t.Fatal("expected directory to fail validation")
	}
	if _, err := ValidateFile(context.Background(), filepath.Join(dir, "missing.db")); err == nil {
		t.Fatal("expected missing file to fail validation")
	}
	textPath := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(textPath, []byte("not a sqlite database file"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateFile(context.Background(), textPath); err == nil {
		t.Fatal("expected non-SQLite text file to fail validation")
	}
}

func TestBackupCheckRestoreAndRestoreWAL(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "source.db")
	createSampleDB(t, srcPath, true)

	// Keep an open WAL writer with uncheckpointed rows to verify online backup captures WAL frames.
	liveDB, err := sql.Open("sqlite3", srcPath)
	if err != nil {
		t.Fatal(err)
	}
	defer liveDB.Close()
	if _, err := liveDB.Exec("INSERT INTO users (name) VALUES ('charlie')"); err != nil {
		t.Fatal(err)
	}

	backupPath := filepath.Join(dir, "backup.db")
	if err := Backup(ctx, srcPath, backupPath); err != nil {
		t.Fatalf("Backup failed: %v", err)
	}

	summary, err := CheckRestore(ctx, backupPath)
	if err != nil {
		t.Fatalf("CheckRestore failed: %v", err)
	}
	if summary.Tables != 2 || summary.Rows != 4 {
		t.Fatalf("CheckRestore summary = %+v, want 2 tables and 4 rows", summary)
	}

	// Restore into a fresh target file and confirm rows are present.
	targetPath := filepath.Join(dir, "restored-target.db")
	if err := Restore(ctx, backupPath, targetPath); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	targetSummary, err := CheckRestore(ctx, targetPath)
	if err != nil || targetSummary != summary {
		t.Fatalf("restored target summary = (%+v, %v), want (%+v, nil)", targetSummary, err, summary)
	}

	// Corrupt backup should fail CheckRestore and be rejected by Restore.
	corruptPath := filepath.Join(dir, "corrupt.db")
	raw, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corruptPath, raw[:len(raw)/2], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckRestore(ctx, corruptPath); err == nil {
		t.Fatal("expected truncated backup to fail CheckRestore")
	}
	if err := Restore(ctx, corruptPath, targetPath); err == nil || !strings.Contains(err.Error(), "verification") {
		t.Fatalf("expected Restore to reject corrupt backup, got: %v", err)
	}

	// Relative destination paths (such as default ./backups) should also work.
	t.Chdir(dir)
	if err := os.MkdirAll("backups", 0755); err != nil {
		t.Fatal(err)
	}
	relBackup := filepath.Join("backups", "relative.db")
	if err := Backup(ctx, srcPath, relBackup); err != nil {
		t.Fatalf("Backup to relative path failed: %v", err)
	}
	if _, err := CheckRestore(ctx, relBackup); err != nil {
		t.Fatalf("CheckRestore on relative path failed: %v", err)
	}
}
