package backup

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/dendianugerah/velld/internal/connection"
)

func TestPostgresToolsMatchConnectionTLS(t *testing.T) {
	dir := useTestClientDir(t)
	writeTestClient(t, dir, "pg_dump", "")
	writeTestClient(t, dir, "psql", "")
	t.Setenv("PGSSLMODE", "allow")
	t.Setenv("PGSERVICE", "unrelated")
	t.Setenv("MYSQL_PWD", "unrelated")
	s := &BackupService{}
	for _, tc := range []struct {
		tls  bool
		mode string
	}{{true, "require"}, {false, "disable"}} {
		conn := &connection.StoredConnection{Type: "postgresql", SSL: tc.tls, DatabaseName: "Inventory 2026"}
		for _, cmd := range []*exec.Cmd{s.createPgDumpCmd(conn), s.createPsqlRestoreCmd(conn)} {
			if !slices.Contains(cmd.Env, "PGSSLMODE="+tc.mode) || slices.Contains(cmd.Env, "PGSERVICE=unrelated") ||
				slices.Contains(cmd.Env, "MYSQL_PWD=unrelated") || !slices.Contains(cmd.Args, "dbname='Inventory 2026'") {
				t.Fatalf("incorrect TLS, credentials or database argument: %v %v", cmd.Args, cmd.Env)
			}
		}
	}
}

func TestDumpHonorsOperationCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake client is a shell script")
	}
	dir := useTestClientDir(t)
	writeTestClient(t, dir, "mysqldump", "#!/bin/sh\nexec sleep 30\n")
	s := &BackupService{}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := s.runDumpContext(ctx, &connection.StoredConnection{Type: "mysql", Host: "localhost", Port: 3306}, filepath.Join(dir, "backup.sql"))
	if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Fatalf("dump did not stop promptly on cancellation: elapsed=%v, err=%v, ctx=%v", time.Since(start), err, ctx.Err())
	}
}

func TestBackupSSHTunnelHonorsOperationCancellation(t *testing.T) {
	t.Setenv("VELLD_DATA_ALLOWED_HOSTS", "127.0.0.1")
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(knownHosts, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VELLD_SSH_KNOWN_HOSTS", knownHosts)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	s := &BackupService{}
	tunnel, _, _, err := s.setupSSHTunnelIfNeeded(ctx, &connection.StoredConnection{
		SSHEnabled: true, SSHHost: "127.0.0.1", SSHPort: 1, SSHUsername: "test-user", SSHPassword: "test-password",
		Host: "127.0.0.1", Port: 5432,
	})
	if !errors.Is(err, context.Canceled) || tunnel != nil {
		t.Fatalf("cancelled SSH startup: tunnel = %v, error = %v", tunnel, err)
	}
}

func useTestClientDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	previous := common.CommonBinaryPaths[runtime.GOOS]
	common.CommonBinaryPaths[runtime.GOOS] = []string{dir}
	t.Cleanup(func() { common.CommonBinaryPaths[runtime.GOOS] = previous })
	return dir
}

func writeTestClient(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, common.GetPlatformExecutableName(name)), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestMariaDBToolsUseTLSFlags(t *testing.T) {
	dir := useTestClientDir(t)
	writeTestClient(t, dir, "mysqldump", "")
	writeTestClient(t, dir, "mysql", "")
	s := &BackupService{}
	conn := &connection.StoredConnection{Type: "mysql", SSL: true}
	for _, cmd := range []*exec.Cmd{s.createMySQLDumpCmd(conn, "backup.sql"), s.createMySQLRestoreCmd(conn)} {
		if !slices.Contains(cmd.Args, "--ssl") || !slices.Contains(cmd.Args, "--ssl-verify-server-cert") ||
			slices.Contains(cmd.Args, "--skip-ssl") || slices.Contains(cmd.Args, "--ssl-mode=REQUIRED") {
			t.Fatalf("unexpected MariaDB TLS flags: %v", cmd.Args)
		}
	}
}

func TestBackupAndRestorePassCredentialsOutsideArgs(t *testing.T) {
	dir := useTestClientDir(t)
	for _, name := range []string{"pg_dump", "psql", "mysqldump", "mysql", "mongodump", "mongorestore"} {
		writeTestClient(t, dir, name, "")
	}
	password := " test-'#colon: \"secret\"\n\\ends "
	t.Setenv("PGPASSWORD", "inherited")
	t.Setenv("MYSQL_PWD", "inherited")
	s := &BackupService{}
	conn := &connection.StoredConnection{Host: "db.example", Port: 1234, Username: "test-user", DatabaseName: "test_db", Password: password}
	checkArgs := func(cmd *exec.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatal("no command was created")
		}
		for _, arg := range cmd.Args {
			if strings.Contains(arg, password) || arg == "--password" {
				t.Fatal("password passed as a command argument")
			}
		}
	}
	checkEnv := func(cmd *exec.Cmd, key, value string) {
		t.Helper()
		checkArgs(cmd)
		var matches []string
		for _, pair := range cmd.Environ() {
			if strings.HasPrefix(pair, key+"=") {
				matches = append(matches, pair)
			}
		}
		if len(matches) != 1 || matches[0] != key+"="+value {
			t.Fatalf("%s was not set to the connection credential", key)
		}
	}
	checkEnv(s.createPgDumpCmd(conn), "PGPASSWORD", password)
	checkEnv(s.createPsqlRestoreCmd(conn), "PGPASSWORD", password)
	for _, dbType := range []string{"mysql", "mariadb"} {
		conn.Type = dbType
		checkEnv(s.createMySQLDumpCmd(conn, "backup.sql"), "MYSQL_PWD", password)
		checkEnv(s.createMySQLRestoreCmd(conn), "MYSQL_PWD", password)
	}
	conn.Password = ""
	checkEnv(s.createMySQLDumpCmd(conn, "backup.sql"), "MYSQL_PWD", "")
	checkEnv(s.createMySQLRestoreCmd(conn), "MYSQL_PWD", "")
	conn.Password = password

	checkConfig := func(cmd *exec.Cmd, cleanup func(), err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		checkArgs(cmd)
		if len(cmd.Args) < 3 || cmd.Args[len(cmd.Args)-2] != "--config" {
			t.Fatal("MongoDB command does not use a config file")
		}
		path := cmd.Args[len(cmd.Args)-1]
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatalf("config file mode = %o, want 0600", info.Mode().Perm())
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var decoded string
		if err := json.Unmarshal([]byte(strings.TrimPrefix(string(data), "password: ")), &decoded); err != nil || decoded != password {
			t.Fatal("config file did not preserve the credential")
		}
		cleanup()
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("MongoDB credentials file was not removed")
		}
	}
	checkConfig(s.createMongoDumpCmd(conn, "backup.archive"))
	checkConfig(s.createMongoRestoreCmd(conn, "backup.archive"))
}

func TestPostgresRestoreInputOnlyRewritesDumpPrologue(t *testing.T) {
	prefix := "-- PostgreSQL database dump\n\n\\restrict test\nSET lock_timeout = 0;\n"
	body := "SET client_encoding = 'UTF8';\nSELECT pg_catalog.set_config('search_path', '', false);\n" +
		"COPY public.examples (label) FROM stdin;\nSET transaction_timeout = 0;\n\\.\n"
	for _, tc := range []struct{ name, input, want string }{
		{"newer dump", prefix + "SET transaction_timeout = 0;\n" + body,
			prefix + "SELECT pg_catalog.set_config(name, '0', false) FROM pg_catalog.pg_settings WHERE name = 'transaction_timeout';\n" + body},
		{"older dump", prefix + body, prefix + body},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader, err := postgresRestoreInput(strings.NewReader(tc.input))
			if err != nil {
				t.Fatal(err)
			}
			output, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			if string(output) != tc.want {
				t.Fatalf("restore input = %q, want %q", output, tc.want)
			}
		})
	}
}
