package database

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/mattn/go-sqlite3"
	"github.com/pressly/goose"
)

func TestInitAppliesMigrations(t *testing.T) {
	t.Chdir(t.TempDir())
	dir, err := stageMigrations()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	migrations, err := goose.CollectMigrations(dir, 0, goose.MaxVersion)
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) == 0 {
		t.Fatal("no SQLite migrations found")
	}
	want := migrations[len(migrations)-1].Version
	path := filepath.Join(t.TempDir(), "velld.db")

	for _, phase := range []string{"fresh database", "restart"} {
		t.Run(phase, func(t *testing.T) {
			db, err := Init(path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			got, err := goose.GetDBVersion(db)
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("migration version = %d, want %d", got, want)
			}
		})
	}
}

func TestInitUpgradesExistingDatabase(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "velld.db")
	const prior = 20251126120002
	dir, err := stageMigrations()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := setDialect(); err != nil {
		t.Fatal(err)
	}
	priorDB, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { priorDB.Close() })
	if err := goose.UpTo(priorDB, dir, prior); err != nil {
		t.Fatal(err)
	}
	if _, err := priorDB.Exec("INSERT INTO users (id, username, password) VALUES ('test-id', 'existing-user', 'existing-hash')"); err != nil {
		t.Fatal(err)
	}
	if err := priorDB.Close(); err != nil {
		t.Fatal(err)
	}

	t.Chdir(t.TempDir())
	upgradedDB, err := Init(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer upgradedDB.Close()
	if got, err := goose.GetDBVersion(upgradedDB); err != nil || got <= prior {
		t.Fatalf("upgraded version = %d, error = %v", got, err)
	}
	var username string
	if err := upgradedDB.QueryRow("SELECT username FROM users WHERE id = 'test-id'").Scan(&username); err != nil || username != "existing-user" {
		t.Fatalf("existing user not preserved: %q, %v", username, err)
	}
}

func TestInitClosesDatabaseOnMigrationFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "velld.db")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite3", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var sqliteErr sqlite3.Error
	if err := initDB(db); err == nil || !strings.Contains(err.Error(), "apply metadata migrations") || !errors.As(err, &sqliteErr) {
		t.Fatalf("want wrapped SQLite migration error, got %v", err)
	}
	if err := db.Ping(); err == nil || !strings.Contains(err.Error(), "database is closed") {
		t.Fatalf("failed initialization did not close DB: %v", err)
	}
}

func TestInitConcurrentMetadataWrites(t *testing.T) {
	db, err := Init(filepath.Join(t.TempDir(), "velld.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var busyTimeout int
	if err := db.QueryRow("PRAGMA busy_timeout").Scan(&busyTimeout); err != nil || busyTimeout != 5000 {
		t.Fatalf("busy timeout = %d, %v", busyTimeout, err)
	}
	if db.Stats().MaxOpenConnections != 1 {
		t.Fatal("metadata operations are not serialized")
	}
	const writers = 32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range writers {
		wg.Go(func() {
			<-start
			_, err := db.ExecContext(t.Context(), "INSERT INTO users (id, username, password) VALUES (?, 'operator', 'test-hash')", uuid.NewString())
			if err != nil {
				t.Errorf("concurrent write: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count); err != nil || count != writers {
		t.Fatalf("persisted rows = %d, %v", count, err)
	}
}
