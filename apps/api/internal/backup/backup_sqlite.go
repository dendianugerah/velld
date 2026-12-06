package backup

import (
	"context"
	"fmt"

	"github.com/dendianugerah/velld/internal/connection"
	"github.com/dendianugerah/velld/internal/sqlite"
)

func (s *BackupService) runSQLiteRestoreCheck(ctx context.Context, backup *Backup, conn *connection.StoredConnection) (string, string) {
	path, temporary, err := s.ensureBackupFileAvailable(ctx, backup, conn.UserID)
	if err != nil {
		return VerificationFailed, fmt.Sprintf("Backup file is unavailable: %v", err)
	}
	if temporary {
		defer removeTemporaryArtifact(path)
	}
	summary, err := sqlite.CheckRestore(ctx, path)
	if err != nil {
		return VerificationFailed, err.Error()
	}
	return VerificationPassed, fmt.Sprintf("SQLite integrity check passed: %d tables, %d rows restored", summary.Tables, summary.Rows)
}

func writeSQLiteBackup(ctx context.Context, conn *connection.StoredConnection, path string) error {
	return sqlite.Backup(ctx, conn.DatabaseName, path)
}
