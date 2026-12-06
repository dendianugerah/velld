package backup

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/google/uuid"
)

type BackupRepository struct {
	db *sql.DB
}

func NewBackupRepository(db *sql.DB) *BackupRepository {
	return &BackupRepository{db: db}
}

func nullableRFC3339(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format(time.RFC3339)
}

func (r *BackupRepository) CreateBackupSchedule(schedule *BackupSchedule) error {
	now := time.Now().Format(time.RFC3339)
	_, err := r.db.Exec(`
		INSERT INTO backup_schedules (
			id, connection_id, enabled, cron_schedule, retention_days, retention_count,
			next_run_time, last_backup_time, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		schedule.ID, schedule.ConnectionID, schedule.Enabled,
		schedule.CronSchedule, schedule.RetentionDays, schedule.RetentionCount,
		nullableRFC3339(schedule.NextRunTime), nullableRFC3339(schedule.LastBackupTime), now, now)
	return err
}

func (r *BackupRepository) UpdateBackupSchedule(schedule *BackupSchedule) error {
	_, err := r.db.Exec(`
		UPDATE backup_schedules SET enabled = $1, cron_schedule = $2, retention_days = $3,
			retention_count = $4, next_run_time = $5, last_backup_time = $6, updated_at = $7
		WHERE id = $8`,
		schedule.Enabled, schedule.CronSchedule, schedule.RetentionDays, schedule.RetentionCount,
		nullableRFC3339(schedule.NextRunTime), nullableRFC3339(schedule.LastBackupTime), time.Now(), schedule.ID)
	if err != nil {
		return fmt.Errorf("failed to update backup schedule: %v", err)
	}

	return nil
}

func (r *BackupRepository) recordScheduleRun(id string, nextRun, lastRun time.Time) error {
	_, err := r.db.Exec(`
		UPDATE backup_schedules SET next_run_time = $1, last_backup_time = $2, updated_at = $2
		WHERE id = $3`, nextRun.Format(time.RFC3339), lastRun.Format(time.RFC3339), id)
	return err
}

type rowScanner interface{ Scan(...any) error }

const scheduleSelect = `
	SELECT id, connection_id, enabled, cron_schedule, COALESCE(retention_days, 0), retention_count,
	       next_run_time, last_backup_time, created_at, updated_at
	FROM backup_schedules`

func (r *BackupRepository) GetBackupSchedule(connectionID string) (*BackupSchedule, error) {
	return scanSchedule(r.db.QueryRow(scheduleSelect+`
		WHERE connection_id = $1 ORDER BY created_at DESC LIMIT 1`, connectionID))
}

func (r *BackupRepository) GetAllActiveSchedules() ([]*BackupSchedule, error) {
	rows, err := r.db.Query(scheduleSelect + ` WHERE enabled = true ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, scanSchedule)
}

func collectRows[T any](rows *sql.Rows, scan func(rowScanner) (T, error)) ([]T, error) {
	defer rows.Close()
	var items []T
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanSchedule(row rowScanner) (*BackupSchedule, error) {
	schedule := &BackupSchedule{}
	var next, last sql.NullString
	var created, updated string
	if err := row.Scan(&schedule.ID, &schedule.ConnectionID, &schedule.Enabled,
		&schedule.CronSchedule, &schedule.RetentionDays, &schedule.RetentionCount,
		&next, &last, &created, &updated); err != nil {
		return nil, err
	}
	if err := parseTimestamps(true,
		nullableTimestamp("next_run_time", next, &schedule.NextRunTime),
		nullableTimestamp("last_backup_time", last, &schedule.LastBackupTime),
		timestampField{"created_at", created, &schedule.CreatedAt},
		timestampField{"updated_at", updated, &schedule.UpdatedAt},
	); err != nil {
		return nil, err
	}
	return schedule, nil
}

type timestampField struct {
	column, value string
	dest          *time.Time
}

func nullableTimestamp(column string, value sql.NullString, dest **time.Time) timestampField {
	if value.Valid {
		*dest = new(time.Time)
	}
	return timestampField{column, value.String, *dest}
}

func parseTimestamps(annotate bool, fields ...timestampField) error {
	for _, field := range fields {
		if field.dest == nil {
			continue
		}
		value, err := common.ParseTime(field.value)
		if err != nil {
			if annotate {
				return fmt.Errorf("error parsing %s: %v", field.column, err)
			}
			return err
		}
		*field.dest = value
	}
	return nil
}

func (r *BackupRepository) CreateBackup(backup *Backup) error {
	_, err := r.db.Exec(`
		INSERT INTO backups (
			id, connection_id, schedule_id, status, path, s3_object_key, size,
			started_time, completed_time, created_at, updated_at, run_id, database_name, error_message, remote_status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		backup.ID, backup.ConnectionID, backup.ScheduleID,
		backup.Status, backup.Path, backup.S3ObjectKey, backup.Size,
		backup.StartedTime, backup.CompletedTime,
		backup.CreatedAt, backup.UpdatedAt, backup.RunID, backup.DatabaseName, backup.ErrorMessage, backup.RemoteStatus)
	return err
}

func (r *BackupRepository) UpdateBackupVerification(id, status, message string) error {
	now := time.Now().Format(time.RFC3339)
	var verifiedAt *string
	if status != VerificationPending {
		verifiedAt = &now
	}
	_, err := r.db.Exec(`UPDATE backups SET verification_status = $1, verification_message = $2,
		verified_at = $3, updated_at = $4 WHERE id = $5`, status, message, verifiedAt, now, id)
	return err
}

func (r *BackupRepository) backupIDsWithVerificationStatus(status string) ([]string, error) {
	rows, err := r.db.Query("SELECT id FROM backups WHERE verification_status = $1 ORDER BY created_at", status)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, func(row rowScanner) (string, error) {
		var id string
		err := row.Scan(&id)
		return id, err
	})
}

func (r *BackupRepository) getBackupsOutsideRetention(connectionID string, cutoffTime *time.Time, count int, source *string, legacy bool) ([]*Backup, error) {
	rows, err := r.db.Query(`
		WITH ranked AS (
			SELECT id, path, s3_object_key, julianday(created_at) AS created,
			       ROW_NUMBER() OVER (
			         PARTITION BY CASE WHEN ?5 THEN COALESCE(database_name, ?4) ELSE database_name END
			         ORDER BY julianday(created_at) DESC, created_at DESC, id DESC
			       ) AS backup_rank
			FROM backups
			WHERE connection_id = ?1 AND status = 'completed'
			     AND COALESCE(remote_status, 'disabled') IN ('disabled', 'synced')
			     AND (?4 IS NULL OR database_name = ?4 OR (?5 AND database_name IS NULL))
		)
		SELECT id, path, s3_object_key FROM ranked
		WHERE backup_rank > 1 AND (created < julianday(?2) OR (?3 > 0 AND backup_rank > ?3))`,
		connectionID, cutoffTime, count, source, legacy)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, func(row rowScanner) (*Backup, error) {
		backup := &Backup{}
		err := row.Scan(&backup.ID, &backup.Path, &backup.S3ObjectKey)
		return backup, err
	})
}

func (r *BackupRepository) backupArtifactsAreShared(backup *Backup) (local, remote bool, err error) {
	err = r.db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM backups WHERE id <> $1 AND path = $2),
		       EXISTS(SELECT 1 FROM backups WHERE id <> $1 AND s3_object_key = $3)`,
		backup.ID, backup.Path, backup.S3ObjectKey).Scan(&local, &remote)
	return
}

func (r *BackupRepository) DeleteBackup(id string) error {
	_, err := r.db.Exec("DELETE FROM backups WHERE id = $1", id)
	return err
}

func (r *BackupRepository) GetBackup(id string) (*Backup, error) {
	return r.getBackup(id, nil)
}

const (
	backupColumns = `id, connection_id, schedule_id, status, path, s3_object_key, size,
		started_time, completed_time, created_at, updated_at`
	backupOutcomeColumns = `run_id, database_name, error_message, remote_status`
)

func (r *BackupRepository) getBackup(id string, owner *uuid.UUID) (*Backup, error) {
	query := "SELECT " + backupColumns + ", verification_status, verification_message, verified_at, " +
		backupOutcomeColumns + " FROM backups WHERE id = $1"
	args := []any{id}
	if owner != nil {
		query += " AND connection_id IN (SELECT id FROM connections WHERE user_id = $2)"
		args = append(args, *owner)
	}
	return scanBackup(r.db.QueryRow(query, args...), true)
}

func scanBackup(row rowScanner, detail bool) (*Backup, error) {
	backup := &Backup{}
	var started, created, updated string
	var completed sql.NullString
	fields := []any{
		&backup.ID, &backup.ConnectionID, &backup.ScheduleID, &backup.Status, &backup.Path, &backup.S3ObjectKey, &backup.Size,
		&started, &completed, &created, &updated,
	}
	if detail {
		fields = append(fields, &backup.VerificationStatus, &backup.VerificationMessage, &backup.VerifiedAt)
	}
	if err := row.Scan(append(fields, &backup.RunID, &backup.DatabaseName, &backup.ErrorMessage, &backup.RemoteStatus)...); err != nil {
		return nil, err
	}
	if err := parseTimestamps(detail,
		timestampField{"started_time", started, &backup.StartedTime},
		nullableTimestamp("completed_time", completed, &backup.CompletedTime),
		timestampField{"created_at", created, &backup.CreatedAt},
		timestampField{"updated_at", updated, &backup.UpdatedAt},
	); err != nil {
		return nil, err
	}
	return backup, nil
}

func (r *BackupRepository) GetAllBackupsWithPagination(opts BackupListOptions) ([]*BackupList, int, error) {
	from := " FROM backups b INNER JOIN connections c ON b.connection_id = c.id WHERE c.user_id = $1"
	args := []any{opts.UserID}

	if opts.Search != "" {
		from += fmt.Sprintf(" AND (LOWER(b.path) LIKE $%[1]d OR LOWER(b.status) LIKE $%[1]d OR LOWER(c.name) LIKE $%[1]d OR LOWER(COALESCE(b.database_name, c.database_name)) LIKE $%[1]d)", len(args)+1)
		args = append(args, "%"+strings.ToLower(opts.Search)+"%")
	}
	for _, filter := range []struct{ column, value string }{
		{"b.status", opts.Status}, {"c.type", opts.DatabaseType},
		{"COALESCE(b.verification_status, 'skipped')", opts.Verification}, {"b.id", opts.BackupID},
		{"b.connection_id", opts.ConnectionID},
	} {
		if filter.value != "" {
			from += fmt.Sprintf(" AND %s = $%d", filter.column, len(args)+1)
			args = append(args, filter.value)
		}
	}
	if opts.DateFrom != nil {
		from += fmt.Sprintf(" AND datetime(b.created_at) >= datetime($%d)", len(args)+1)
		args = append(args, opts.DateFrom.UTC().Format(time.RFC3339))
	}

	var total int
	if err := r.db.QueryRow("SELECT COUNT(*)"+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT
			b.id, b.connection_id, c.type, b.schedule_id, b.status, b.path, b.s3_object_key, b.size,
			b.started_time, b.completed_time, b.created_at, b.updated_at,
			COALESCE(b.database_name, c.database_name, ''), b.verification_status, b.verification_message, b.verified_at, c.name,
			b.run_id, b.error_message, b.remote_status` + from +
		fmt.Sprintf(" ORDER BY julianday(b.created_at) DESC, b.id DESC LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)

	args = append(args, opts.Limit, opts.Offset)
	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	backups := make([]*BackupList, 0)
	for rows.Next() {
		var started, completed sql.NullString
		backup := &BackupList{}
		err := rows.Scan(
			&backup.ID, &backup.ConnectionID, &backup.DatabaseType,
			&backup.ScheduleID, &backup.Status, &backup.Path, &backup.S3ObjectKey, &backup.Size,
			&started, &completed, &backup.CreatedAt, &backup.UpdatedAt,
			&backup.DatabaseName,
			&backup.VerificationStatus, &backup.VerificationMessage, &backup.VerifiedAt,
			&backup.ConnectionName,
			&backup.RunID, &backup.ErrorMessage, &backup.RemoteStatus,
		)
		if err != nil {
			return nil, 0, err
		}

		backup.StartedTime, backup.CompletedTime = started.String, completed.String

		backups = append(backups, backup)
	}

	return backups, total, rows.Err()
}

func (r *BackupRepository) GetBackupsByConnectionID(connectionID string) ([]*Backup, error) {
	rows, err := r.db.Query("SELECT "+backupColumns+", "+backupOutcomeColumns+" FROM backups WHERE connection_id = $1 ORDER BY created_at DESC",
		connectionID)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, func(row rowScanner) (*Backup, error) { return scanBackup(row, false) })
}

func (r *BackupRepository) UpdateBackupS3ObjectKey(backupID string, s3ObjectKey string) error {
	_, err := r.db.Exec(`
		UPDATE backups 
		SET s3_object_key = $1, updated_at = datetime('now') 
		WHERE id = $2`,
		s3ObjectKey, backupID)
	return err
}
