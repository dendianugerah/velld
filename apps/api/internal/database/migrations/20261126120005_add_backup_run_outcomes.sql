-- +goose Up
CREATE TABLE backup_runs (
    id TEXT PRIMARY KEY,
    connection_id TEXT NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
    schedule_id TEXT REFERENCES backup_schedules(id) ON DELETE SET NULL,
    status TEXT NOT NULL,
    expected_count INTEGER NOT NULL,
    completed_count INTEGER NOT NULL DEFAULT 0,
    error_message TEXT,
    started_at DATETIME NOT NULL,
    completed_at DATETIME
);
ALTER TABLE backups ADD COLUMN run_id TEXT REFERENCES backup_runs(id) ON DELETE SET NULL;
ALTER TABLE backups ADD COLUMN database_name TEXT;
ALTER TABLE backups ADD COLUMN error_message TEXT;
ALTER TABLE backups ADD COLUMN remote_status TEXT;
CREATE INDEX backups_pending_sync ON backups(remote_status)
    WHERE remote_status IN ('pending', 'purge_pending');

-- +goose Down
DROP INDEX backups_pending_sync;
ALTER TABLE backups DROP COLUMN remote_status;
ALTER TABLE backups DROP COLUMN error_message;
ALTER TABLE backups DROP COLUMN database_name;
ALTER TABLE backups DROP COLUMN run_id;
DROP TABLE backup_runs;
