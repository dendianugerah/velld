package backup

import (
	"bytes"
	"context"
	"encoding/json"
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
	if dbType == "d1" || dbType == "sqlite" {
		return nil
	}
	if _, exists := requiredTools[dbType]; !exists {
		return fmt.Errorf("unsupported database type: %s", dbType)
	}
	return nil
}

func (s *BackupService) findDatabaseBinaryPath(dbType string) string {
	if path := common.FindBinaryPath(dbType, requiredTools[dbType]); path != "" {
		return path
	}

	return ""
}

func (s *BackupService) setupSSHTunnelIfNeeded(ctx context.Context, conn *connection.StoredConnection) (*connection.SSHTunnel, string, int, error) {
	if !conn.SSHEnabled {
		return nil, conn.Host, conn.Port, nil
	}

	tunnel, err := connection.NewSSHTunnel(
		conn.SSHHost,
		conn.SSHPort,
		conn.SSHUsername,
		conn.SSHPassword,
		conn.SSHPrivateKey,
		conn.Host,
		conn.Port,
	)
	if err != nil {
		return nil, "", 0, fmt.Errorf("failed to create SSH tunnel: %w", err)
	}

	if err := tunnel.StartContext(ctx); err != nil {
		return nil, "", 0, fmt.Errorf("failed to start SSH tunnel: %w", err)
	}

	return tunnel, "127.0.0.1", tunnel.GetLocalPort(), nil
}

func (s *BackupService) createPgDumpCmd(conn *connection.StoredConnection) *exec.Cmd {
	binaryPath := s.findDatabaseBinaryPath("postgresql")
	if binaryPath == "" {
		fmt.Printf("ERROR: pg_dump binary not found. Please install PostgreSQL client tools.\n")
		return nil
	}

	binPath := filepath.Join(binaryPath, common.GetPlatformExecutableName(requiredTools["postgresql"]))

	return postgresCmd(binPath, conn)
}

func postgresCmd(binPath string, conn *connection.StoredConnection, args ...string) *exec.Cmd {
	databaseName := conn.DatabaseName
	if databaseName == "" {
		databaseName = "postgres"
	}
	escaped := strings.NewReplacer("\\", "\\\\", "'", "\\'").Replace(databaseName)
	cmd := exec.Command(binPath, append([]string{
		"-w",
		"-h", conn.Host,
		"-p", fmt.Sprintf("%d", conn.Port),
		"-U", conn.Username,
		"-d", "dbname='" + escaped + "'",
	}, args...)...)

	sslMode := "disable"
	if conn.SSL {
		sslMode = "require"
	}
	cmd.Env = append(clientEnvironment(), "PGPASSWORD="+conn.Password, "PGSSLMODE="+sslMode)
	return cmd
}

func (s *BackupService) createMySQLDumpCmd(conn *connection.StoredConnection, outputPath string) *exec.Cmd {
	binaryPath := s.findDatabaseBinaryPath(conn.Type)
	if binaryPath == "" {
		fmt.Printf("ERROR: mysqldump binary not found. Please install MySQL/MariaDB client tools.\n")
		return nil
	}

	binPath := filepath.Join(binaryPath, common.GetPlatformExecutableName(requiredTools[conn.Type]))

	args := []string{
		"--no-defaults", "--protocol=TCP",
		"-h", conn.Host,
		"-P", fmt.Sprintf("%d", conn.Port),
		"-u", conn.Username,
	}

	args = append(args, mariaDBTLSArgs(conn.SSL)...)

	args = append(args, "-r", outputPath, "--", conn.DatabaseName)

	cmd := exec.Command(binPath, args...)
	cmd.Env = append(clientEnvironment(), "MYSQL_PWD="+conn.Password)
	return cmd
}

func mariaDBTLSArgs(useTLS bool) []string {
	if useTLS {
		return []string{"--ssl", "--ssl-verify-server-cert"}
	}
	return []string{"--skip-ssl"}
}

func (s *BackupService) createMongoDumpCmd(conn *connection.StoredConnection, outputPath string) (*exec.Cmd, func(), error) {
	binaryPath := s.findDatabaseBinaryPath("mongodb")
	if binaryPath == "" {
		return nil, nil, fmt.Errorf("mongodump not found; install MongoDB Database Tools")
	}

	binPath := filepath.Join(binaryPath, common.GetPlatformExecutableName(requiredTools["mongodb"]))
	args := []string{
		"--host=" + conn.Host,
		"--port", fmt.Sprintf("%d", conn.Port),
		"--db", conn.DatabaseName,
		"--archive=" + outputPath,
	}
	if conn.SSL {
		args = append(args, "--ssl")
	}

	if conn.Username != "" {
		args = append(args, "--username="+conn.Username)
	}

	if conn.MongoAuthSource != "" {
		args = append(args, "--authenticationDatabase="+conn.MongoAuthSource)
	}

	return mongoToolCmd(binPath, conn.Password, args)
}

func mongoToolCmd(binPath, password string, args []string) (*exec.Cmd, func(), error) {
	if password == "" {
		cmd := exec.Command(binPath, args...)
		cmd.Env = clientEnvironment()
		return cmd, func() {}, nil
	}

	file, err := os.CreateTemp("", "velld-mongo-*.yaml")
	if err != nil {
		return nil, nil, fmt.Errorf("create MongoDB credentials file: %w", err)
	}
	cleanup := func() { _ = os.Remove(file.Name()) }
	encoded, _ := json.Marshal(password)
	_, writeErr := fmt.Fprintf(file, "password: %s\n", encoded)
	closeErr := file.Close()
	if writeErr != nil {
		cleanup()
		return nil, nil, fmt.Errorf("write MongoDB credentials file: %w", writeErr)
	}
	if closeErr != nil {
		cleanup()
		return nil, nil, fmt.Errorf("close MongoDB credentials file: %w", closeErr)
	}
	cmd := exec.Command(binPath, append(args, "--config", file.Name())...)
	cmd.Env = clientEnvironment()
	return cmd, cleanup, nil
}
