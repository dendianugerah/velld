package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/dendianugerah/velld/internal/common/response"
	"github.com/dendianugerah/velld/internal/connection"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

const (
	backupBranchLabel = "velld.backup-branch"
	backupBranchTTL   = 24 * time.Hour
)

var (
	errBranchUnavailable = errors.New("only completed backups can be opened as test databases")
	errBranchUnsupported = errors.New("test databases are supported for PostgreSQL, MySQL, MariaDB, and MongoDB")
)

type backupBranch struct {
	ID               string    `json:"id"`
	ContainerName    string    `json:"container_name"`
	DatabaseName     string    `json:"database_name"`
	Engine           string    `json:"engine"`
	State            string    `json:"state"`
	ConnectionString string    `json:"connection_string"`
	ExpiresAt        time.Time `json:"expires_at"`
}

func (h *BackupHandler) CreateBackupBranch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendLoggedError(w, r, http.StatusUnauthorized, "Authentication required")
		return
	}
	branch, err := h.backupService.createBackupBranch(r.Context(), mux.Vars(r)["id"], userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		response.SendLoggedError(w, r, http.StatusNotFound, "Backup not found")
	case errors.Is(err, errBranchUnavailable), errors.Is(err, errBranchUnsupported):
		response.SendLoggedError(w, r, http.StatusBadRequest, err.Error())
	case errors.Is(err, errBranchLimitReached):
		response.SendLoggedError(w, r, http.StatusTooManyRequests, err.Error())
	case err != nil:
		response.SendLoggedError(w, r, http.StatusInternalServerError, err.Error())
	default:
		response.SendSuccess(w, "Test database opened", branch)
	}
}

func (s *BackupService) createBackupBranch(ctx context.Context, id string, userID uuid.UUID) (*backupBranch, error) {
	backup, err := s.backupRepo.GetBackup(id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("Could not look up the backup: %w", err)
	}
	conn, err := s.connStorage.GetConnection(backup.ConnectionID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && conn.UserID != userID) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, fmt.Errorf("Could not look up the backup connection: %w", err)
	}
	if backup.Status != "completed" {
		return nil, errBranchUnavailable
	}
	if _, ok := restoreTools[conn.Type]; !ok {
		return nil, errBranchUnsupported
	}

	ctx, cancel := context.WithTimeout(ctx, restoreCheckTimeout)
	defer cancel()
	select {
	case s.restoreChecks.slot <- struct{}{}:
		defer func() { <-s.restoreChecks.slot }()
	case <-ctx.Done():
		return nil, fmt.Errorf("Could not start the test database: %w while waiting for a restore slot", ctx.Err())
	}
	docker := s.restoreChecks.docker
	pingCtx, pingCancel := context.WithTimeout(ctx, 5*time.Second)
	err = docker.ping(pingCtx)
	pingCancel()
	if err != nil {
		return nil, fmt.Errorf("Docker is not reachable from the API; check the Docker socket mount: %w", err)
	}
	file, temporary, err := s.ensureBackupFileAvailable(ctx, backup, userID)
	if err != nil {
		return nil, fmt.Errorf("The backup file is unavailable: %w", err)
	}
	if temporary {
		defer removeTemporaryArtifact(file)
	}
	dump, err := inspectDump(conn.Type, file)
	if err != nil {
		return nil, fmt.Errorf("The backup file is unreadable: %w", err)
	}

	target := restoreCheckTargetFor(conn.Type, dump.serverVersion, backupDatabaseName(backup, conn))
	if conn.Type == "mongodb" {
		target.conn.Username, target.conn.Password, target.conn.MongoAuthSource = "velld", randomPassword(), "admin"
		target.env = []string{"MONGO_INITDB_ROOT_USERNAME=" + target.conn.Username, "MONGO_INITDB_ROOT_PASSWORD=" + target.conn.Password}
	}
	lease, err := s.reserveTestDatabaseLease(userID, "backup", backup.ID.String(), target.conn.DatabaseName, conn.Type)
	if err != nil {
		return nil, err
	}
	ready := false
	var containerID string
	defer func() {
		if !ready {
			s.releaseFailedTestDatabase(lease.ID, containerID)
		}
	}()

	container, err := docker.start(ctx, target.image, target.port, target.env, true, containerPurpose{
		service:   "test-db",
		prefix:    "velld-test",
		dbName:    target.conn.DatabaseName,
		engine:    conn.Type,
		installID: lease.InstallID,
		branchID:  lease.ID,
	})
	if err != nil {
		return nil, fmt.Errorf("Could not start the test database container: %w", err)
	}
	containerID = container.id
	_ = s.attachTestDatabaseContainer(lease.ID, container.id, container.name)

	target.conn.Host, target.conn.Port = container.host, container.port
	if _, err := s.restoreIntoTarget(ctx, &target, file, dump); err != nil {
		return nil, err
	}

	user, password := "velld_"+randomPassword()[:16], randomPassword()
	if err := maskBranch(ctx, &target.conn, user, password); err != nil {
		return nil, fmt.Errorf("Could not safely mask the test database; no connection was issued: %w", err)
	}
	if err := s.markTestDatabaseRunning(lease.ID); err != nil {
		return nil, fmt.Errorf("Could not record the running test database: %w", err)
	}
	ready = true
	return &backupBranch{
		ID:               lease.ID,
		ContainerName:    container.name,
		DatabaseName:     target.conn.DatabaseName,
		Engine:           conn.Type,
		State:            testDBStateRunning,
		ConnectionString: branchConnectionString(&target.conn, container.publishedPort, user, password),
		ExpiresAt:        lease.ExpiresAt,
	}, nil
}

func branchConnectionString(conn *connection.StoredConnection, port int, user, password string) string {
	uri := url.URL{
		Scheme:  conn.Type,
		User:    url.UserPassword(user, password),
		Host:    net.JoinHostPort("127.0.0.1", strconv.Itoa(port)),
		Path:    "/" + conn.DatabaseName,
		RawPath: "/" + url.PathEscape(conn.DatabaseName),
	}
	switch conn.Type {
	case "postgresql":
		uri.RawQuery = "sslmode=disable"
	case "mariadb":
		uri.Scheme = "mysql"
	}
	return uri.String()
}

func (s *BackupService) CleanExpiredBackupBranches() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	startup := true
	for {
		ctx, cancel := context.WithTimeout(context.Background(), restoreCheckCleanupTimeout)
		s.ReconcileTestDatabases(ctx, startup)
		cancel()
		startup = false
		<-ticker.C
	}
}

func maskBranch(ctx context.Context, conn *connection.StoredConnection, user, password string) error {
	mask := newBranchMasker()
	switch conn.Type {
	case "mongodb":
		return mask.mongo(ctx, conn, user, password)
	case "postgresql", "mysql", "mariadb":
		return mask.sql(ctx, conn, user, password)
	default:
		return fmt.Errorf("unsupported database type %s", conn.Type)
	}
}
