package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/dendianugerah/velld/internal/common/response"
	"github.com/dendianugerah/velld/internal/connection"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

var errSchemaDiffInput = errors.New("invalid schema comparison")

type schemaDiffRequest struct {
	TargetBackupID string `json:"target_backup_id"`
	TargetLive     bool   `json:"target_live"`
}

func (h *BackupHandler) SchemaDiff(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendLoggedError(w, r, http.StatusUnauthorized, "Authentication required")
		return
	}
	var req schemaDiffRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		response.SendLoggedError(w, r, http.StatusBadRequest, "Invalid comparison request: "+err.Error())
		return
	}
	if (req.TargetBackupID != "") == req.TargetLive {
		response.SendLoggedError(w, r, http.StatusBadRequest, "Choose either a target backup or the live database")
		return
	}
	migration, err := h.backupService.compareSchemas(r.Context(), userID, mux.Vars(r)["id"], req)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		response.SendLoggedError(w, r, http.StatusNotFound, "Backup not found")
	case errors.Is(err, errSchemaDiffInput):
		response.SendLoggedError(w, r, http.StatusBadRequest, err.Error())
	case err != nil:
		response.SendLoggedError(w, r, http.StatusInternalServerError, err.Error())
	default:
		response.SendSuccess(w, "Schema compared", map[string]string{"migration_sql": migration})
	}
}

func (s *BackupService) schemaDiffBackup(id string, userID uuid.UUID) (*Backup, *connection.StoredConnection, error) {
	b, err := s.backupRepo.GetBackup(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, sql.ErrNoRows
		}
		return nil, nil, fmt.Errorf("Could not look up the backup: %w", err)
	}
	conn, err := s.connStorage.GetConnection(b.ConnectionID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && conn.UserID != userID) {
		return nil, nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, nil, fmt.Errorf("Could not look up the backup connection: %w", err)
	}
	if b.Status != "completed" {
		return nil, nil, fmt.Errorf("only completed backups can be compared: %w", errSchemaDiffInput)
	}
	if conn.Type != "postgresql" && conn.Type != "mysql" {
		return nil, nil, fmt.Errorf("schema diff is supported only for PostgreSQL and MySQL: %w", errSchemaDiffInput)
	}
	return b, conn, nil
}

func (s *BackupService) compareSchemas(ctx context.Context, userID uuid.UUID, id string, req schemaDiffRequest) (string, error) {
	source, conn, err := s.schemaDiffBackup(id, userID)
	if err != nil {
		return "", err
	}
	var target *Backup
	var targetConn *connection.StoredConnection
	if !req.TargetLive {
		target, targetConn, err = s.schemaDiffBackup(req.TargetBackupID, userID)
		if err != nil {
			return "", err
		}
		if targetConn.Type != conn.Type {
			return "", fmt.Errorf("both backups must use the same database engine: %w", errSchemaDiffInput)
		}
		if source.ID == target.ID {
			return "", nil
		}
	}

	ctx, cancel := context.WithTimeout(ctx, restoreCheckTimeout)
	defer cancel()
	select {
	case s.restoreChecks.slot <- struct{}{}:
		defer func() { <-s.restoreChecks.slot }()
	case <-ctx.Done():
		return "", fmt.Errorf("Could not start the comparison: %w while waiting for a restore slot", ctx.Err())
	}
	pingCtx, pingCancel := context.WithTimeout(ctx, 5*time.Second)
	err = s.restoreChecks.docker.ping(pingCtx)
	pingCancel()
	if err != nil {
		return "", fmt.Errorf("Docker is not reachable from the API; check the Docker socket mount: %w", err)
	}

	before, err := s.readBackupSchema(ctx, source, conn)
	if err != nil {
		return "", err
	}
	var after databaseSchema
	if req.TargetLive {
		live := *conn
		live.DatabaseName = backupDatabaseName(source, conn)
		tunnel, host, port, err := s.setupSSHTunnelIfNeeded(ctx, &live)
		if err != nil {
			return "", fmt.Errorf("Could not open the live database SSH tunnel: %w", err)
		}
		if tunnel != nil {
			defer tunnel.Stop()
		}
		live.Host, live.Port = host, port
		after, err = readDatabaseSchema(ctx, &live)
		if err != nil {
			return "", fmt.Errorf("Could not inspect the live database schema: %w", err)
		}
	} else {
		after, err = s.readBackupSchema(ctx, target, targetConn)
		if err != nil {
			return "", err
		}
	}
	return generateMigration(conn.Type == "postgresql", before, after)
}

func (s *BackupService) readBackupSchema(ctx context.Context, b *Backup, conn *connection.StoredConnection) (databaseSchema, error) {
	file, temporary, err := s.ensureBackupFileAvailable(ctx, b, conn.UserID)
	if err != nil {
		return databaseSchema{}, fmt.Errorf("The backup file is unavailable: %w", err)
	}
	if temporary {
		defer removeTemporaryArtifact(file)
	}
	dump, err := inspectDump(conn.Type, file)
	if err != nil {
		return databaseSchema{}, fmt.Errorf("The backup file is unreadable: %w", err)
	}
	target := restoreCheckTargetFor(conn.Type, dump.serverVersion, backupDatabaseName(b, conn))
	docker := s.restoreChecks.docker
	container, err := docker.start(ctx, target.image, target.port, target.env, false, containerPurpose{
		service:   "schema-diff",
		prefix:    "velld-schema-diff",
		dbName:    target.conn.DatabaseName,
		engine:    conn.Type,
		installID: s.installID(),
	})
	if err != nil {
		return databaseSchema{}, fmt.Errorf("Could not start the schema comparison container: %w", err)
	}
	defer docker.remove(container.id)
	target.conn.Host, target.conn.Port = container.host, container.port
	if _, err := s.restoreIntoTarget(ctx, &target, file, dump); err != nil {
		return databaseSchema{}, err
	}
	schema, err := readDatabaseSchema(ctx, &target.conn)
	if err != nil {
		return databaseSchema{}, fmt.Errorf("Could not inspect the restored schema: %w", err)
	}
	return schema, nil
}
