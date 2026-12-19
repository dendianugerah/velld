package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/dendianugerah/velld/internal/connection"
)

const diagnosticLimit = 256 << 10

type commandDiagnostics struct {
	bytes.Buffer
	truncated bool
}

func (d *commandDiagnostics) Write(p []byte) (int, error) {
	n := len(p)
	if available := diagnosticLimit - d.Len(); n > available {
		p = p[:available]
		d.truncated = true
	}
	_, _ = d.Buffer.Write(p)
	return n, nil
}

func boundedOutput(cmd *exec.Cmd, stderrOnly bool) ([]byte, error) {
	var out commandDiagnostics
	cmd.Stderr = &out
	if !stderrOnly {
		cmd.Stdout = &out
	}
	err := cmd.Run()
	if out.truncated && err == nil {
		err = fmt.Errorf("database command exceeded the diagnostic output limit")
	}
	return out.Bytes(), err
}

func operationCommand(ctx context.Context, template *exec.Cmd) *exec.Cmd {
	cmd := exec.CommandContext(ctx, template.Path, template.Args[1:]...)
	cmd.Env, cmd.Stdin = template.Env, template.Stdin
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

func clientEnvironment() []string {
	env := make([]string, 0)
	for _, key := range []string{"PATH", "SYSTEMROOT", "WINDIR", "TMP", "TEMP", "TMPDIR", "LANG", "LC_ALL", "TZ", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

var databaseHostname = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

func validateToolConnection(conn *connection.StoredConnection) error {
	if _, err := netip.ParseAddr(conn.Host); err != nil && !databaseHostname.MatchString(conn.Host) {
		return fmt.Errorf("database endpoint must be a single hostname or IP address")
	}
	if conn.Port < 1 || conn.Port > 65535 {
		return fmt.Errorf("database port is out of range")
	}
	if strings.ContainsRune(conn.DatabaseName, 0) || strings.ContainsRune(conn.Username, 0) {
		return fmt.Errorf("database name or username contains a NUL")
	}
	if conn.Type == "mongodb" && strings.ContainsAny(conn.DatabaseName, "*?") {
		return fmt.Errorf("MongoDB database names cannot contain namespace wildcards")
	}
	return nil
}

var requiredTools = map[string]string{
	"postgresql": "pg_dump",
	"mysql":      "mysqldump",
	"mariadb":    "mysqldump",
	"mongodb":    "mongodump",
}

func (s *BackupService) verifyBackupTools(dbType string) error {
	if _, ok := requiredTools[dbType]; !ok && dbType != "d1" && dbType != "sqlite" {
		return fmt.Errorf("unsupported database type: %s", dbType)
	}
	return nil
}

func (s *BackupService) setupSSHTunnelIfNeeded(ctx context.Context, conn *connection.StoredConnection) (*connection.SSHTunnel, string, int, error) {
	if !conn.SSHEnabled {
		return nil, conn.Host, conn.Port, nil
	}
	tunnel, err := connection.NewSSHTunnel(conn.SSHHost, conn.SSHPort, conn.SSHUsername, conn.SSHPassword, conn.SSHPrivateKey, conn.Host, conn.Port)
	if err != nil {
		return nil, "", 0, fmt.Errorf("failed to create SSH tunnel: %w", err)
	}
	if err := tunnel.StartContext(ctx); err != nil {
		return nil, "", 0, fmt.Errorf("failed to start SSH tunnel: %w", err)
	}
	return tunnel, "127.0.0.1", tunnel.GetLocalPort(), nil
}

// clientCmd returns nil when the client tool is not installed.
func clientCmd(tool string, env []string, args ...string) *exec.Cmd {
	dir := common.FindBinaryPath("", tool)
	if dir == "" {
		return nil
	}
	cmd := exec.Command(filepath.Join(dir, common.GetPlatformExecutableName(tool)), args...)
	cmd.Env = append(clientEnvironment(), env...)
	return cmd
}

func (s *BackupService) createPgDumpCmd(conn *connection.StoredConnection) *exec.Cmd {
	return postgresCmd("pg_dump", conn)
}

func (s *BackupService) createPsqlRestoreCmd(conn *connection.StoredConnection) *exec.Cmd {
	cmd := postgresCmd("psql", conn, "-X", "-f", "-", "-v", "ON_ERROR_STOP=1", "-v", "VERBOSITY=terse")
	if cmd != nil {
		cmd.Env = append(cmd.Env, "LC_ALL=C")
	}
	return cmd
}

func postgresCmd(tool string, conn *connection.StoredConnection, args ...string) *exec.Cmd {
	databaseName := conn.DatabaseName
	if databaseName == "" {
		databaseName = "postgres"
	}
	escaped := strings.NewReplacer("\\", "\\\\", "'", "\\'").Replace(databaseName)
	sslMode := "disable"
	if conn.SSL {
		sslMode = "require"
	}
	return clientCmd(tool, []string{"PGPASSWORD=" + conn.Password, "PGSSLMODE=" + sslMode}, append([]string{
		"-w", "-h", conn.Host, "-p", fmt.Sprintf("%d", conn.Port), "-U", conn.Username, "-d", "dbname='" + escaped + "'",
	}, args...)...)
}

func (s *BackupService) createMySQLDumpCmd(conn *connection.StoredConnection, outputPath string) *exec.Cmd {
	return mysqlCmd("mysqldump", conn, "-r", outputPath)
}

func (s *BackupService) createMySQLRestoreCmd(conn *connection.StoredConnection) *exec.Cmd {
	return mysqlCmd("mysql", conn)
}

func mysqlCmd(tool string, conn *connection.StoredConnection, args ...string) *exec.Cmd {
	tls := []string{"--skip-ssl"}
	if conn.SSL {
		tls = []string{"--ssl", "--ssl-verify-server-cert"}
	}
	base := append([]string{"--no-defaults", "--protocol=TCP", "-h", conn.Host, "-P", fmt.Sprintf("%d", conn.Port), "-u", conn.Username}, tls...)
	return clientCmd(tool, []string{"MYSQL_PWD=" + conn.Password}, append(append(base, args...), "--", conn.DatabaseName)...)
}

func (s *BackupService) createMongoDumpCmd(conn *connection.StoredConnection, outputPath string) (*exec.Cmd, func(), error) {
	return mongoCmd("mongodump", conn, "--db", conn.DatabaseName, "--archive="+outputPath)
}

func (s *BackupService) createMongoRestoreCmd(conn *connection.StoredConnection, backupPath string) (*exec.Cmd, func(), error) {
	return mongoCmd("mongorestore", conn, "--nsInclude", conn.DatabaseName+".*", "--archive="+backupPath)
}

// mongoCmd passes the password through a temporary config file, never argv.
func mongoCmd(tool string, conn *connection.StoredConnection, args ...string) (*exec.Cmd, func(), error) {
	args = append([]string{"--host=" + conn.Host, "--port", fmt.Sprintf("%d", conn.Port)}, args...)
	if conn.SSL {
		args = append(args, "--ssl")
	}
	if conn.Username != "" {
		args = append(args, "--username="+conn.Username)
	}
	if conn.MongoAuthSource != "" {
		args = append(args, "--authenticationDatabase="+conn.MongoAuthSource)
	}
	cmd := clientCmd(tool, nil, args...)
	if cmd == nil {
		return nil, nil, fmt.Errorf("%s not found; install MongoDB Database Tools", tool)
	}
	if conn.Password == "" {
		return cmd, func() {}, nil
	}
	file, err := os.CreateTemp("", "velld-mongo-*.yaml")
	if err != nil {
		return nil, nil, fmt.Errorf("create MongoDB credentials file: %w", err)
	}
	cleanup := func() { _ = os.Remove(file.Name()) }
	encoded, _ := json.Marshal(conn.Password)
	_, writeErr := fmt.Fprintf(file, "password: %s\n", encoded)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("write MongoDB credentials file: %w", err)
	}
	cmd.Args = append(cmd.Args, "--config", file.Name())
	return cmd, cleanup, nil
}
