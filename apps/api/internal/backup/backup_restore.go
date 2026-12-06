package backup

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/dendianugerah/velld/internal/connection"
	"github.com/dendianugerah/velld/internal/sqlite"
	"github.com/google/uuid"
)

type RestoreRequest struct {
	BackupID     string `json:"backup_id"`
	ConnectionID string `json:"connection_id"`
}

var restoreTools = map[string]string{
	"postgresql": "psql",
	"mysql":      "mysql",
	"mariadb":    "mysql",
	"mongodb":    "mongorestore",
}

// RestoreBackup restores a backup to a target database connection
func (s *BackupService) RestoreBackup(backupID string, connectionID string) error {
	conn, err := s.connStorage.GetConnection(connectionID)
	if err != nil {
		return err
	}
	return s.restoreOwnedBackup(context.Background(), backupID, connectionID, conn.UserID)
}

func (s *BackupService) restoreOwnedBackup(ctx context.Context, backupID, connectionID string, owner uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	backup, err := s.backupRepo.getBackup(backupID, &owner)
	if err != nil {
		return err
	}
	if err := s.checkConnectionOwner(connectionID, owner); err != nil {
		return err
	}
	conn, err := s.connStorage.GetConnection(connectionID)
	if err != nil {
		return fmt.Errorf("failed to get connection: %v", err)
	}

	// Ensure backup file is available (local or download from S3)
	filePath, isTemp, err := s.ensureBackupFileAvailable(ctx, backup, owner)
	if err != nil {
		return err
	}

	// Clean up temp file after restore if needed
	if isTemp {
		defer removeTemporaryArtifact(filePath)
	}

	_, err = s.restoreFile(ctx, conn, filePath)
	return err
}

func (s *BackupService) restoreFile(ctx context.Context, conn *connection.StoredConnection, filePath string) ([]byte, error) {
	return s.executeRestore(ctx, conn, filePath, false)
}

func (s *BackupService) executeRestore(ctx context.Context, conn *connection.StoredConnection, filePath string, collectPostgresDiagnostics bool) ([]byte, error) {
	if conn.Type == "sqlite" {
		return nil, sqlite.Restore(ctx, filePath, conn.DatabaseName)
	}
	if err := validateToolConnection(conn); err != nil {
		return nil, err
	}
	if _, ok := restoreTools[conn.Type]; !ok {
		return nil, fmt.Errorf("unsupported database type: %s", conn.Type)
	}

	tunnel, effectiveHost, effectivePort, err := s.setupSSHTunnelIfNeeded(ctx, conn)
	if err != nil {
		return nil, fmt.Errorf("failed to setup SSH tunnel: %w", err)
	}
	if tunnel != nil {
		defer tunnel.Stop()
		conn.Host = effectiveHost
		conn.Port = effectivePort
	}

	var cmd *exec.Cmd
	switch conn.Type {
	case "postgresql":
		if cmd = s.createPsqlRestoreCmd(conn); cmd == nil {
			break
		}
		if collectPostgresDiagnostics {
			cmd.Args = append(cmd.Args, "-q", "-v", "ON_ERROR_STOP=0")
			cmd.Env = append(cmd.Env, "PGOPTIONS=-c lc_messages=C")
		}
		input, closeInput, err := openPostgresBackup(filePath)
		if err != nil {
			return nil, fmt.Errorf("open PostgreSQL backup: %w", err)
		}
		defer closeInput()
		if cmd.Stdin, err = postgresRestoreInput(input); err != nil {
			return nil, fmt.Errorf("read PostgreSQL backup header: %w", err)
		}
	case "mysql", "mariadb":
		if cmd = s.createMySQLRestoreCmd(conn); cmd == nil {
			break
		}
		file, err := os.Open(filePath)
		if err != nil {
			return nil, fmt.Errorf("open MySQL backup: %w", err)
		}
		defer file.Close()
		cmd.Stdin = file
	case "mongodb":
		var cleanup func()
		if cmd, cleanup, err = s.createMongoRestoreCmd(conn, filePath); err != nil {
			return nil, err
		}
		defer cleanup()
	}
	if cmd == nil {
		return nil, fmt.Errorf("restore tool not found for %s. Please ensure %s is installed", conn.Type, restoreTools[conn.Type])
	}

	restore := operationCommand(ctx, cmd)
	if collectPostgresDiagnostics {
		return boundedOutput(restore, true)
	}
	output, err := boundedOutput(restore, false)
	return output, validateRestoreOutput(conn.Type, conn.DatabaseName, output, err)
}

func validateRestoreOutput(dbType, dbName string, output []byte, cmdErr error) error {
	if dbType == "postgresql" {
		return validatePostgreSQLRestore(output, cmdErr)
	}
	if cmdErr == nil {
		return nil
	}
	details := string(output)
	if details == "" {
		details = cmdErr.Error()
	}
	return fmt.Errorf("restore failed for database '%s': %s", dbName, details)
}

var nonCriticalPostgreSQLErrors = []string{"WARNING:", "must be member of role", "no privileges", "NOTICE:"}

func validatePostgreSQLRestore(output []byte, cmdErr error) error {
	lines := strings.Split(string(output), "\n")
	var criticalErrors []string
	for _, line := range lines {
		if strings.Contains(line, "ERROR:") && !slices.ContainsFunc(nonCriticalPostgreSQLErrors, func(pattern string) bool {
			return strings.Contains(line, pattern)
		}) {
			if strings.Contains(line, "already exists") {
				return fmt.Errorf("restore failed: target database must be empty. See documentation for restore best practices.\n\nError details:\n%s", line)
			}
			criticalErrors = append(criticalErrors, line)
		}
	}
	if len(criticalErrors) > 0 {
		return fmt.Errorf("restore failed with %d error(s):\n%s", len(criticalErrors), strings.Join(criticalErrors, "\n"))
	}
	if cmdErr == nil {
		return nil
	}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "psql:") || strings.HasPrefix(line, "FATAL:") || strings.HasPrefix(line, "PANIC:") {
			return fmt.Errorf("restore failed: %s: %w", line, cmdErr)
		}
	}
	return fmt.Errorf("restore failed: %w", cmdErr)
}
