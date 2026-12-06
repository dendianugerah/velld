package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/dendianugerah/velld/internal/connection"
	"github.com/google/uuid"
)

const (
	remotePending      = "pending"
	remotePurgePending = "purge_pending"
	remoteSynced       = "synced"
	remoteDisabled     = "disabled"
)

func (r *BackupRepository) startBackupRun(id, connectionID string, scheduleID *string, expected int, started time.Time) error {
	_, err := r.db.Exec(`INSERT INTO backup_runs (id, connection_id, schedule_id, status, expected_count, started_at)
		VALUES (?, ?, ?, 'in_progress', ?, ?)`, id, connectionID, scheduleID, expected, started)
	return err
}

func (r *BackupRepository) finishBackupRun(id, status string, completed int, runErr error) error {
	var message *string
	if runErr != nil {
		value := runErr.Error()
		message = &value
	}
	_, err := r.db.Exec(`UPDATE backup_runs SET status = ?, completed_count = ?, error_message = ?, completed_at = ? WHERE id = ?`,
		status, completed, message, time.Now(), id)
	return err
}

func (r *BackupRepository) finishBackupAttempt(backup *Backup) error {
	_, err := r.db.Exec(`UPDATE backups SET status = ?, size = ?, completed_time = ?, updated_at = ?,
		error_message = ?, remote_status = ? WHERE id = ?`,
		backup.Status, backup.Size, backup.CompletedTime, backup.UpdatedAt, backup.ErrorMessage, backup.RemoteStatus, backup.ID)
	return err
}

func (r *BackupRepository) saveBackupSync(backup *Backup, key *string, status string, syncErr error) error {
	var message *string
	if syncErr != nil {
		value := syncErr.Error()
		message = &value
	}
	result, err := r.db.Exec(`UPDATE backups SET s3_object_key = ?, remote_status = ?, error_message = ?, updated_at = ? WHERE id = ?`,
		key, status, message, time.Now(), backup.ID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("backup metadata no longer exists")
	}
	backup.S3ObjectKey, backup.RemoteStatus, backup.ErrorMessage = key, &status, message
	return nil
}

type artifactUploader interface {
	UploadFileWithPath(context.Context, string, string) (string, error)
}

func (s *BackupService) uploadBackup(ctx context.Context, storage artifactUploader, backup *Backup, subfolder string, purge bool) error {
	path, err := resolveArtifactPath(s.backupDir, backup.Path)
	if err != nil {
		return err
	}
	key, err := storage.UploadFileWithPath(ctx, path, subfolder)
	if err != nil {
		return fmt.Errorf("upload backup: %w", err)
	}
	status := remoteSynced
	if purge {
		status = remotePurgePending
	}
	if err := s.backupRepo.saveBackupSync(backup, &key, status, nil); err != nil {
		return fmt.Errorf("record uploaded object before purging: %w", err)
	}
	if purge {
		return s.purgeSyncedBackup(backup)
	}
	return nil
}

func (s *BackupService) purgeSyncedBackup(backup *Backup) error {
	if err := s.removeArtifact(backup.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("purge synchronized backup: %w", err)
	}
	return s.backupRepo.saveBackupSync(backup, backup.S3ObjectKey, remoteSynced, nil)
}

func (s *BackupService) lockBackupSync(ctx context.Context, id uuid.UUID) (func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.syncMu.Lock()
		wait, busy := s.activeSyncs[id]
		if !busy {
			wait = make(chan struct{})
			s.activeSyncs[id] = wait
			s.syncMu.Unlock()
			return func() {
				s.syncMu.Lock()
				delete(s.activeSyncs, id)
				close(wait)
				s.syncMu.Unlock()
			}, nil
		}
		s.syncMu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (s *BackupService) syncBackup(ctx context.Context, backup *Backup, conn *connection.StoredConnection) error {
	release, err := s.lockBackupSync(ctx, backup.ID)
	if err != nil {
		return err
	}
	defer release()

	current, err := s.backupRepo.GetBackup(backup.ID.String())
	if err != nil {
		return err
	}
	backup.S3ObjectKey, backup.RemoteStatus, backup.ErrorMessage = current.S3ObjectKey, current.RemoteStatus, current.ErrorMessage
	if current.RemoteStatus == nil {
		return nil
	}
	switch *current.RemoteStatus {
	case remotePurgePending:
		err = s.purgeSyncedBackup(backup)
	case remotePending:
		err = s.syncPendingBackup(ctx, backup, conn)
	}
	if err != nil {
		saveErr := s.backupRepo.saveBackupSync(backup, backup.S3ObjectKey, *backup.RemoteStatus, err)
		return errors.Join(err, saveErr)
	}
	return nil
}

func (s *BackupService) syncPendingBackup(ctx context.Context, backup *Backup, conn *connection.StoredConnection) error {
	userSettings, err := s.settingsService.GetUserSettingsInternal(conn.UserID)
	if err != nil {
		return err
	}
	if !userSettings.S3Enabled {
		if backup.ErrorMessage != nil {
			return errors.New("remote sync remains pending while storage is disabled")
		}
		return s.backupRepo.saveBackupSync(backup, nil, remoteDisabled, nil)
	}
	storage, err := s.settingsService.OpenStorage(ctx, userSettings)
	if err != nil {
		return err
	}
	return s.uploadBackup(ctx, storage, backup, common.SanitizeConnectionName(conn.Name), userSettings.S3PurgeLocal)
}

func (s *BackupService) retryBackupSync() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	rows, err := s.backupRepo.db.QueryContext(ctx, `SELECT id FROM backups
		WHERE status = 'completed' AND remote_status IN ('pending', 'purge_pending') ORDER BY updated_at LIMIT 20`)
	if err != nil {
		fmt.Printf("Error finding unfinished backup syncs: %v\n", err)
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			break
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		backup, err := s.backupRepo.GetBackup(id)
		if err == nil {
			var conn *connection.StoredConnection
			conn, err = s.connStorage.GetConnection(backup.ConnectionID)
			if err == nil {
				err = s.syncBackup(ctx, backup, conn)
			}
		}
		if err != nil {
			fmt.Printf("Error retrying sync for backup %s: %v\n", id, err)
		}
	}
}
