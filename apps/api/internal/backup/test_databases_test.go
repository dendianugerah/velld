package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/mattn/go-sqlite3"
	"github.com/pressly/goose"
)

func newTestDatabaseService(t *testing.T, docker *dockerEngine, clock func() time.Time) *BackupService {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if err := goose.Up(db, filepath.Join("..", "database", "migrations")); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	runner := newRestoreCheckRunner()
	if docker != nil {
		runner.docker = docker
	}
	if clock != nil {
		runner.now = clock
	}
	return &BackupService{
		backupRepo:    NewBackupRepository(db),
		backupDir:     t.TempDir(),
		restoreChecks: runner,
	}
}

type fakeDockerServer struct {
	mu           sync.Mutex
	containers   map[string]listedDockerContainer
	deleteCalls  []string
	failDeletes  bool
	createBodies []map[string]any
	server       *httptest.Server
}

func newFakeDockerServer(t *testing.T) (*fakeDockerServer, *dockerEngine) {
	t.Helper()
	f := &fakeDockerServer{
		containers: map[string]listedDockerContainer{},
	}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/_ping":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/images/"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"Id":"img-1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/containers/json":
			var filters map[string][]string
			_ = json.Unmarshal([]byte(r.URL.Query().Get("filters")), &filters)
			var out []listedDockerContainer
			for _, c := range f.containers {
				match := true
				for _, lf := range filters["label"] {
					if k, v, hasVal := strings.Cut(lf, "="); hasVal {
						if c.Labels[k] != v {
							match = false
							break
						}
					} else if _, ok := c.Labels[lf]; !ok {
						match = false
						break
					}
				}
				if match {
					out = append(out, c)
				}
			}
			_ = json.NewEncoder(w).Encode(out)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/containers/") && strings.HasSuffix(r.URL.Path, "/json"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"NetworkSettings":{"Ports":{"5432/tcp":[{"HostPort":"54321"}],"3306/tcp":[{"HostPort":"33061"}]}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/containers/create":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.createBodies = append(f.createBodies, body)
			id := "cid-" + uuid.NewString()[:8]
			labels := map[string]string{}
			if raw, ok := body["Labels"].(map[string]any); ok {
				for k, v := range raw {
					if s, ok := v.(string); ok {
						labels[k] = s
					}
				}
			}
			f.containers[id] = listedDockerContainer{Id: id, Created: time.Now().Unix(), Labels: labels}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"Id": id})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/start"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/containers/"):
			f.deleteCalls = append(f.deleteCalls, r.URL.Path+"?"+r.URL.RawQuery)
			if f.failDeletes {
				http.Error(w, "docker daemon unavailable", http.StatusInternalServerError)
				return
			}
			id := strings.TrimPrefix(r.URL.Path, "/containers/")
			if _, ok := f.containers[id]; !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			delete(f.containers, id)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.server.Close)

	serverURL, _ := url.Parse(f.server.URL)
	baseClient := f.server.Client()
	engine := &dockerEngine{
		client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				clone := req.Clone(req.Context())
				clone.URL.Scheme = serverURL.Scheme
				clone.URL.Host = serverURL.Host
				return baseClient.Transport.RoundTrip(clone)
			}),
		},
	}
	return f, engine
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDisposableContainerResourceLimitsAndLogConfig(t *testing.T) {
	fake, engine := newFakeDockerServer(t)

	// Start a postgres and a mysql disposable container and inspect HostConfig sent to Docker.
	_, err := engine.start(context.Background(), "postgres:16-alpine", 5432, nil, true, containerPurpose{
		service: "test-db", prefix: "velld-test", dbName: "shop", engine: "postgresql",
		installID: "inst-1", branchID: "br-1",
	})
	if err != nil && !strings.Contains(err.Error(), "inspect") {
		t.Fatalf("unexpected start error: %v", err)
	}
	_, _ = engine.start(context.Background(), "mysql:8.4", 3306, nil, true, containerPurpose{
		service: "test-db", prefix: "velld-test", dbName: "billing", engine: "mysql",
		installID: "inst-1", branchID: "br-2",
	})

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.createBodies) != 2 {
		t.Fatalf("createBodies = %d, want 2", len(fake.createBodies))
	}

	pgHost := fake.createBodies[0]["HostConfig"].(map[string]any)
	if int64(pgHost["Memory"].(float64)) != 512*1024*1024 {
		t.Errorf("pg Memory = %v, want 512MB", pgHost["Memory"])
	}
	if int64(pgHost["NanoCpus"].(float64)) != 1_000_000_000 {
		t.Errorf("pg NanoCpus = %v, want 1e9", pgHost["NanoCpus"])
	}
	if int64(pgHost["PidsLimit"].(float64)) != 256 {
		t.Errorf("pg PidsLimit = %v, want 256", pgHost["PidsLimit"])
	}
	logCfg := pgHost["LogConfig"].(map[string]any)
	if logCfg["Type"] != "json-file" {
		t.Errorf("LogConfig.Type = %v, want json-file", logCfg["Type"])
	}
	logOpts := logCfg["Config"].(map[string]any)
	if logOpts["max-size"] != "10m" || logOpts["max-file"] != "2" {
		t.Errorf("LogConfig.Config = %v, want max-size=10m max-file=2", logOpts)
	}

	mysqlHost := fake.createBodies[1]["HostConfig"].(map[string]any)
	if int64(mysqlHost["Memory"].(float64)) != 768*1024*1024 {
		t.Errorf("mysql Memory = %v, want 768MB", mysqlHost["Memory"])
	}
}

func TestTestDatabaseCapsOwnerIsolationAndIdempotentDelete(t *testing.T) {
	t.Setenv("VELLD_MAX_TEST_DATABASES", "3")
	t.Setenv("VELLD_MAX_TEST_DATABASES_PER_USER", "2")
	t.Setenv("VELLD_TEST_DB_MIN_FREE_MB", "0")

	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	fake, engine := newFakeDockerServer(t)
	svc := newTestDatabaseService(t, engine, func() time.Time { return now })

	userA := uuid.New()
	userB := uuid.New()

	rec1, err := svc.reserveTestDatabaseLease(userA, "backup", "bk-1", "shop", "postgresql")
	if err != nil {
		t.Fatalf("reserve 1: %v", err)
	}
	fake.containers["c-1"] = listedDockerContainer{Id: "c-1", Created: now.Unix(), Labels: map[string]string{
		backupBranchLabel: "true", velldInstallIDLabel: rec1.InstallID, velldBranchIDLabel: rec1.ID,
	}}
	_ = svc.attachTestDatabaseContainer(rec1.ID, "c-1", "velld-test-shop-111111")
	_ = svc.markTestDatabaseRunning(rec1.ID)

	rec2, err := svc.reserveTestDatabaseLease(userA, "backup", "bk-1", "shop", "postgresql")
	if err != nil {
		t.Fatalf("reserve 2: %v", err)
	}
	_ = svc.markTestDatabaseRunning(rec2.ID)

	// Per-user cap (2) blocks user A's 3rd copy.
	if _, err := svc.reserveTestDatabaseLease(userA, "backup", "bk-1", "shop", "postgresql"); !errors.Is(err, errBranchLimitReached) {
		t.Fatalf("user A 3rd reserve err = %v, want errBranchLimitReached", err)
	}

	// User B can take the 3rd instance slot.
	rec3, err := svc.reserveTestDatabaseLease(userB, "backup", "bk-2", "crm", "mysql")
	if err != nil {
		t.Fatalf("user B reserve: %v", err)
	}
	_ = svc.markTestDatabaseRunning(rec3.ID)

	// Instance cap (3) blocks user B's 2nd copy.
	if _, err := svc.reserveTestDatabaseLease(userB, "backup", "bk-2", "crm", "mysql"); !errors.Is(err, errBranchLimitReached) {
		t.Fatalf("instance cap err = %v, want errBranchLimitReached", err)
	}

	// Owner-scoped listing: user B sees only rec3, never user A's copies.
	listB, err := svc.ListTestDatabases(userB, "")
	if err != nil {
		t.Fatalf("list user B: %v", err)
	}
	if len(listB) != 1 || listB[0].ID != rec3.ID {
		t.Fatalf("user B list = %+v, want only %s", listB, rec3.ID)
	}

	// User B cannot delete user A's copy.
	if _, err := svc.DeleteTestDatabase(context.Background(), userB, rec1.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("cross-owner delete err = %v, want sql.ErrNoRows", err)
	}

	// User A deletes rec1 -> container removed with force=true&v=true.
	deleted, err := svc.DeleteTestDatabase(context.Background(), userA, rec1.ID)
	if err != nil {
		t.Fatalf("delete rec1: %v", err)
	}
	if deleted.State != testDBStateDeleted {
		t.Errorf("deleted.State = %q, want deleted", deleted.State)
	}
	if len(fake.deleteCalls) != 1 || fake.deleteCalls[0] != "/containers/c-1?force=true&v=true" {
		t.Errorf("deleteCalls = %v, want [/containers/c-1?force=true&v=true]", fake.deleteCalls)
	}

	// Second delete is idempotent.
	deletedAgain, err := svc.DeleteTestDatabase(context.Background(), userA, rec1.ID)
	if err != nil || deletedAgain.State != testDBStateDeleted {
		t.Fatalf("idempotent delete = (%+v, %v), want deleted without error", deletedAgain, err)
	}
}

func TestTestDatabaseReconciliationExpiryRestartAndRetry(t *testing.T) {
	t.Setenv("VELLD_TEST_DB_MIN_FREE_MB", "0")
	current := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	fake, engine := newFakeDockerServer(t)
	svc := newTestDatabaseService(t, engine, func() time.Time { return current })
	user := uuid.New()

	// 1. Interrupted provisioning row (no container_id persisted yet, but Docker has a labeled container).
	abandoned, err := svc.reserveTestDatabaseLease(user, "backup", "bk-1", "shop", "postgresql")
	if err != nil {
		t.Fatalf("reserve abandoned: %v", err)
	}
	fake.containers["c-abandoned"] = listedDockerContainer{
		Id: "c-abandoned", Created: current.Unix(),
		Labels: map[string]string{
			backupBranchLabel: "true", velldInstallIDLabel: abandoned.InstallID, velldBranchIDLabel: abandoned.ID,
		},
	}

	// 2. Running copy that will expire after 24h.
	running, err := svc.reserveTestDatabaseLease(user, "backup", "bk-1", "shop", "postgresql")
	if err != nil {
		t.Fatalf("reserve running: %v", err)
	}
	fake.containers["c-running"] = listedDockerContainer{
		Id: "c-running", Created: current.Unix(),
		Labels: map[string]string{
			backupBranchLabel: "true", velldInstallIDLabel: running.InstallID, velldBranchIDLabel: running.ID,
		},
	}
	_ = svc.attachTestDatabaseContainer(running.ID, "c-running", "velld-test-shop-222222")
	_ = svc.markTestDatabaseRunning(running.ID)

	// 3. Another Velld installation's container on the same Docker daemon (must NEVER be touched!).
	fake.containers["c-other-install"] = listedDockerContainer{
		Id: "c-other-install", Created: current.Add(-48 * time.Hour).Unix(),
		Labels: map[string]string{
			backupBranchLabel: "true", velldInstallIDLabel: "other-install-id", velldBranchIDLabel: "other-br",
		},
	}

	// Startup reconciliation cleans the abandoned provisioning container, keeps running & other-install.
	svc.ReconcileTestDatabases(context.Background(), true)
	if _, exists := fake.containers["c-abandoned"]; exists {
		t.Errorf("expected abandoned provisioning container to be removed on startup")
	}
	if _, exists := fake.containers["c-running"]; !exists {
		t.Errorf("expected non-expired running container to stay alive")
	}
	if _, exists := fake.containers["c-other-install"]; !exists {
		t.Errorf("expected other installation's container to remain untouched")
	}

	// Advance clock past 24h TTL while Docker delete fails -> stays in 'deleting' with last_error.
	current = current.Add(backupBranchTTL + time.Minute)
	fake.failDeletes = true
	svc.ReconcileTestDatabases(context.Background(), false)

	items, err := svc.ListTestDatabases(user, "")
	if err != nil {
		t.Fatalf("list after failed delete: %v", err)
	}
	if len(items) != 1 || items[0].State != testDBStateDeleting || items[0].LastError == "" {
		t.Fatalf("items after failed cleanup = %+v, want 1 deleting item with last_error", items)
	}

	// Docker recovers -> next reconciliation deletes the container and marks record deleted.
	fake.failDeletes = false
	svc.ReconcileTestDatabases(context.Background(), false)
	if _, exists := fake.containers["c-running"]; exists {
		t.Errorf("expected expired container to be removed once Docker recovered")
	}
	items, err = svc.ListTestDatabases(user, "")
	if err != nil {
		t.Fatalf("list after recovery: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected 0 active items after cleanup recovery, got %+v", items)
	}
	if _, exists := fake.containers["c-other-install"]; !exists {
		t.Errorf("expected other installation's container to still be untouched")
	}
}

func TestCheckDiskBudgetRejectsWhenBelowThreshold(t *testing.T) {
	t.Setenv("VELLD_TEST_DB_MIN_FREE_MB", "999999999")
	err := checkDiskBudget(os.TempDir())
	if err == nil || !strings.Contains(err.Error(), "insufficient free disk space") {
		t.Fatalf("checkDiskBudget err = %v, want insufficient free disk space", err)
	}

	// Ensure URL query encoding helper stays intact.
	if got := url.PathEscape("cid-123"); got != "cid-123" {
		t.Fatalf("unexpected escape: %s", got)
	}
}
