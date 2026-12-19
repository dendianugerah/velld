-- +goose Up
CREATE TABLE IF NOT EXISTS velld_instance (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS test_databases (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    source_type TEXT NOT NULL,
    source_id TEXT NOT NULL,
    database_name TEXT NOT NULL,
    engine TEXT NOT NULL,
    container_id TEXT NOT NULL DEFAULT '',
    container_name TEXT NOT NULL DEFAULT '',
    install_id TEXT NOT NULL,
    state TEXT NOT NULL,
    last_error TEXT NOT NULL DEFAULT '',
    expires_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_test_databases_user_state ON test_databases(user_id, state);
CREATE INDEX IF NOT EXISTS idx_test_databases_state_expires ON test_databases(state, expires_at);

-- +goose Down
DROP TABLE IF EXISTS test_databases;
DROP TABLE IF EXISTS velld_instance;
