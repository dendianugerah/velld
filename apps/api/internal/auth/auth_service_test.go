package auth

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

func openAuthTestDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS users (id TEXT PRIMARY KEY, username TEXT NOT NULL, password TEXT NOT NULL, created_at TEXT)"); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestBootstrapAdmin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "users.db")
	db := openAuthTestDB(t, path)
	repo := NewAuthRepository(db)
	service := NewAuthService(repo, "test")
	for _, credentials := range [][2]string{
		{"", ""}, {"operator", ""}, {"", "password"}, {"your-super-username-admin", "password"},
		{"operator", "your-super-password-admin"}, {"operator", strings.Repeat("é", 37)},
	} {
		if created, err := service.BootstrapAdmin(credentials[0], credentials[1]); err == nil || created {
			t.Fatal("invalid bootstrap credentials accepted")
		}
	}
	if created, err := service.BootstrapAdmin("operator", "original-password"); err != nil || !created {
		t.Fatalf("bootstrap = %v, %v", created, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	repo = NewAuthRepository(openAuthTestDB(t, path))
	service = NewAuthService(repo, "test")
	if inserted, err := repo.createInitialUser(User{Username: "second-admin", Password: "test-hash"}); err != nil || inserted {
		t.Fatalf("conditional bootstrap insert into populated database = %v, %v", inserted, err)
	}
	for _, credentials := range [][2]string{{"", ""}, {"operator", ""}, {"operator", "new-password"}, {"other", "new-password"}} {
		if created, err := service.BootstrapAdmin(credentials[0], credentials[1]); err != nil || created {
			t.Fatalf("restart bootstrap = %v, %v", created, err)
		}
	}
	if count, err := repo.CountUsers(); err != nil || count != 1 {
		t.Fatalf("count after restart = %d, %v", count, err)
	}
	user, err := repo.GetUserByUsername("operator")
	if err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte("original-password")); err != nil {
		t.Fatal("restart changed the stored password")
	}
}
