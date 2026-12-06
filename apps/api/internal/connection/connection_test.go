package connection

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/pressly/goose"
)

func newTestConnectionRepo(t *testing.T) *ConnectionRepository {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "velld.db")+"?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(db, "../database/migrations"); err != nil {
		t.Fatal(err)
	}
	crypto, err := common.NewEncryptionService(strings.Repeat("42", 32))
	if err != nil {
		t.Fatal(err)
	}
	return NewConnectionRepository(db, crypto)
}

func addConnectionUser(t *testing.T, repo *ConnectionRepository, name string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := repo.db.Exec("INSERT INTO users (id, username, password) VALUES (?, ?, ?)", id, name, "not-used"); err != nil {
		t.Fatal(err)
	}
	return id
}

type backupEffectLog struct{ calls int }

func (b *backupEffectLog) CleanupS3BackupsForConnection(string) error {
	b.calls++
	return nil
}

func (b *backupEffectLog) RenameS3FolderForConnection(string, string, string) error {
	b.calls++
	return nil
}

func TestConnectionRoutesScopeByOwner(t *testing.T) {
	repo := newTestConnectionRepo(t)
	owner := addConnectionUser(t, repo, "owner")
	other := addConnectionUser(t, repo, "other")
	if err := repo.Save(StoredConnection{ID: "owned", Name: "original", Type: "postgresql", UserID: owner}); err != nil {
		t.Fatal(err)
	}
	effects := &backupEffectLog{}
	h := NewConnectionHandler(NewConnectionService(repo, NewConnectionManager()), effects)
	for _, tc := range []struct {
		name string
		fn   http.HandlerFunc
		body string
	}{
		{"detail", h.GetConnection, ""},
		{"delete", h.DeleteConnection, ""},
		{"discover", h.DiscoverDatabases, ""},
		{"selection", h.UpdateSelectedDatabases, `{"databases":["changed"]}`},
		{"settings", h.UpdateConnectionSettings, `{"s3_cleanup_on_retention":true}`},
		{"update", h.UpdateConnection, `{"id":"owned","name":"changed","type":"postgresql"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var bodies []string
			for _, id := range []string{"owned", "missing"} {
				body := strings.ReplaceAll(tc.body, "owned", id)
				r := httptest.NewRequest(http.MethodPost, "/?cleanup_s3=true", strings.NewReader(body))
				r = r.WithContext(context.WithValue(r.Context(), "user", jwt.MapClaims{"user_id": other.String()}))
				r = mux.SetURLVars(r, map[string]string{"id": id})
				w := httptest.NewRecorder()
				tc.fn(w, r)
				if w.Code != http.StatusNotFound {
					t.Fatalf("status for %q: %d: %s", id, w.Code, w.Body)
				}
				bodies = append(bodies, w.Body.String())
			}
			if bodies[0] != bodies[1] {
				t.Fatalf("foreign and missing responses differ: %q", bodies)
			}
		})
	}
	conn, err := repo.GetOwnedConnection("owned", owner)
	if err != nil {
		t.Fatal(err)
	}
	if conn.Name != "original" || conn.S3CleanupOnRetention || len(conn.SelectedDatabases) != 0 || effects.calls != 0 {
		t.Fatal("unauthorized request changed connection or called backup service")
	}

	r := httptest.NewRequest(http.MethodDelete, "/?cleanup_s3=true", nil)
	r = r.WithContext(context.WithValue(r.Context(), "user", jwt.MapClaims{"user_id": owner.String()}))
	r = mux.SetURLVars(r, map[string]string{"id": "owned"})
	w := httptest.NewRecorder()
	h.DeleteConnection(w, r)
	if w.Code != http.StatusNoContent || effects.calls != 1 {
		t.Fatalf("owner delete: status %d, cleanup calls %d", w.Code, effects.calls)
	}
}

func TestSelectedDatabasesRoundTrip(t *testing.T) {
	repo := newTestConnectionRepo(t)
	owner := addConnectionUser(t, repo, "owner")
	conn := StoredConnection{ID: "owned", Type: "postgresql", UserID: owner}
	if err := repo.Save(conn); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.db.Exec("UPDATE connections SET selected_databases = ? WHERE id = ?", "old,,another", conn.ID); err != nil {
		t.Fatal(err)
	}
	verify := func(want []string) {
		t.Helper()
		stored, err := repo.GetOwnedConnection(conn.ID, owner)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(stored.SelectedDatabases, want) {
			t.Fatalf("got %q, want %q", stored.SelectedDatabases, want)
		}
	}
	verify([]string{"old", "another"})
	service := NewConnectionService(repo, nil)
	want := []string{"sales,2026", `["quoted"]`, " leading and trailing "}
	if err := service.UpdateSelectedDatabases(&conn, want); err != nil {
		t.Fatal(err)
	}
	verify(want)
	if err := service.UpdateSelectedDatabases(&conn, nil); err != nil {
		t.Fatal(err)
	}
	verify(nil)
}

func TestValidateSelectedDatabases(t *testing.T) {
	for _, tc := range []struct {
		engine string
		names  []string
	}{
		{"postgresql", []string{""}},
		{"postgresql", []string{"one", "one"}},
		{"postgresql", []string{"nul\x00"}},
		{"postgresql", []string{strings.Repeat("a", 64)}},
		{"postgresql", make([]string, 257)},
		{"mysql", []string{"has.dot"}},
		{"mongodb", []string{"has space"}},
		{"sqlite", []string{"main"}},
		{"d1", []string{"db"}},
	} {
		if err := validateSelectedDatabases(tc.engine, tc.names); err == nil {
			t.Errorf("accepted invalid %s selection", tc.engine)
		}
	}
}
