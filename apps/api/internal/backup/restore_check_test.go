package backup

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dendianugerah/velld/internal/connection"
	"github.com/google/uuid"
)

func assertRestoreCheck(t *testing.T, s *BackupService, backupID, wantStatus, wantMessage string) {
	t.Helper()
	result, err := s.VerifyBackup(backupID)
	if err != nil {
		t.Fatalf("verify backup: %v", err)
	}
	if result.VerificationStatus == nil || *result.VerificationStatus != wantStatus ||
		result.VerificationMessage == nil || !strings.Contains(*result.VerificationMessage, wantMessage) ||
		result.VerifiedAt == nil {
		t.Fatalf("restore check = %s: %s, want %s containing %q", deref(result.VerificationStatus),
			deref(result.VerificationMessage), wantStatus, wantMessage)
	}
	listed, _, err := s.backupRepo.GetAllBackupsWithPagination(BackupListOptions{UserID: mustBackupOwner(t, s, backupID), Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	for _, backup := range listed {
		if backup.ID.String() == backupID {
			if backup.VerificationStatus == nil || *backup.VerificationStatus != wantStatus {
				t.Fatalf("backup history shows restore check %v, want %s", backup.VerificationStatus, wantStatus)
			}
			t.Logf("restore check %s: %s", wantStatus, *result.VerificationMessage)
			return
		}
	}
	t.Fatalf("backup %s missing from backup history", backupID)
}

func mustBackupOwner(t *testing.T, s *BackupService, backupID string) uuid.UUID {
	t.Helper()
	backup, err := s.backupRepo.GetBackup(backupID)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := s.connStorage.GetConnection(backup.ConnectionID)
	if err != nil {
		t.Fatal(err)
	}
	return conn.UserID
}

func TestInspectDump(t *testing.T) {
	dir := t.TempDir()
	pgPath := filepath.Join(dir, "shop.sql.gz")
	file, err := os.Create(pgPath)
	if err != nil {
		t.Fatal(err)
	}
	writer := gzip.NewWriter(file)
	_, _ = writer.Write([]byte("-- Dumped from database version 16.4 (Debian 16.4-1)\n" +
		"CREATE TABLE public.a (id integer);\nCREATE UNLOGGED TABLE public.b (id integer);\n" +
		"ALTER TABLE public.a OWNER TO app;\nGRANT SELECT ON TABLE public.a TO \"Read Only\", PUBLIC;\n" +
		"GRANT SELECT ON TABLE public.a TO \"Reader, Inc.\" WITH GRANT OPTION;\n" +
		"ALTER DEFAULT PRIVILEGES FOR ROLE \"Schema Owner\" IN SCHEMA public GRANT SELECT ON TABLES TO reporting;\n" +
		"COPY public.a (id) FROM stdin;\n1\n2\n\\.\nCOPY public.b (id) FROM stdin;\n3\n\\.\n"))
	_ = writer.Close()
	_ = file.Close()
	pg, err := inspectDump("postgresql", pgPath)
	if err != nil || pg.serverVersion != "16.4" || pg.tables != 2 || pg.rows != 3 ||
		!slices.Equal(pg.roles, []string{"app", "Read Only", "Reader, Inc.", "Schema Owner", "reporting"}) {
		t.Fatalf("postgres dump summary = %+v, %v", pg, err)
	}

	mysqlPath := filepath.Join(dir, "shop.sql")
	if err := os.WriteFile(mysqlPath, []byte("-- Server version\t10.11.6-MariaDB-0+deb12u1\n"+
		"CREATE TABLE `a` (id int);\n/*!50001 CREATE VIEW `v` AS SELECT 1 */;\nINSERT INTO `a` VALUES (1),(2);\n"), 0600); err != nil {
		t.Fatal(err)
	}
	my, err := inspectDump("mysql", mysqlPath)
	if err != nil || my.serverVersion != "10.11.6-MariaDB-0+deb12u1" || my.tables != 1 || len(my.roles) != 0 {
		t.Fatalf("mysql dump summary = %+v, %v", my, err)
	}

	empty := filepath.Join(dir, "shop.archive")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := inspectDump("mongodb", empty); err == nil {
		t.Fatal("expected an empty MongoDB archive to be rejected")
	}
}

func TestRestoreCheckTargetMatchesSourceServer(t *testing.T) {
	for _, tc := range []struct{ dbType, version, image string }{
		{"postgresql", "16.4 (Debian 16.4-1)", "postgres:16"},
		{"postgresql", "", "postgres:17"},
		{"mysql", "8.0.40", "mysql:8.0"},
		{"mysql", "10.11.6-MariaDB-0+deb12u1", "mariadb:10.11"},
		{"mariadb", "", "mariadb:11.4"},
		{"mysql", "", "mysql:8.4"},
		{"mongodb", "", "mongo:7.0"},
	} {
		target := restoreCheckTargetFor(tc.dbType, tc.version, "shop")
		if target.image != tc.image || target.conn.DatabaseName != "shop" || target.conn.Type != tc.dbType {
			t.Errorf("%s %q: target %s/%+v, want %s", tc.dbType, tc.version, target.image, target.conn, tc.image)
		}
	}
}

func TestMongoRestoreCheckTargetRequiresAuthentication(t *testing.T) {
	target := restoreCheckTargetFor("mongodb", "", "shop")
	if target.conn.Username != "velld" || len(target.conn.Password) != 32 || target.conn.MongoAuthSource != "admin" {
		t.Fatal("MongoDB restore checks must use generated admin credentials")
	}
	wantEnv := []string{"MONGO_INITDB_ROOT_USERNAME=" + target.conn.Username, "MONGO_INITDB_ROOT_PASSWORD=" + target.conn.Password}
	if !slices.Equal(target.env, wantEnv) {
		t.Fatal("MongoDB restore-check container must enable authentication with its connection credentials")
	}
	if another := restoreCheckTargetFor("mongodb", "", "shop"); another.conn.Password == target.conn.Password {
		t.Fatal("MongoDB restore checks must not share credentials")
	}
}

func TestLoadRestoreDumpKeepsLocalArtifacts(t *testing.T) {
	dir := t.TempDir()
	service := &BackupService{backupDir: dir}
	for _, tc := range []struct {
		name, contents, wantError string
	}{
		{name: "readable", contents: "archive"},
		{name: "empty", wantError: "The backup file is unreadable: backup file is empty"},
		{name: "missing", wantError: "The backup file is unavailable: backup file not found locally and no S3 object key available"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name+".archive")
			if tc.name != "missing" {
				if err := os.WriteFile(path, []byte(tc.contents), 0600); err != nil {
					t.Fatal(err)
				}
			}
			backup := &Backup{Path: path, Status: "completed"}
			file, _, cleanup, err := service.loadRestoreDump(t.Context(), backup, uuid.Nil, "mongodb", "The backup file")
			if tc.wantError == "" {
				if err != nil || file != path {
					t.Fatalf("load restore dump = %q, %v", file, err)
				}
				cleanup()
			} else if err == nil || err.Error() != tc.wantError || cleanup != nil {
				t.Fatalf("load restore dump error = %v, want %q and no cleanup", err, tc.wantError)
			}
			if tc.name != "missing" {
				if got, err := os.ReadFile(path); err != nil || string(got) != tc.contents {
					t.Fatalf("local artifact changed: %q, %v", got, err)
				}
			}
		})
	}
}

func TestBackupDatabaseName(t *testing.T) {
	id := uuid.New()
	conn := &connection.StoredConnection{DatabaseName: "fallback"}
	backup := &Backup{ID: id, Path: "/backups/conn/my_shop_db_20260101_120000_" + id.String() + ".sql.gz"}
	if got := backupDatabaseName(backup, conn); got != "my_shop_db" {
		t.Fatalf("database name = %q", got)
	}
	backup.Path = "/backups/legacy.sql"
	if got := backupDatabaseName(backup, conn); got != "fallback" {
		t.Fatalf("legacy database name = %q", got)
	}
}

func TestRestoreCheckSkippedWithoutDocker(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "missing.sock"))
	s := newTestBackupService(t)
	s.restoreChecks.docker = newDockerEngine()
	conn := saveTestConnection(t, s, connection.StoredConnection{Type: "postgresql", DatabaseName: "shop"})
	id := uuid.New()
	now := time.Now()
	if err := s.backupRepo.CreateBackup(&Backup{ID: id, ConnectionID: conn.ID, Status: "completed",
		Path: filepath.Join(s.backupDir, "missing.sql.gz"), StartedTime: now, CompletedTime: &now,
		CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	assertRestoreCheck(t, s, id.String(), VerificationSkipped, "Docker is not reachable")
	if !strings.Contains(*mustVerification(t, s, id.String()).VerificationMessage, "docker.sock") {
		t.Fatal("skip message should explain how to enable restore checks")
	}
}

func mustVerification(t *testing.T, s *BackupService, id string) *BackupVerification {
	t.Helper()
	backup, err := s.backupRepo.GetBackup(id)
	if err != nil {
		t.Fatal(err)
	}
	return &backup.BackupVerification
}

func deref(value *string) string {
	if value == nil {
		return "<nil>"
	}
	return *value
}

func TestManagedContainerNamingAndLabels(t *testing.T) {
	for _, tc := range []struct {
		prefix, dbName, wantPattern string
	}{
		{"velld-test", "shop", `^velld-test-shop-[0-9a-f]{6}$`},
		{"velld-test", "My_App DB!@#", `^velld-test-my-app-db-[0-9a-f]{6}$`},
		{"velld-test", "", `^velld-test-[0-9a-f]{6}$`},
		{"velld-pitr", "orders_prod", `^velld-pitr-orders-prod-[0-9a-f]{6}$`},
		{"velld-restore-check", "billing", `^velld-restore-check-billing-[0-9a-f]{6}$`},
		{"velld-schema-diff", "analytics", `^velld-schema-diff-analytics-[0-9a-f]{6}$`},
		{"velld-upgrade-check", "a_very_long_database_name_exceeding_twenty_four_chars", `^velld-upgrade-check-a-very-long-database-nam-[0-9a-f]{6}$`},
	} {
		got := managedContainerName(tc.prefix, tc.dbName)
		if !regexp.MustCompile(tc.wantPattern).MatchString(got) {
			t.Errorf("managedContainerName(%q, %q) = %q, want match %s", tc.prefix, tc.dbName, got, tc.wantPattern)
		}
	}

	labels := managedContainerLabels(selfComposeInfo{}, containerPurpose{service: "test-db", prefix: "velld-test", dbName: "shop"}, true)
	if labels[composeProjectLabel] != "velld" || labels[composeServiceLabel] != "test-db" ||
		labels[composeOneOffLabel] != "False" || labels[composeContainerNumLabel] != "1" ||
		labels[composeConfigHashLabel] != "velld" || labels[velldManagedLabel] != "true" ||
		labels[backupBranchLabel] != "true" {
		t.Fatalf("unexpected test-db labels: %+v", labels)
	}

	custom := managedContainerLabels(selfComposeInfo{
		project:     "my-velld",
		configFiles: "/srv/velld/docker-compose.yml",
		workingDir:  "/srv/velld",
	}, containerPurpose{service: "upgrade-check", prefix: "velld-upgrade-check", dbName: "shop", label: pg18Label}, false)
	if custom[composeProjectLabel] != "my-velld" || custom[composeServiceLabel] != "upgrade-check" ||
		custom[composeConfigFilesLabel] != "/srv/velld/docker-compose.yml" ||
		custom[composeWorkingDirLabel] != "/srv/velld" ||
		custom[velldManagedLabel] != "true" || custom[pg18Label] != "true" {
		t.Fatalf("unexpected upgrade-check labels: %+v", custom)
	}
}

func TestDockerStartSetsNameAndComposeLabels(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "docker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	hostname, _ := os.Hostname()
	var createdName string
	var createdSpec struct {
		Labels map[string]string
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/images/postgres:18/json":
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && r.URL.Path == "/containers/"+hostname+"/json":
			_, _ = w.Write([]byte(`{"Config":{"Labels":{"com.docker.compose.project":"velld"}},"HostConfig":{"NetworkMode":"velld_default"},"NetworkSettings":{"Networks":{"velld_default":{"IPAddress":"172.18.0.2"}}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/containers/create":
			createdName = r.URL.Query().Get("name")
			if err := json.NewDecoder(r.Body).Decode(&createdSpec); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"Id":"cid-123"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/containers/cid-123/start":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/containers/cid-123/json":
			_, _ = w.Write([]byte(`{"NetworkSettings":{"Networks":{"velld_default":{"IPAddress":"172.18.0.3"}},"Ports":{"5432/tcp":[{"HostIp":"127.0.0.1","HostPort":"55432"}]}}}`))
		default:
			http.NotFound(w, r)
		}
	})}
	t.Cleanup(func() {
		_ = server.Close()
		_ = listener.Close()
	})
	go server.Serve(listener)

	t.Setenv("DOCKER_HOST", "unix://"+socket)
	engine := newDockerEngine()
	got, err := engine.startConfigured(context.Background(), "postgres:18", 5432, []string{"POSTGRES_DB=shop"}, true, containerPurpose{
		service: "test-db",
		prefix:  "velld-test",
		dbName:  "shop",
	}, map[string]any{"Labels": map[string]string{"extra.label": "ok"}})
	if err != nil {
		t.Fatalf("startConfigured: %v", err)
	}
	if got.id != "cid-123" || got.publishedPort != 55432 {
		t.Fatalf("unexpected container: %+v", got)
	}
	if !regexp.MustCompile(`^velld-test-shop-[0-9a-f]{6}$`).MatchString(createdName) {
		t.Fatalf("container name = %q, want velld-test-shop-<hex6>", createdName)
	}
	for k, want := range map[string]string{
		composeProjectLabel: "velld",
		composeServiceLabel: "test-db",
		composeOneOffLabel:  "False",
		velldManagedLabel:   "true",
		backupBranchLabel:   "true",
		"extra.label":       "ok",
	} {
		if createdSpec.Labels[k] != want {
			t.Errorf("label %q = %q, want %q", k, createdSpec.Labels[k], want)
		}
	}
}
