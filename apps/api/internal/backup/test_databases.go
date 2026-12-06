package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/dendianugerah/velld/internal/common/response"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

const (
	testDBStateProvisioning = "provisioning"
	testDBStateRunning      = "running"
	testDBStateDeleting     = "deleting"
	testDBStateDeleted      = "deleted"
	testDBStateFailed       = "failed"

	defaultMaxTestDatabases        = 3
	defaultMaxTestDatabasesPerUser = 2
)

var (
	errBranchLimitReached = errors.New("test database limit reached")
	errBranchDeleteRetry  = errors.New("could not stop the test database container right now")
)

type TestDatabase struct {
	ID            string    `json:"id"`
	SourceType    string    `json:"source_type"`
	SourceID      string    `json:"source_id"`
	DatabaseName  string    `json:"database_name"`
	Engine        string    `json:"engine"`
	ContainerName string    `json:"container_name"`
	State         string    `json:"state"`
	LastError     string    `json:"last_error,omitempty"`
	ExpiresAt     time.Time `json:"expires_at"`
	CreatedAt     time.Time `json:"created_at"`
}

type testDatabaseRecord struct {
	TestDatabase
	UserID      uuid.UUID
	ContainerID string
	InstallID   string
}

func envPositiveInt(name string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func (s *BackupService) nowUTC() time.Time {
	if s.restoreChecks != nil && s.restoreChecks.now != nil {
		return s.restoreChecks.now().UTC()
	}
	return time.Now().UTC()
}

func (s *BackupService) installID() string {
	s.restoreChecks.branchMu.Lock()
	defer s.restoreChecks.branchMu.Unlock()
	if s.restoreChecks.installID != "" {
		return s.restoreChecks.installID
	}
	var id string
	err := s.backupRepo.db.QueryRow("SELECT value FROM velld_instance WHERE key = 'install_id'").Scan(&id)
	if err == nil && strings.TrimSpace(id) != "" {
		s.restoreChecks.installID = strings.TrimSpace(id)
		return s.restoreChecks.installID
	}
	id = uuid.NewString()
	_, _ = s.backupRepo.db.Exec("INSERT OR IGNORE INTO velld_instance (key, value) VALUES ('install_id', ?)", id)
	var persisted string
	if err := s.backupRepo.db.QueryRow("SELECT value FROM velld_instance WHERE key = 'install_id'").Scan(&persisted); err == nil && persisted != "" {
		id = persisted
	}
	s.restoreChecks.installID = id
	return id
}

func (s *BackupService) reserveTestDatabaseLease(userID uuid.UUID, sourceType, sourceID, dbName, engine string) (testDatabaseRecord, error) {
	if err := checkDiskBudget(s.backupDir); err != nil {
		return testDatabaseRecord{}, err
	}
	installID := s.installID()

	s.restoreChecks.branchMu.Lock()
	defer s.restoreChecks.branchMu.Unlock()

	maxTotal := envPositiveInt("VELLD_MAX_TEST_DATABASES", defaultMaxTestDatabases)
	maxUser := envPositiveInt("VELLD_MAX_TEST_DATABASES_PER_USER", defaultMaxTestDatabasesPerUser)

	var totalActive, userActive int
	if err := s.backupRepo.db.QueryRow(
		`SELECT COUNT(*) FROM test_databases WHERE install_id = ? AND state IN (?, ?, ?)`,
		installID, testDBStateProvisioning, testDBStateRunning, testDBStateDeleting,
	).Scan(&totalActive); err != nil {
		return testDatabaseRecord{}, fmt.Errorf("check active test databases: %w", err)
	}
	if totalActive >= maxTotal {
		return testDatabaseRecord{}, fmt.Errorf("%w: %d of %d test databases are active on this instance; delete an existing test database first", errBranchLimitReached, totalActive, maxTotal)
	}
	if err := s.backupRepo.db.QueryRow(
		`SELECT COUNT(*) FROM test_databases WHERE install_id = ? AND user_id = ? AND state IN (?, ?, ?)`,
		installID, userID.String(), testDBStateProvisioning, testDBStateRunning, testDBStateDeleting,
	).Scan(&userActive); err != nil {
		return testDatabaseRecord{}, fmt.Errorf("check user active test databases: %w", err)
	}
	if userActive >= maxUser {
		return testDatabaseRecord{}, fmt.Errorf("%w: you already have %d of %d active test databases; delete one before opening another", errBranchLimitReached, userActive, maxUser)
	}

	now := s.nowUTC().Truncate(time.Second)
	expires := now.Add(backupBranchTTL)
	rec := testDatabaseRecord{
		TestDatabase: TestDatabase{
			ID:           uuid.NewString(),
			SourceType:   sourceType,
			SourceID:     sourceID,
			DatabaseName: dbName,
			Engine:       engine,
			State:        testDBStateProvisioning,
			ExpiresAt:    expires,
			CreatedAt:    now,
		},
		UserID:    userID,
		InstallID: installID,
	}
	_, err := s.backupRepo.db.Exec(`INSERT INTO test_databases (
		id, user_id, source_type, source_id, database_name, engine,
		container_id, container_name, install_id, state, last_error,
		expires_at, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, '', '', ?, ?, '', ?, ?, ?)`,
		rec.ID, userID.String(), sourceType, sourceID, dbName, engine,
		installID, testDBStateProvisioning, expires, now, now,
	)
	if err != nil {
		return testDatabaseRecord{}, fmt.Errorf("record test database lease: %w", err)
	}
	return rec, nil
}

func (s *BackupService) attachTestDatabaseContainer(id, containerID, containerName string) error {
	_, err := s.backupRepo.db.Exec(
		`UPDATE test_databases SET container_id = ?, container_name = ?, updated_at = ? WHERE id = ?`,
		containerID, containerName, s.nowUTC(), id,
	)
	return err
}

func (s *BackupService) markTestDatabaseRunning(id string) error {
	_, err := s.backupRepo.db.Exec(
		`UPDATE test_databases SET state = ?, last_error = '', updated_at = ? WHERE id = ?`,
		testDBStateRunning, s.nowUTC(), id,
	)
	return err
}

func (s *BackupService) removeTestDatabaseContainer(ctx context.Context, id, containerID string) error {
	docker := s.restoreChecks.docker
	if containerID != "" {
		return docker.removeChecked(ctx, containerID)
	}
	containers, err := docker.listContainersByLabels(ctx, velldBranchIDLabel+"="+id)
	if err != nil {
		return err
	}
	for _, c := range containers {
		if err := docker.removeChecked(ctx, c.Id); err != nil {
			return err
		}
	}
	return nil
}

func (s *BackupService) releaseFailedTestDatabase(id, containerID string) {
	ctx, cancel := context.WithTimeout(context.Background(), restoreCheckCleanupTimeout)
	defer cancel()
	if err := s.removeTestDatabaseContainer(ctx, id, containerID); err != nil {
		_, _ = s.backupRepo.db.Exec(
			`UPDATE test_databases SET state = ?, last_error = ?, updated_at = ? WHERE id = ?`,
			testDBStateDeleting, err.Error(), s.nowUTC(), id,
		)
		return
	}
	_, _ = s.backupRepo.db.Exec(
		`UPDATE test_databases SET state = ?, last_error = '', updated_at = ? WHERE id = ?`,
		testDBStateFailed, s.nowUTC(), id,
	)
}

func (s *BackupService) ListTestDatabases(userID uuid.UUID, sourceID string) ([]TestDatabase, error) {
	query := `SELECT id, source_type, source_id, database_name, engine, container_name, state, last_error, expires_at, created_at
		FROM test_databases
		WHERE user_id = ? AND state IN (?, ?, ?)`
	args := []any{userID.String(), testDBStateProvisioning, testDBStateRunning, testDBStateDeleting}
	if sourceID != "" {
		query += " AND source_id = ?"
		args = append(args, sourceID)
	}
	query += " ORDER BY created_at DESC"

	rows, err := s.backupRepo.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []TestDatabase{}
	for rows.Next() {
		var item TestDatabase
		if err := rows.Scan(
			&item.ID, &item.SourceType, &item.SourceID, &item.DatabaseName, &item.Engine,
			&item.ContainerName, &item.State, &item.LastError, &item.ExpiresAt, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *BackupService) DeleteTestDatabase(ctx context.Context, userID uuid.UUID, id string) (*TestDatabase, error) {
	var rec testDatabaseRecord
	var userStr string
	err := s.backupRepo.db.QueryRow(`SELECT id, user_id, source_type, source_id, database_name, engine,
		container_id, container_name, install_id, state, last_error, expires_at, created_at
		FROM test_databases WHERE id = ? AND user_id = ?`, id, userID.String()).Scan(
		&rec.ID, &userStr, &rec.SourceType, &rec.SourceID, &rec.DatabaseName, &rec.Engine,
		&rec.ContainerID, &rec.ContainerName, &rec.InstallID, &rec.State, &rec.LastError,
		&rec.ExpiresAt, &rec.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	if rec.State == testDBStateDeleted || rec.State == testDBStateFailed {
		rec.State = testDBStateDeleted
		return &rec.TestDatabase, nil
	}

	now := s.nowUTC()
	if _, err := s.backupRepo.db.Exec(
		`UPDATE test_databases SET state = ?, updated_at = ? WHERE id = ?`,
		testDBStateDeleting, now, rec.ID,
	); err != nil {
		return nil, err
	}
	rec.State = testDBStateDeleting

	cleanupCtx, cancel := context.WithTimeout(ctx, restoreCheckCleanupTimeout)
	defer cancel()
	if err := s.removeTestDatabaseContainer(cleanupCtx, rec.ID, rec.ContainerID); err != nil {
		rec.LastError = err.Error()
		_, _ = s.backupRepo.db.Exec(
			`UPDATE test_databases SET state = ?, last_error = ?, updated_at = ? WHERE id = ?`,
			testDBStateDeleting, rec.LastError, s.nowUTC(), rec.ID,
		)
		return &rec.TestDatabase, fmt.Errorf("%w: %v", errBranchDeleteRetry, err)
	}

	rec.State = testDBStateDeleted
	rec.LastError = ""
	_, _ = s.backupRepo.db.Exec(
		`UPDATE test_databases SET state = ?, last_error = '', updated_at = ? WHERE id = ?`,
		testDBStateDeleted, s.nowUTC(), rec.ID,
	)
	return &rec.TestDatabase, nil
}

func (s *BackupService) ReconcileTestDatabases(ctx context.Context, startup bool) {
	installID := s.installID()
	now := s.nowUTC()

	if startup {
		// Any row still in 'provisioning' on startup was abandoned by an API restart/crash.
		_, _ = s.backupRepo.db.Exec(
			`UPDATE test_databases SET state = ?, last_error = 'interrupted by API restart', updated_at = ?
			 WHERE install_id = ? AND state = ?`,
			testDBStateDeleting, now, installID, testDBStateProvisioning,
		)
	}

	// Retry startup leftover sweeps for short-lived check containers if they haven't succeeded yet.
	if startup || !s.restoreChecks.leftoversCleaned {
		rcErr := s.restoreChecks.docker.removeOwnedLeftovers(ctx, restoreCheckLabel, installID)
		pgErr := s.restoreChecks.docker.removeOwnedLeftovers(ctx, pg18Label, installID)
		if rcErr == nil && pgErr == nil {
			s.restoreChecks.leftoversCleaned = true
		}
	}

	// Transition expired running copies to deleting.
	_, _ = s.backupRepo.db.Exec(
		`UPDATE test_databases SET state = ?, updated_at = ?
		 WHERE install_id = ? AND state = ? AND expires_at <= ?`,
		testDBStateDeleting, now, installID, testDBStateRunning, now,
	)

	// Process every deleting record for this install.
	rows, err := s.backupRepo.db.Query(
		`SELECT id, container_id FROM test_databases WHERE install_id = ? AND state = ?`,
		installID, testDBStateDeleting,
	)
	if err == nil {
		type pendingDelete struct{ id, containerID string }
		var queue []pendingDelete
		for rows.Next() {
			var p pendingDelete
			if scanErr := rows.Scan(&p.id, &p.containerID); scanErr == nil {
				queue = append(queue, p)
			}
		}
		rows.Close()
		for _, item := range queue {
			if rmErr := s.removeTestDatabaseContainer(ctx, item.id, item.containerID); rmErr != nil {
				_, _ = s.backupRepo.db.Exec(
					`UPDATE test_databases SET last_error = ?, updated_at = ? WHERE id = ?`,
					rmErr.Error(), s.nowUTC(), item.id,
				)
				continue
			}
			_, _ = s.backupRepo.db.Exec(
				`UPDATE test_databases SET state = ?, last_error = '', updated_at = ? WHERE id = ?`,
				testDBStateDeleted, s.nowUTC(), item.id,
			)
		}
	}

	// Sweep orphaned Docker containers belonging to this install (or legacy unlabeled containers past TTL).
	activeIDs := map[string]bool{}
	activeContainerIDs := map[string]bool{}
	activeRows, err := s.backupRepo.db.Query(
		`SELECT id, container_id FROM test_databases WHERE install_id = ? AND state IN (?, ?)`,
		installID, testDBStateProvisioning, testDBStateRunning,
	)
	if err == nil {
		for activeRows.Next() {
			var id, cid string
			if activeRows.Scan(&id, &cid) == nil {
				activeIDs[id] = true
				if cid != "" {
					activeContainerIDs[cid] = true
				}
			}
		}
		activeRows.Close()
	}

	containers, err := s.restoreChecks.docker.listContainersByLabels(ctx, backupBranchLabel)
	if err != nil {
		return
	}
	legacyCutoff := now.Add(-backupBranchTTL).Unix()
	for _, c := range containers {
		owner := c.Labels[velldInstallIDLabel]
		if owner == "" {
			if c.Created <= legacyCutoff {
				_ = s.restoreChecks.docker.removeChecked(ctx, c.Id)
			}
			continue
		}
		if owner != installID {
			continue
		}
		branchID := c.Labels[velldBranchIDLabel]
		if (branchID != "" && activeIDs[branchID]) || activeContainerIDs[c.Id] {
			continue
		}
		_ = s.restoreChecks.docker.removeChecked(ctx, c.Id)
	}
}

func (h *BackupHandler) ListTestDatabases(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendLoggedError(w, r, http.StatusUnauthorized, "Authentication required")
		return
	}
	items, err := h.backupService.ListTestDatabases(userID, strings.TrimSpace(r.URL.Query().Get("source_id")))
	if err != nil {
		response.SendLoggedError(w, r, http.StatusInternalServerError, err.Error())
		return
	}
	response.SendSuccess(w, "Test databases retrieved", items)
}

func (h *BackupHandler) DeleteTestDatabase(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendLoggedError(w, r, http.StatusUnauthorized, "Authentication required")
		return
	}
	item, err := h.backupService.DeleteTestDatabase(r.Context(), userID, mux.Vars(r)["id"])
	switch {
	case errors.Is(err, sql.ErrNoRows):
		response.SendLoggedError(w, r, http.StatusNotFound, "Test database not found")
	case errors.Is(err, errBranchDeleteRetry):
		response.SendLoggedError(w, r, http.StatusServiceUnavailable, err.Error())
	case err != nil:
		response.SendLoggedError(w, r, http.StatusInternalServerError, err.Error())
	default:
		response.SendSuccess(w, "Test database deleted", item)
	}
}
