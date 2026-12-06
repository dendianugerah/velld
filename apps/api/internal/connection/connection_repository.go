package connection

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/google/uuid"
)

type ConnectionRepository struct {
	db     *sql.DB
	crypto *common.EncryptionService
}

func NewConnectionRepository(db *sql.DB, crypto *common.EncryptionService) *ConnectionRepository {
	return &ConnectionRepository{db: db, crypto: crypto}
}

type encryptedCredentials struct {
	username, password, sshPassword, sshPrivateKey, d1Token string
}

func (r *ConnectionRepository) encryptCredentials(conn StoredConnection) (encryptedCredentials, error) {
	var c encryptedCredentials
	var err error
	if c.username, err = r.crypto.Encrypt(conn.Username); err != nil {
		return c, err
	}
	if c.password, err = r.crypto.Encrypt(conn.Password); err != nil {
		return c, err
	}
	if c.sshPassword, err = r.encryptOptional(conn.SSHPassword); err != nil {
		return c, err
	}
	if c.sshPrivateKey, err = r.encryptOptional(conn.SSHPrivateKey); err != nil {
		return c, err
	}
	c.d1Token, err = r.encryptOptional(conn.D1APIToken)
	return c, err
}

func (r *ConnectionRepository) decryptCredentials(conn *StoredConnection, c encryptedCredentials) error {
	var err error
	if conn.Username, err = r.crypto.Decrypt(c.username); err != nil {
		return err
	}
	if conn.Password, err = r.crypto.Decrypt(c.password); err != nil {
		return err
	}
	if conn.SSHPassword, err = r.decryptOptional(c.sshPassword); err != nil {
		return err
	}
	if conn.SSHPrivateKey, err = r.decryptOptional(c.sshPrivateKey); err != nil {
		return err
	}
	conn.D1APIToken, err = r.decryptOptional(c.d1Token)
	return err
}

func (r *ConnectionRepository) encryptOptional(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	return r.crypto.Encrypt(value)
}

func (r *ConnectionRepository) decryptOptional(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	return r.crypto.Decrypt(value)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r *ConnectionRepository) commonArgs(conn StoredConnection) ([]any, error) {
	creds, err := r.encryptCredentials(conn)
	if err != nil {
		return nil, err
	}
	return []any{
		conn.Name, conn.Type, conn.Host, conn.Port,
		creds.username, creds.password, conn.DatabaseName,
		boolToInt(conn.SSL), boolToInt(conn.SSHEnabled),
		conn.SSHHost, conn.SSHPort, conn.SSHUsername,
		creds.sshPassword, creds.sshPrivateKey, conn.DatabaseSize,
		boolToInt(conn.S3CleanupOnRetention), conn.MongoAuthSource,
		conn.D1AccountID, conn.D1DatabaseID, creds.d1Token,
	}, nil
}

func (r *ConnectionRepository) Save(conn StoredConnection) error {
	args, err := r.commonArgs(conn)
	if err != nil {
		return err
	}
	args = append(args, conn.ID, conn.CreatedAt, conn.UpdatedAt, conn.LastConnectedAt, conn.UserID, conn.Status)

	const query = `
		INSERT INTO connections (
			name, type, host, port, username, password, database_name,
			ssl, ssh_enabled, ssh_host, ssh_port, ssh_username,
			ssh_password, ssh_private_key, database_size, s3_cleanup_on_retention,
			mongo_auth_source, d1_account_id, d1_database_id, d1_api_token,
			id, created_at, updated_at, last_connected_at, user_id, status
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
			$14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26
		)`
	_, err = r.db.Exec(query, args...)
	return err
}

func (r *ConnectionRepository) GetConnection(id string) (*StoredConnection, error) {
	return r.getConnection(id, nil)
}

func (r *ConnectionRepository) GetOwnedConnection(id string, userID uuid.UUID) (*StoredConnection, error) {
	return r.getConnection(id, &userID)
}

func (r *ConnectionRepository) getConnection(id string, userID *uuid.UUID) (*StoredConnection, error) {
	var conn StoredConnection
	var creds encryptedCredentials
	var legacySelection, jsonSelection sql.NullString
	var sslInt, sshEnabledInt, s3CleanupInt int

	query := `SELECT
		id, name, type, host, port, username, password, database_name, ssl,
		database_size, created_at, updated_at, last_connected_at, user_id, status,
		ssh_enabled, ssh_host, ssh_port, ssh_username,
		COALESCE(ssh_password, ''), COALESCE(ssh_private_key, ''),
		selected_databases, selected_databases_json,
		COALESCE(s3_cleanup_on_retention, 1), mongo_auth_source,
		d1_account_id, d1_database_id, d1_api_token
	FROM connections WHERE id = $1`

	args := []any{id}
	if userID != nil {
		query += " AND user_id = $2"
		args = append(args, *userID)
	}
	err := r.db.QueryRow(query, args...).Scan(
		&conn.ID, &conn.Name, &conn.Type, &conn.Host, &conn.Port,
		&creds.username, &creds.password, &conn.DatabaseName, &sslInt,
		&conn.DatabaseSize, &conn.CreatedAt, &conn.UpdatedAt, &conn.LastConnectedAt,
		&conn.UserID, &conn.Status, &sshEnabledInt, &conn.SSHHost, &conn.SSHPort,
		&conn.SSHUsername, &creds.sshPassword, &creds.sshPrivateKey,
		&legacySelection, &jsonSelection, &s3CleanupInt, &conn.MongoAuthSource,
		&conn.D1AccountID, &conn.D1DatabaseID, &creds.d1Token,
	)
	if err != nil {
		return nil, err
	}

	conn.SSL = sslInt != 0
	conn.SSHEnabled = sshEnabledInt != 0
	conn.S3CleanupOnRetention = s3CleanupInt != 0

	if conn.SelectedDatabases, err = decodeSelectedDatabases(jsonSelection, legacySelection); err != nil {
		return nil, err
	}
	if err := r.decryptCredentials(&conn, creds); err != nil {
		return nil, err
	}
	return &conn, nil
}

func decodeSelectedDatabases(jsonSelection, legacySelection sql.NullString) ([]string, error) {
	if jsonSelection.Valid {
		var dbs []string
		err := json.Unmarshal([]byte(jsonSelection.String), &dbs)
		return dbs, err
	}
	if !legacySelection.Valid {
		return nil, nil
	}
	var dbs []string
	for _, name := range strings.Split(legacySelection.String, ",") {
		if name != "" {
			dbs = append(dbs, name)
		}
	}
	return dbs, nil
}

func (r *ConnectionRepository) Update(conn StoredConnection) error {
	args, err := r.commonArgs(conn)
	if err != nil {
		return err
	}
	args = append(args, conn.ID, conn.UserID)

	const query = `
		UPDATE connections SET
			name = $1, type = $2, host = $3, port = $4,
			username = $5, password = $6, database_name = $7,
			ssl = $8, ssh_enabled = $9, ssh_host = $10, ssh_port = $11,
			ssh_username = $12, ssh_password = $13, ssh_private_key = $14,
			database_size = $15, s3_cleanup_on_retention = $16, mongo_auth_source = $17,
			d1_account_id = $18, d1_database_id = $19, d1_api_token = $20, updated_at = CURRENT_TIMESTAMP
		WHERE id = $21 AND user_id = $22`
	return requireConnectionRow(r.db.Exec(query, args...))
}

func (r *ConnectionRepository) ListByUserID(userID uuid.UUID) ([]ConnectionListItem, error) {
	const query = `
		SELECT
			c.id, c.name, c.type, c.host, c.status, c.database_size,
			b.completed_time as last_backup_time,
			COALESCE(bs.enabled, false) as backup_enabled,
			bs.cron_schedule, bs.retention_days, bs.retention_count,
			COALESCE(c.s3_cleanup_on_retention, 1) as s3_cleanup_on_retention
		FROM connections c
		LEFT JOIN backup_schedules bs ON c.id = bs.connection_id AND bs.enabled = true
		LEFT JOIN backups b ON c.id = b.connection_id
			AND b.completed_time = (
				SELECT MAX(completed_time)
				FROM backups
				WHERE connection_id = c.id
			)
		WHERE c.user_id = $1
		GROUP BY c.id, c.name, c.type, c.host, c.status, c.database_size, b.completed_time, bs.enabled, bs.cron_schedule, bs.retention_days, bs.retention_count, c.s3_cleanup_on_retention`

	rows, err := r.db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var connections []ConnectionListItem
	for rows.Next() {
		var conn ConnectionListItem
		var s3CleanupInt int
		err := rows.Scan(
			&conn.ID, &conn.Name, &conn.Type, &conn.Host, &conn.Status,
			&conn.DatabaseSize, &conn.LastBackupTime, &conn.BackupEnabled,
			&conn.CronSchedule, &conn.RetentionDays, &conn.RetentionCount, &s3CleanupInt,
		)
		if err != nil {
			return nil, err
		}
		conn.S3CleanupOnRetention = s3CleanupInt != 0
		connections = append(connections, conn)
	}
	return connections, rows.Err()
}

func (r *ConnectionRepository) connectionEndpoints(userID uuid.UUID) (map[string]map[dockerEndpoint]bool, error) {
	rows, err := r.db.Query("SELECT type, host, port FROM connections WHERE user_id = $1", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	endpoints := make(map[string]map[dockerEndpoint]bool)
	for rows.Next() {
		var dbType, host string
		var port int
		if err := rows.Scan(&dbType, &host, &port); err != nil {
			return nil, err
		}
		if endpoints[dbType] == nil {
			endpoints[dbType] = make(map[dockerEndpoint]bool)
		}
		endpoints[dbType][normalizeDockerEndpoint(host, port)] = true
	}
	return endpoints, rows.Err()
}

func (r *ConnectionRepository) Delete(id string) error {
	_, err := r.db.Exec("DELETE FROM connections WHERE id = $1", id)
	return err
}

func (r *ConnectionRepository) DeleteOwned(id string, userID uuid.UUID) error {
	return requireConnectionRow(r.db.Exec("DELETE FROM connections WHERE id = $1 AND user_id = $2", id, userID))
}

func (r *ConnectionRepository) UpdateSelectedDatabases(conn *StoredConnection, databases []string) error {
	if databases == nil {
		databases = []string{}
	}
	data, err := json.Marshal(databases)
	if err != nil {
		return err
	}
	const query = `UPDATE connections SET selected_databases_json = $1, updated_at = datetime('now')
		WHERE id = $2 AND user_id = $3 AND type = $4`
	return requireConnectionRow(r.db.Exec(query, string(data), conn.ID, conn.UserID, conn.Type))
}

func (r *ConnectionRepository) UpdateSettings(conn *StoredConnection, cleanup bool) error {
	const query = `UPDATE connections SET s3_cleanup_on_retention = $1, updated_at = CURRENT_TIMESTAMP WHERE id = $2 AND user_id = $3`
	return requireConnectionRow(r.db.Exec(query, cleanup, conn.ID, conn.UserID))
}

func requireConnectionRow(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}
