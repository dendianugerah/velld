package database

import (
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sync"

	_ "github.com/mattn/go-sqlite3"
	"github.com/pressly/goose"
)

//go:embed migrations/*.sql
var migrations embed.FS

var setDialect = sync.OnceValue(func() error { return goose.SetDialect("sqlite3") })

func Init(dbPath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open SQLite metadata database: %w", err)
	}
	if err := initDB(db); err != nil {
		return nil, err
	}
	return db, nil
}

func initDB(db *sql.DB) (err error) {
	defer func() {
		if err != nil {
			_ = db.Close()
		}
	}()

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return fmt.Errorf("configure SQLite busy timeout: %w", err)
	}

	if err := setDialect(); err != nil {
		return fmt.Errorf("set Goose SQLite dialect: %w", err)
	}

	dir, err := stageMigrations()
	if err != nil {
		return fmt.Errorf("stage embedded metadata migrations: %w", err)
	}
	defer os.RemoveAll(dir)

	if err := goose.Up(db, dir); err != nil {
		return fmt.Errorf("apply metadata migrations: %w", err)
	}
	return nil
}

func stageMigrations() (string, error) {
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return "", fmt.Errorf("list SQL files: %w", err)
	}
	dir, err := os.MkdirTemp("", "velld-migrations-*")
	if err != nil {
		return "", fmt.Errorf("create private migration directory: %w", err)
	}
	for _, entry := range entries {
		data, err := migrations.ReadFile(path.Join("migrations", entry.Name()))
		if err != nil {
			_ = os.RemoveAll(dir)
			return "", fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		if err := os.WriteFile(filepath.Join(dir, entry.Name()), data, 0600); err != nil {
			_ = os.RemoveAll(dir)
			return "", fmt.Errorf("stage %s: %w", entry.Name(), err)
		}
	}
	return dir, nil
}
