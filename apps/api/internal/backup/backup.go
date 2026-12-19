package backup

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/dendianugerah/velld/internal/common/response"
	"github.com/gorilla/mux"
)

type BackupHandler struct {
	backupService *BackupService
}

func NewBackupHandler(bs *BackupService) *BackupHandler {
	return &BackupHandler{backupService: bs}
}

func decodeBackupRequest(w http.ResponseWriter, r *http.Request, dest any) bool {
	if err := json.NewDecoder(r.Body).Decode(dest); err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func sendBackupError(w http.ResponseWriter, err error, notFound string) {
	if err == sql.ErrNoRows && notFound != "" {
		response.SendError(w, http.StatusNotFound, notFound)
		return
	}
	response.SendError(w, http.StatusInternalServerError, err.Error())
}

func (h *BackupHandler) authorizeConnection(w http.ResponseWriter, r *http.Request, id string) bool {
	owner, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendError(w, http.StatusUnauthorized, "Authentication required")
		return false
	}
	if err := h.backupService.checkConnectionOwner(id, owner); err != nil {
		if err == sql.ErrNoRows {
			response.SendError(w, http.StatusNotFound, "Connection not found")
		} else {
			response.SendError(w, http.StatusInternalServerError, "Could not check connection ownership")
		}
		return false
	}
	return true
}

func (h *BackupHandler) CreateBackup(w http.ResponseWriter, r *http.Request) {
	var req BackupRequest
	if !decodeBackupRequest(w, r, &req) || !h.authorizeConnection(w, r, req.ConnectionID) {
		return
	}
	backup, err := h.backupService.createBackup(r.Context(), req.ConnectionID)
	if err != nil {
		response.SendError(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SendSuccess(w, "Backup created successfully", backup)
}

func (h *BackupHandler) GetBackup(w http.ResponseWriter, r *http.Request) {
	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	backups, _, err := h.backupService.GetAllBackupsWithPagination(BackupListOptions{UserID: userID, BackupID: mux.Vars(r)["id"], Limit: 1})
	if err == nil && len(backups) == 0 {
		err = sql.ErrNoRows
	}
	if err != nil {
		sendBackupError(w, err, "Backup not found")
		return
	}

	response.SendSuccess(w, "Backup retrieved successfully", backups[0])
}

func (h *BackupHandler) DeleteBackup(w http.ResponseWriter, r *http.Request) {
	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.backupService.deleteBackup(r.Context(), mux.Vars(r)["id"], userID); err != nil {
		sendBackupError(w, err, "Backup not found")
		return
	}

	response.SendSuccess(w, "Backup deleted successfully", nil)
}

func positiveQueryInt(value string, fallback int) int {
	if n, err := strconv.Atoi(value); err == nil && n > 0 {
		return n
	}
	return fallback
}

func (h *BackupHandler) ListBackups(w http.ResponseWriter, r *http.Request) {
	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	query := r.URL.Query()
	page := positiveQueryInt(query.Get("page"), 1)
	limit := min(positiveQueryInt(query.Get("limit"), 10), 100)
	opts := BackupListOptions{
		UserID:       userID,
		Limit:        limit,
		Offset:       (page - 1) * limit,
		Search:       query.Get("search"),
		Status:       query.Get("status"),
		DatabaseType: query.Get("engine"),
		Verification: query.Get("verification"),
		ConnectionID: query.Get("connection_id"),
	}
	if dateRange := query.Get("date"); dateRange != "" && dateRange != "all" {
		days, ok := map[string]int{"24hours": 1, "7days": 7, "30days": 30}[dateRange]
		if !ok {
			response.SendError(w, http.StatusBadRequest, "Invalid date filter")
			return
		}
		from := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
		opts.DateFrom = &from
	}

	backups, total, err := h.backupService.GetAllBackupsWithPagination(opts)
	if err != nil {
		response.SendError(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SendPaginatedSuccess(w, "Backups retrieved successfully", backups, page, limit, total)
}

func (h *BackupHandler) ScheduleBackup(w http.ResponseWriter, r *http.Request) {
	var req ScheduleBackupRequest
	if !decodeBackupRequest(w, r, &req) {
		return
	}

	if req.ConnectionID == "" {
		response.SendError(w, http.StatusBadRequest, "connection_id is required")
		return
	}
	if req.CronSchedule == "" {
		response.SendError(w, http.StatusBadRequest, "cron_schedule is required")
		return
	}
	if !h.authorizeConnection(w, r, req.ConnectionID) {
		return
	}
	sendScheduleResult(w, h.backupService.ScheduleBackup(&req), "Backup scheduled successfully", "")
}

func (h *BackupHandler) DisableBackupSchedule(w http.ResponseWriter, r *http.Request) {
	connectionID := mux.Vars(r)["connection_id"]
	if !h.authorizeConnection(w, r, connectionID) {
		return
	}
	if err := h.backupService.DisableBackupSchedule(connectionID); err != nil {
		sendBackupError(w, err, "No active schedule found")
		return
	}

	response.SendSuccess(w, "Backup schedule disabled successfully", nil)
}

func (h *BackupHandler) UpdateBackupSchedule(w http.ResponseWriter, r *http.Request) {
	connectionID := mux.Vars(r)["connection_id"]
	var req UpdateScheduleRequest
	if !decodeBackupRequest(w, r, &req) {
		return
	}

	if req.CronSchedule == "" {
		response.SendError(w, http.StatusBadRequest, "cron_schedule is required")
		return
	}
	if !h.authorizeConnection(w, r, connectionID) {
		return
	}
	sendScheduleResult(w, h.backupService.UpdateBackupSchedule(connectionID, &req), "Backup schedule updated successfully", "No active schedule found")
}

func sendScheduleResult(w http.ResponseWriter, err error, success, notFound string) {
	switch err {
	case nil:
		response.SendSuccess(w, success, nil)
	case errInvalidRetention:
		response.SendError(w, http.StatusBadRequest, err.Error())
	default:
		sendBackupError(w, err, notFound)
	}
}

func (h *BackupHandler) DownloadBackup(w http.ResponseWriter, r *http.Request) {
	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	backup, err := h.backupService.backupRepo.getBackup(mux.Vars(r)["id"], &userID)
	if err != nil {
		sendBackupError(w, err, "Backup not found")
		return
	}

	filePath, isTemp, err := h.backupService.ensureBackupFileAvailable(r.Context(), backup, userID)
	if err != nil {
		response.SendError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if isTemp {
		defer removeTemporaryArtifact(filePath)
	}

	file, err := os.Open(filePath)
	if err != nil {
		response.SendError(w, http.StatusInternalServerError, "Failed to open backup file")
		return
	}
	defer file.Close()

	filename := filepath.Base(backup.Path)
	w.Header().Set("Content-Disposition", "attachment; filename="+filename)
	w.Header().Set("Content-Type", "application/octet-stream")

	if _, err := io.Copy(w, file); err != nil {
		response.SendError(w, http.StatusInternalServerError, "Failed to send file")
	}
}

func (h *BackupHandler) RestoreBackup(w http.ResponseWriter, r *http.Request) {
	var req RestoreRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.SendLoggedError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	if req.BackupID == "" {
		response.SendLoggedError(w, r, http.StatusBadRequest, "backup_id is required")
		return
	}

	if req.ConnectionID == "" {
		response.SendLoggedError(w, r, http.StatusBadRequest, "connection_id is required")
		return
	}

	owner, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendLoggedError(w, r, http.StatusUnauthorized, "Authentication required")
		return
	}
	err = h.backupService.restoreOwnedBackup(r.Context(), req.BackupID, req.ConnectionID, owner)
	if err != nil {
		if err == sql.ErrNoRows {
			response.SendLoggedError(w, r, http.StatusNotFound, "Backup or target connection not found")
			return
		}
		response.SendLoggedError(w, r, http.StatusInternalServerError, err.Error())
		return
	}

	response.SendSuccess(w, "Backup restored successfully", nil)
}
