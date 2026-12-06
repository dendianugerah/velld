package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/dendianugerah/velld/internal/objectstorage"
	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
)

var errInvalidRetention = errors.New("retention_days and retention_count must be nonnegative, and at least one must be greater than 0")

func resolveRetentionCount(days int, requested *int, current int) (int, error) {
	if requested != nil {
		current = *requested
	}
	if days < 0 || current < 0 || (days == 0 && current == 0) {
		return 0, errInvalidRetention
	}
	return current, nil
}

var scheduleParser = cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

func (s *BackupService) ScheduleBackup(req *ScheduleBackupRequest) error {
	s.scheduleMu.Lock()
	defer s.scheduleMu.Unlock()
	return s.saveSchedule(req.ConnectionID, req.CronSchedule, req.RetentionDays, req.RetentionCount, true)
}

func (s *BackupService) saveSchedule(connectionID, expression string, days int, requested *int, enable bool) error {
	schedule, err := s.backupRepo.GetBackupSchedule(connectionID)
	create := enable && errors.Is(err, sql.ErrNoRows)
	if err != nil && !create {
		return err
	}
	now := time.Now()
	if create {
		schedule = &BackupSchedule{ID: uuid.New(), ConnectionID: connectionID, CreatedAt: now}
	}
	count, err := resolveRetentionCount(days, requested, schedule.RetentionCount)
	if err != nil {
		return err
	}
	parsed, err := scheduleParser.Parse(expression)
	if err != nil {
		return fmt.Errorf("invalid cron schedule: %w", err)
	}
	schedule.Enabled = schedule.Enabled || enable
	schedule.CronSchedule, schedule.RetentionDays, schedule.RetentionCount = expression, days, count
	schedule.NextRunTime = nil
	if schedule.Enabled {
		next := parsed.Next(now)
		schedule.NextRunTime = &next
	}
	schedule.UpdatedAt = now
	if create {
		err = s.backupRepo.CreateBackupSchedule(schedule)
	} else {
		err = s.backupRepo.UpdateBackupSchedule(schedule)
	}
	if err != nil {
		return err
	}
	s.registerSchedule(schedule, parsed)
	return nil
}

func (s *BackupService) registerSchedule(schedule *BackupSchedule, parsed cron.Schedule) cron.EntryID {
	if old, ok := s.cronEntries[schedule.ConnectionID]; ok {
		s.cronManager.Remove(old)
		delete(s.cronEntries, schedule.ConnectionID)
	}
	if !schedule.Enabled {
		return 0
	}
	var entry cron.EntryID
	entry = s.cronManager.Schedule(parsed, cron.FuncJob(func() {
		s.executeCronBackup(schedule, &entry)
	}))
	s.cronEntries[schedule.ConnectionID] = entry
	return entry
}

func (s *BackupService) recoverSchedules() error {
	s.scheduleMu.Lock()
	defer s.scheduleMu.Unlock()
	schedules, err := s.backupRepo.GetAllActiveSchedules()
	if err != nil {
		return err
	}
	now := time.Now()
	for _, schedule := range schedules {
		parsed, err := scheduleParser.Parse(schedule.CronSchedule)
		if err != nil {
			fmt.Printf("Error recovering schedule %s: %v\n", schedule.ID, err)
			continue
		}
		entry := s.registerSchedule(schedule, parsed)
		if schedule.NextRunTime != nil && schedule.NextRunTime.Before(now) {
			go s.executeCronBackup(schedule, &entry)
		}
	}
	return nil
}

func (s *BackupService) executeCronBackup(schedule *BackupSchedule, entry *cron.EntryID) {
	s.scheduleMu.Lock()
	if s.cronEntries[schedule.ConnectionID] != *entry || s.scheduledRuns[schedule.ConnectionID] {
		s.scheduleMu.Unlock()
		return // Skip a tick when its source is already running, including restart catch-up.
	}
	s.scheduledRuns[schedule.ConnectionID] = true
	s.scheduleMu.Unlock()
	defer func() {
		s.scheduleMu.Lock()
		delete(s.scheduledRuns, schedule.ConnectionID)
		s.scheduleMu.Unlock()
	}()

	scheduleID := schedule.ID.String()
	backups, err := s.runBackup(context.Background(), schedule.ConnectionID, &scheduleID)
	if err != nil {
		if notifyErr := s.createFailureNotification(schedule.ConnectionID, err); notifyErr != nil {
			fmt.Printf("Error creating failure notification: %v\n", notifyErr)
		}
	}

	current := s.recordCompletedSchedule(schedule)
	if current == nil {
		return
	}
	if current.RetentionDays > 0 || current.RetentionCount > 0 {
		conn, err := s.connStorage.GetConnection(current.ConnectionID)
		if err != nil {
			return
		}
		for _, backup := range backups {
			if backup.RemoteStatus == nil || (*backup.RemoteStatus != remoteSynced && *backup.RemoteStatus != remoteDisabled) {
				continue
			}
			legacy := len(conn.SelectedDatabases) == 0 || conn.Type == "d1" || conn.Type == "sqlite"
			s.cleanupSourceBackups(current.ConnectionID, current.RetentionDays, current.RetentionCount, backup.DatabaseName, legacy)
		}
	}
}

func (s *BackupService) recordCompletedSchedule(schedule *BackupSchedule) *BackupSchedule {
	s.scheduleMu.Lock()
	defer s.scheduleMu.Unlock()
	current, err := s.backupRepo.GetBackupSchedule(schedule.ConnectionID)
	if err != nil {
		fmt.Printf("Error reading backup schedule after run: %v\n", err)
		return nil
	}
	if !current.Enabled || current.ID != schedule.ID {
		return nil
	}
	cronSchedule, err := scheduleParser.Parse(current.CronSchedule)
	if err != nil {
		fmt.Printf("Error parsing backup schedule after run: %v\n", err)
		return nil
	}
	now := time.Now()
	if err := s.backupRepo.recordScheduleRun(current.ID.String(), cronSchedule.Next(now), now); err != nil {
		fmt.Printf("Error updating backup schedule: %v\n", err)
	}

	return current
}

func (s *BackupService) cleanupOldBackups(connectionID string, retentionDays, retentionCount int) {
	s.cleanupSourceBackups(connectionID, retentionDays, retentionCount, nil, false)
}

func (s *BackupService) cleanupSourceBackups(connectionID string, retentionDays, retentionCount int, source *string, legacy bool) {
	var cutoffTime *time.Time
	if retentionDays > 0 {
		cutoff := time.Now().AddDate(0, 0, -retentionDays)
		cutoffTime = &cutoff
	}
	oldBackups, err := s.backupRepo.getBackupsOutsideRetention(connectionID, cutoffTime, retentionCount, source, legacy)
	if err != nil {
		fmt.Printf("Error fetching old backups for cleanup: %v\n", err)
		return
	}

	if len(oldBackups) == 0 {
		return
	}

	// Get connection to retrieve user settings for S3
	conn, err := s.connStorage.GetConnection(connectionID)
	if err != nil {
		fmt.Printf("Error getting connection for cleanup: %v\n", err)
		return
	}

	// Get user settings to check if S3 is enabled
	userSettings, err := s.settingsService.GetUserSettingsInternal(conn.UserID)
	if err != nil {
		fmt.Printf("Warning: Failed to get user settings for cleanup: %v\n", err)
		// Continue with local cleanup even if we can't get S3 settings
	}

	// Initialize S3 client if S3 is enabled and configured
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var s3Storage *objectstorage.S3Storage
	if userSettings != nil && conn.S3CleanupOnRetention {
		s3Storage, err = s.settingsService.OpenConfiguredStorage(ctx, userSettings)
		if err != nil {
			fmt.Printf("Warning: Failed to create S3 storage client for cleanup: %v\n", err)
		}
	}

	// Clean up old backups
	for _, backup := range oldBackups {
		backupID := backup.ID.String()
		localShared, remoteShared, err := s.backupRepo.backupArtifactsAreShared(backup)
		if err != nil {
			fmt.Printf("Error checking for shared files for backup %s: %v\n", backupID, err)
			continue
		}

		// Delete from S3 if object key exists, S3 is configured, and connection has S3 cleanup enabled
		if !remoteShared && backup.S3ObjectKey != nil && *backup.S3ObjectKey != "" && conn.S3CleanupOnRetention {
			if s3Storage == nil {
				fmt.Printf("Retaining backup %s metadata: object storage is unavailable\n", backupID)
				continue
			}
			if err := s3Storage.DeleteFile(ctx, *backup.S3ObjectKey); err != nil {
				fmt.Printf("Warning: Failed to delete S3 object %s for backup %s: %v\n",
					*backup.S3ObjectKey, backupID, err)
				continue
			} else {
				fmt.Printf("Deleted S3 object %s for backup %s (retention cleanup)\n",
					*backup.S3ObjectKey, backupID)
			}
		}

		// Delete local file if it exists
		if !localShared && backup.Path != "" {
			if err := s.removeArtifact(backup.Path); err != nil {
				if !os.IsNotExist(err) {
					fmt.Printf("Warning: Failed to delete local file %s for backup %s: %v\n",
						backup.Path, backupID, err)
					continue
				}
			} else {
				fmt.Printf("Deleted local file %s for backup %s (retention cleanup)\n",
					backup.Path, backupID)
			}
		}

		// Delete backup record from database
		if err := s.backupRepo.DeleteBackup(backupID); err != nil {
			fmt.Printf("Error deleting backup record %s: %v\n", backupID, err)
		} else {
			fmt.Printf("Deleted backup record %s (retention cleanup)\n", backupID)
		}
	}

	fmt.Printf("Retention cleanup completed: processed %d old backups for connection %s\n",
		len(oldBackups), connectionID)
}

func (s *BackupService) DisableBackupSchedule(connectionID string) error {
	s.scheduleMu.Lock()
	defer s.scheduleMu.Unlock()
	schedule, err := s.backupRepo.GetBackupSchedule(connectionID)
	if err != nil {
		return err
	}
	schedule.Enabled, schedule.NextRunTime = false, nil
	if err := s.backupRepo.UpdateBackupSchedule(schedule); err != nil {
		return err
	}
	s.registerSchedule(schedule, nil)
	return nil
}

func (s *BackupService) UpdateBackupSchedule(connectionID string, req *UpdateScheduleRequest) error {
	s.scheduleMu.Lock()
	defer s.scheduleMu.Unlock()
	return s.saveSchedule(connectionID, req.CronSchedule, req.RetentionDays, req.RetentionCount, false)
}
