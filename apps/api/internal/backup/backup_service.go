package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/dendianugerah/velld/internal/connection"
	"github.com/dendianugerah/velld/internal/settings"
	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
)

type BackupService struct {
	connStorage     *connection.ConnectionRepository
	backupDir       string
	backupRepo      *BackupRepository
	cronManager     *cron.Cron
	scheduleMu      sync.Mutex
	cronEntries     map[string]cron.EntryID
	scheduledRuns   map[string]bool
	settingsService *settings.SettingsService
	cryptoService   *common.EncryptionService
	restoreChecks   *restoreCheckRunner
	syncMu          sync.Mutex
	activeSyncs     map[uuid.UUID]chan struct{}
}

func NewBackupService(
	connStorage *connection.ConnectionRepository,
	backupDir string,
	backupRepo *BackupRepository,
	settingsService *settings.SettingsService,
	cryptoService *common.EncryptionService,
) *BackupService {
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		panic(err)
	}

	cronManager := cron.New(cron.WithSeconds())
	service := &BackupService{
		connStorage:     connStorage,
		backupDir:       backupDir,
		backupRepo:      backupRepo,
		settingsService: settingsService,
		cryptoService:   cryptoService,
		cronManager:     cronManager,
		cronEntries:     make(map[string]cron.EntryID),
		scheduledRuns:   make(map[string]bool),
		activeSyncs:     make(map[uuid.UUID]chan struct{}),
		restoreChecks:   newRestoreCheckRunner(),
	}

	// Recover existing schedules before starting the cron manager
	if err := service.recoverSchedules(); err != nil {
		fmt.Printf("Error recovering schedules: %v\n", err)
	}
	cronManager.Schedule(cron.Every(5*time.Minute), cron.SkipIfStillRunning(cron.DefaultLogger)(cron.FuncJob(service.retryBackupSync)))

	cronManager.Start()
	return service
}

func (s *BackupService) CreateBackup(connectionID string) (*Backup, error) {
	return s.createBackup(context.Background(), connectionID)
}

func (s *BackupService) createBackup(ctx context.Context, connectionID string) (*Backup, error) {
	backups, err := s.runBackup(ctx, connectionID, nil)
	if err != nil {
		if notifyErr := s.createFailureNotification(connectionID, err); notifyErr != nil {
			fmt.Printf("Error creating failure notification: %v\n", notifyErr)
		}
	}
	if len(backups) == 0 {
		return nil, err
	}
	return backups[0], err
}

func (s *BackupService) runBackup(ctx context.Context, connectionID string, scheduleID *string) ([]*Backup, error) {
	conn, err := s.connStorage.GetConnection(connectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	databases := []string{conn.DatabaseName}
	if conn.Type != "d1" && conn.Type != "sqlite" && len(conn.SelectedDatabases) > 0 {
		databases = conn.SelectedDatabases
	}
	return s.runBackupDatabases(ctx, conn, databases, scheduleID)
}

func (s *BackupService) runBackupDatabases(ctx context.Context, conn *connection.StoredConnection, databases []string, scheduleID *string) ([]*Backup, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()

	runID, start := uuid.NewString(), time.Now()
	if err := s.backupRepo.startBackupRun(runID, conn.ID, scheduleID, len(databases), start); err != nil {
		return nil, err
	}

	setupErr := s.verifyBackupTools(conn.Type)
	effective := *conn
	if setupErr == nil {
		tunnel, host, port, err := s.setupSSHTunnelIfNeeded(ctx, conn)
		setupErr = err
		if tunnel != nil {
			defer tunnel.Stop()
			effective.Host, effective.Port = host, port
		}
	}

	var completed []*Backup
	var runErr error
	for _, name := range databases {
		effective.DatabaseName = name
		backup, err := s.createBackupAttempt(ctx, &effective, runID, scheduleID, setupErr)
		if backup != nil && backup.Status == "completed" {
			completed = append(completed, backup)
		}
		if err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("database %q: %w", name, err))
		}
	}

	status := "completed"
	if runErr != nil {
		status = "partial"
		if len(completed) == 0 {
			status = "failed"
		}
	}
	finishErr := s.backupRepo.finishBackupRun(runID, status, len(completed), runErr)
	return completed, errors.Join(runErr, finishErr)
}

func (s *BackupService) createBackupAttempt(ctx context.Context, conn *connection.StoredConnection, runID string, scheduleID *string, setupErr error) (*Backup, error) {
	id, now := uuid.New(), time.Now()
	name := conn.DatabaseName
	backup := &Backup{
		ID: id, RunID: &runID, ConnectionID: conn.ID, DatabaseName: &name,
		ScheduleID: scheduleID, Path: filepath.Join(s.backupDir, backupFilename(conn.Type, id)),
		Status: "in_progress", StartedTime: now, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.backupRepo.CreateBackup(backup); err != nil {
		return nil, fmt.Errorf("record backup attempt: %w", err)
	}

	err := setupErr
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		var root string
		root, err = filepath.EvalSymlinks(s.backupDir)
		if err == nil {
			err = s.runDumpContext(ctx, conn, filepath.Join(root, filepath.Base(backup.Path)))
		}
	}
	if err == nil {
		var info os.FileInfo
		info, err = os.Stat(backup.Path)
		if err == nil {
			backup.Size = info.Size()
		}
	}
	backup.Status = "completed"
	if err != nil {
		backup.Status = "failed"
		message := err.Error()
		backup.ErrorMessage = &message
		_ = s.removeArtifact(backup.Path)
	} else {
		status := remotePending
		backup.RemoteStatus = &status
	}
	end := time.Now()
	backup.CompletedTime, backup.UpdatedAt = &end, end
	if saveErr := s.backupRepo.finishBackupAttempt(backup); saveErr != nil {
		return nil, errors.Join(err, fmt.Errorf("record backup outcome: %w", saveErr))
	}
	if err != nil {
		return backup, err
	}

	syncErr := s.syncBackup(ctx, backup, conn)
	s.queueRestoreCheck(backup)
	return backup, syncErr
}

func (s *BackupService) runDump(conn *connection.StoredConnection, path string) error {
	return s.runDumpContext(context.Background(), conn, path)
}

func (s *BackupService) runDumpContext(ctx context.Context, conn *connection.StoredConnection, path string) error {
	if conn.Type != "d1" && conn.Type != "sqlite" {
		if err := validateToolConnection(conn); err != nil {
			return err
		}
	}
	var cmd *exec.Cmd
	switch conn.Type {
	case "d1":
		return writeD1Backup(ctx, conn, path)
	case "sqlite":
		return writeSQLiteBackup(ctx, conn, path)
	case "postgresql":
		cmd = s.createPgDumpCmd(conn)
		if cmd != nil {
			if err := s.verifyPostgresVersion(ctx, conn, cmd); err != nil {
				return err
			}
			return writePostgresBackup(operationCommand(ctx, cmd), path)
		}
	case "mysql", "mariadb":
		cmd = s.createMySQLDumpCmd(conn, path)
	case "mongodb":
		var cleanup func()
		var err error
		cmd, cleanup, err = s.createMongoDumpCmd(conn, path)
		if err != nil {
			return err
		}
		defer cleanup()
	default:
		return fmt.Errorf("unsupported database type for backup: %s", conn.Type)
	}
	if cmd == nil {
		return fmt.Errorf("backup tool not found for %s; install %s", conn.Type, requiredTools[conn.Type])
	}
	output, err := boundedOutput(operationCommand(ctx, cmd), false)
	if err != nil && len(output) != 0 {
		return fmt.Errorf("%w: %s", err, output)
	}
	return err
}

func (s *BackupService) GetBackup(id string) (*Backup, error) {
	return s.backupRepo.GetBackup(id)
}

func (s *BackupService) checkConnectionOwner(id string, owner uuid.UUID) error {
	var found int
	return s.backupRepo.db.QueryRow("SELECT 1 FROM connections WHERE id = $1 AND user_id = $2", id, owner).Scan(&found)
}

func (s *BackupService) DeleteBackup(backupID string, userID uuid.UUID) error {
	return s.deleteBackup(context.Background(), backupID, userID)
}

func (s *BackupService) deleteBackup(ctx context.Context, backupID string, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	backup, err := s.backupRepo.getBackup(backupID, &userID)
	if err != nil {
		return err
	}
	release, err := s.lockBackupSync(ctx, backup.ID)
	if err != nil {
		return err
	}
	defer release()
	backup, err = s.backupRepo.getBackup(backupID, &userID)
	if err != nil {
		return err
	}
	if backup.Status == "in_progress" {
		return fmt.Errorf("cannot delete a backup in progress")
	}
	localShared, remoteShared, err := s.backupRepo.backupArtifactsAreShared(backup)
	if err != nil {
		return err
	}
	if !remoteShared && backup.S3ObjectKey != nil && *backup.S3ObjectKey != "" {
		userSettings, err := s.settingsService.GetUserSettingsInternal(userID)
		if err != nil {
			return err
		}
		if userSettings.S3Enabled {
			s3Storage, err := s.settingsService.OpenStorage(ctx, userSettings)
			if err != nil {
				return err
			}
			if err := s3Storage.DeleteFile(ctx, *backup.S3ObjectKey); err != nil {
				return err
			}
		}
	}

	// Delete local file if it exists
	if !localShared && backup.Path != "" {
		if err := s.removeArtifact(backup.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}

	return s.backupRepo.DeleteBackup(backupID)
}

func (s *BackupService) GetAllBackupsWithPagination(opts BackupListOptions) ([]*BackupList, int, error) {
	if opts.Limit <= 0 {
		opts.Limit = 10
	}
	if opts.Limit > 100 {
		opts.Limit = 100
	}
	if opts.Offset < 0 {
		opts.Offset = 0
	}

	return s.backupRepo.GetAllBackupsWithPagination(opts)
}

// ensureBackupFileAvailable checks if backup file exists locally, if not downloads from S3
// Returns the path to use and a boolean indicating if it's a temporary file that should be cleaned up
func (s *BackupService) ensureBackupFileAvailable(ctx context.Context, backup *Backup, userID uuid.UUID) (string, bool, error) {
	if backup.Status != "completed" {
		return "", false, fmt.Errorf("backup is not complete")
	}
	local, err := resolveArtifactPath(s.backupDir, backup.Path)
	if err == nil {
		return local, false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", false, err
	}

	// Local file doesn't exist, check if we have S3 object key
	if backup.S3ObjectKey == nil || *backup.S3ObjectKey == "" {
		return "", false, fmt.Errorf("backup file not found locally and no S3 object key available")
	}

	// Get user settings to configure S3 client
	userSettings, err := s.settingsService.GetUserSettingsInternal(userID)
	if err != nil {
		return "", false, fmt.Errorf("failed to get user settings: %w", err)
	}

	if !userSettings.S3Enabled {
		return "", false, fmt.Errorf("backup file not found locally and S3 is not enabled")
	}

	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	s3Storage, err := s.settingsService.OpenStorage(ctx, userSettings)
	if err != nil {
		return "", false, fmt.Errorf("failed to create S3 storage client: %w", err)
	}

	return downloadArtifact(ctx, s3Storage, *backup.S3ObjectKey, filepath.Base(backup.Path))
}

// CleanupS3BackupsForConnection deletes all S3 backups for a specific connection
func (s *BackupService) CleanupS3BackupsForConnection(connectionID string) error {
	// Get all backups for this connection
	backups, err := s.backupRepo.GetBackupsByConnectionID(connectionID)
	if err != nil {
		return fmt.Errorf("failed to get backups for connection %s: %w", connectionID, err)
	}

	if len(backups) == 0 {
		return nil
	}

	// Get connection to retrieve user settings
	conn, err := s.connStorage.GetConnection(connectionID)
	if err != nil {
		return fmt.Errorf("failed to get connection: %w", err)
	}

	// Get user settings for S3 configuration
	userSettings, err := s.settingsService.GetUserSettingsInternal(conn.UserID)
	if err != nil {
		return fmt.Errorf("failed to get user settings: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s3Storage, err := s.settingsService.OpenConfiguredStorage(ctx, userSettings)
	if err != nil {
		return fmt.Errorf("failed to create S3 storage client: %w", err)
	}
	if s3Storage == nil {
		return nil
	}

	// Delete S3 objects for all backups
	deletedCount := 0
	for _, backup := range backups {
		if backup.S3ObjectKey != nil && *backup.S3ObjectKey != "" {
			if err := s3Storage.DeleteFile(ctx, *backup.S3ObjectKey); err != nil {
				fmt.Printf("Warning: Failed to delete S3 object %s: %v\n", *backup.S3ObjectKey, err)
			} else {
				deletedCount++
				fmt.Printf("Deleted S3 object %s for backup %s (connection cleanup)\n",
					*backup.S3ObjectKey, backup.ID)
			}
		}
	}

	fmt.Printf("S3 cleanup completed for connection %s: deleted %d objects\n", connectionID, deletedCount)
	return nil
}

// RenameS3FolderForConnection renames the S3 folder when connection name changes
func (s *BackupService) RenameS3FolderForConnection(connectionID string, oldName string, newName string) error {
	// Get all backups for this connection
	backups, err := s.backupRepo.GetBackupsByConnectionID(connectionID)
	if err != nil {
		return fmt.Errorf("failed to get backups: %w", err)
	}

	if len(backups) == 0 {
		return nil // No backups to rename
	}

	// Get connection to retrieve user settings
	conn, err := s.connStorage.GetConnection(connectionID)
	if err != nil {
		return fmt.Errorf("failed to get connection: %w", err)
	}

	// Get user settings for S3 configuration
	userSettings, err := s.settingsService.GetUserSettingsInternal(conn.UserID)
	if err != nil {
		return fmt.Errorf("failed to get user settings: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s3Storage, err := s.settingsService.OpenConfiguredStorage(ctx, userSettings)
	if err != nil {
		return fmt.Errorf("failed to create S3 storage client: %w", err)
	}
	if s3Storage == nil {
		return nil
	}

	// Sanitize old and new folder names
	oldFolder := common.SanitizeConnectionName(oldName)
	newFolder := common.SanitizeConnectionName(newName)

	if oldFolder == newFolder {
		return nil // Names are the same after sanitization, no rename needed
	}

	// Rename S3 objects
	renamedCount := 0
	for _, backup := range backups {
		if backup.S3ObjectKey == nil || *backup.S3ObjectKey == "" {
			continue // No S3 object, skip
		}

		oldKey := *backup.S3ObjectKey

		// Replace old folder with new folder in the object key
		newKey := strings.Replace(oldKey, oldFolder, newFolder, 1)

		if oldKey == newKey {
			continue // No change needed
		}

		// Move object in S3
		if err := s3Storage.MoveFile(ctx, oldKey, newKey); err != nil {
			fmt.Printf("Warning: Failed to rename S3 object %s to %s: %v\n", oldKey, newKey, err)
			continue
		}

		// Update database record with new S3 object key
		backup.S3ObjectKey = &newKey
		if err := s.backupRepo.UpdateBackupS3ObjectKey(backup.ID.String(), newKey); err != nil {
			fmt.Printf("Warning: Failed to update S3 object key in database for backup %s: %v\n", backup.ID, err)
			continue
		}

		renamedCount++
		fmt.Printf("Renamed S3 object from %s to %s\n", oldKey, newKey)
	}

	fmt.Printf("S3 folder rename completed for connection %s: renamed %d objects from %s to %s\n",
		connectionID, renamedCount, oldFolder, newFolder)
	return nil
}
