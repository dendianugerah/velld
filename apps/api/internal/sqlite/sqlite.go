package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mattn/go-sqlite3"
)

var sqliteMagic = []byte("SQLite format 3\x00")

type RestoreSummary struct {
	Tables int
	Rows   int64
}

func init() {
	sql.Register("velld-sqlite-restore", &sqlite3.SQLiteDriver{
		ConnectHook: func(conn *sqlite3.SQLiteConn) error {
			if _, err := conn.Exec("PRAGMA trusted_schema=OFF", nil); err != nil {
				return err
			}
			conn.RegisterAuthorizer(func(op int, arg1, arg2, _ string) int {
				switch op {
				case sqlite3.SQLITE_ATTACH, sqlite3.SQLITE_DETACH:
					return sqlite3.SQLITE_DENY
				case sqlite3.SQLITE_PRAGMA:
					if strings.EqualFold(arg1, "integrity_check") && arg2 == "" {
						return sqlite3.SQLITE_OK
					}
					return sqlite3.SQLITE_DENY
				case sqlite3.SQLITE_FUNCTION:
					if strings.EqualFold(arg2, "load_extension") {
						return sqlite3.SQLITE_DENY
					}
				}
				return sqlite3.SQLITE_OK
			})
			return nil
		},
	})
}

func NormalizePath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("Enter an absolute path to a SQLite database file.")
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "sqlite://") || strings.HasPrefix(lower, "sqlite3://") || strings.HasPrefix(lower, "file:") {
		u, err := url.Parse(trimmed)
		if err != nil || u.Fragment != "" {
			return "", errors.New("Enter a valid SQLite file path.")
		}
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			return "", errors.New("SQLite requires a local file path.")
		}
		if u.Path != "" {
			trimmed = u.Path
		} else {
			trimmed = u.Opaque
		}
	}
	if trimmed == ":memory:" || strings.HasPrefix(strings.ToLower(trimmed), ":memory:") {
		return "", errors.New("In-memory SQLite databases cannot be backed up.")
	}
	cleaned := filepath.Clean(trimmed)
	if !filepath.IsAbs(cleaned) {
		return "", errors.New("Enter an absolute path to a SQLite database file.")
	}
	return cleaned, nil
}

func ValidateFile(ctx context.Context, rawPath string) (int64, error) {
	path, err := NormalizePath(rawPath)
	if err != nil {
		return 0, err
	}
	info, err := statSQLiteFile(path, false)
	if err != nil {
		return 0, err
	}
	db, err := openSourceDB(ctx, path)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA schema_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("File is not a readable SQLite database: %w", err)
	}
	return info.Size(), nil
}

func Backup(ctx context.Context, srcPath, dstPath string) error {
	path, err := NormalizePath(srcPath)
	if err != nil {
		return err
	}
	if _, err := statSQLiteFile(path, false); err != nil {
		return err
	}

	tempFile, err := os.CreateTemp(filepath.Dir(dstPath), ".sqlite-backup-*")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	defer os.Remove(tempPath)

	srcDB, err := openSourceDB(ctx, path)
	if err != nil {
		return err
	}
	defer srcDB.Close()

	dstDB, err := sql.Open("sqlite3", fileDSN(tempPath, false))
	if err != nil {
		return err
	}
	defer dstDB.Close()

	if err := copyOnline(ctx, srcDB, dstDB); err != nil {
		return err
	}
	if err := dstDB.Close(); err != nil {
		return err
	}
	if err := srcDB.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempPath, 0600); err != nil {
		return err
	}
	return os.Rename(tempPath, dstPath)
}

func Restore(ctx context.Context, backupPath, targetPath string) error {
	if _, err := CheckRestore(ctx, backupPath); err != nil {
		return fmt.Errorf("backup failed verification before restore: %w", err)
	}
	path, err := NormalizePath(targetPath)
	if err != nil {
		return err
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return errors.New("SQLite target path points to a directory, not a file.")
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || !info.IsDir() {
		return fmt.Errorf("SQLite target directory does not exist: %s", filepath.Dir(path))
	}

	srcDB, err := sql.Open("sqlite3", fileDSN(backupPath, true))
	if err != nil {
		return err
	}
	defer srcDB.Close()

	dstDB, err := sql.Open("sqlite3", fileDSN(path, false))
	if err != nil {
		return err
	}
	defer dstDB.Close()

	return copyOnline(ctx, srcDB, dstDB)
}

func CheckRestore(ctx context.Context, path string) (RestoreSummary, error) {
	var summary RestoreSummary
	if _, err := statSQLiteFile(path, true); err != nil {
		return summary, err
	}

	dir, err := os.MkdirTemp("", "velld-sqlite-restore-*")
	if err != nil {
		return summary, err
	}
	defer os.RemoveAll(dir)

	restoredPath := filepath.Join(dir, "restored.db")
	if err := copyFile(path, restoredPath); err != nil {
		return summary, err
	}

	db, err := sql.Open("velld-sqlite-restore", fileDSN(restoredPath, true))
	if err != nil {
		return summary, err
	}
	defer db.Close()

	conn, err := db.Conn(ctx)
	if err != nil {
		return summary, err
	}
	defer conn.Close()

	var integrity string
	if err := conn.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return summary, fmt.Errorf("SQLite integrity check failed: %w", err)
	}
	if integrity != "ok" {
		return summary, fmt.Errorf("SQLite integrity check failed: %s", integrity)
	}

	tables, err := conn.QueryContext(ctx, `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT GLOB 'sqlite_*'`)
	if err != nil {
		return summary, err
	}
	defer tables.Close()
	for tables.Next() {
		var table string
		if err := tables.Scan(&table); err != nil {
			return summary, err
		}
		var count int64
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM "`+strings.ReplaceAll(table, `"`, `""`)+`"`).Scan(&count); err != nil {
			return summary, err
		}
		summary.Tables++
		summary.Rows += count
	}
	return summary, tables.Err()
}

func statSQLiteFile(path string, requireNonEmpty bool) (os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("SQLite file is not accessible: %w", err)
	}
	if info.IsDir() {
		return nil, errors.New("SQLite path points to a directory, not a file.")
	}
	if info.Size() == 0 {
		if requireNonEmpty {
			return nil, errors.New("SQLite backup file is empty")
		}
		return info, nil
	}
	if info.Size() < int64(len(sqliteMagic)) {
		return nil, errors.New("File is not a valid SQLite database.")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("SQLite file is not readable: %w", err)
	}
	defer file.Close()
	header := make([]byte, len(sqliteMagic))
	if _, err := io.ReadFull(file, header); err != nil {
		return nil, fmt.Errorf("SQLite file is not readable: %w", err)
	}
	if !bytes.Equal(header, sqliteMagic) {
		return nil, errors.New("File is not a valid SQLite database.")
	}
	return info, nil
}

func fileDSN(path string, readOnly bool) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	u := url.URL{Scheme: "file", Path: path}
	q := url.Values{}
	q.Set("_busy_timeout", "5000")
	if readOnly {
		q.Set("mode", "ro")
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func openSourceDB(ctx context.Context, path string) (*sql.DB, error) {
	for _, readOnly := range []bool{false, true} {
		db, err := sql.Open("sqlite3", fileDSN(path, readOnly))
		if err != nil {
			continue
		}
		if err := db.PingContext(ctx); err == nil {
			return db, nil
		}
		_ = db.Close()
	}
	return nil, fmt.Errorf("Could not open SQLite database at %s", path)
}

func copyOnline(ctx context.Context, srcDB, dstDB *sql.DB) error {
	srcConn, err := srcDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer srcConn.Close()

	dstConn, err := dstDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer dstConn.Close()

	return dstConn.Raw(func(dstDriver any) error {
		return srcConn.Raw(func(srcDriver any) error {
			dstSQLite, ok := dstDriver.(*sqlite3.SQLiteConn)
			if !ok {
				return errors.New("unexpected destination SQLite driver")
			}
			srcSQLite, ok := srcDriver.(*sqlite3.SQLiteConn)
			if !ok {
				return errors.New("unexpected source SQLite driver")
			}
			backup, err := dstSQLite.Backup("main", srcSQLite, "main")
			if err != nil {
				return fmt.Errorf("start SQLite backup: %w", err)
			}
			for {
				if err := ctx.Err(); err != nil {
					_ = backup.Finish()
					return err
				}
				done, err := backup.Step(100)
				if err != nil {
					var sqlErr sqlite3.Error
					if errors.As(err, &sqlErr) && (sqlErr.Code == sqlite3.ErrBusy || sqlErr.Code == sqlite3.ErrLocked) {
						select {
						case <-ctx.Done():
							_ = backup.Finish()
							return ctx.Err()
						case <-time.After(50 * time.Millisecond):
							continue
						}
					}
					_ = backup.Finish()
					return fmt.Errorf("step SQLite backup: %w", err)
				}
				if done {
					break
				}
			}
			if err := backup.Finish(); err != nil {
				return fmt.Errorf("finish SQLite backup: %w", err)
			}
			return nil
		})
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
