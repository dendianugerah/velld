package connection

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/dendianugerah/velld/internal/common/response"
	"github.com/gorilla/mux"
)

type BackupService interface {
	CleanupS3BackupsForConnection(connectionID string) error
	RenameS3FolderForConnection(connectionID string, oldName string, newName string) error
}

type ConnectionHandler struct {
	service       *ConnectionService
	backupService BackupService
}

func NewConnectionHandler(service *ConnectionService, backupService BackupService) *ConnectionHandler {
	return &ConnectionHandler{
		service:       service,
		backupService: backupService,
	}
}

func (h *ConnectionHandler) ownedConnection(w http.ResponseWriter, r *http.Request, id string) *StoredConnection {
	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendError(w, http.StatusUnauthorized, err.Error())
		return nil
	}
	conn, err := h.service.repo.GetOwnedConnection(id, userID)
	if err != nil {
		sendConnectionError(w, err)
	}
	return conn
}

func sendConnectionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		response.SendError(w, http.StatusNotFound, "Connection not found.")
	case errors.Is(err, errInvalidSelection):
		response.SendError(w, http.StatusBadRequest, err.Error())
	default:
		response.SendError(w, http.StatusInternalServerError, err.Error())
	}
}

func (h *ConnectionHandler) TestConnection(w http.ResponseWriter, r *http.Request) {
	config, err := decodeConnectionRequest(r)
	if err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	isConnected, err := h.service.testConnection(r.Context(), config)
	if err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"isConnected": false,
			"error":       err.Error(),
		})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"isConnected": isConnected,
		"lastSync":    "",
	})
}

func (h *ConnectionHandler) SaveConnection(w http.ResponseWriter, r *http.Request) {
	config, err := decodeConnectionRequest(r)
	if err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	storedConn, err := h.service.saveConnection(r.Context(), config, userID)
	if err != nil {
		response.SendError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(storedConn)
}

func (h *ConnectionHandler) ListConnections(w http.ResponseWriter, r *http.Request) {
	userID, err := common.GetUserIDFromContext(r.Context())
	if err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	connections, err := h.service.ListConnections(userID)
	if err != nil {
		response.SendError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(connections)
}

func (h *ConnectionHandler) GetConnection(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	if id == "" {
		response.SendError(w, http.StatusBadRequest, "connection id is required")
		return
	}

	connection := h.ownedConnection(w, r, id)
	if connection == nil {
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(connection)
}

func (h *ConnectionHandler) UpdateConnection(w http.ResponseWriter, r *http.Request) {
	var config ConnectionConfig
	if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	existingConn := h.ownedConnection(w, r, config.ID)
	if existingConn == nil {
		return
	}

	storedConn, err := h.service.UpdateConnection(r.Context(), config, existingConn)
	if err != nil {
		sendConnectionError(w, err)
		return
	}

	// Rename S3 folder if connection name changed
	if existingConn.Name != config.Name && h.backupService != nil {
		if err := h.backupService.RenameS3FolderForConnection(config.ID, existingConn.Name, config.Name); err != nil {
			fmt.Printf("Warning: Failed to rename S3 folder for connection %s: %v\n", config.ID, err)
			// Continue even if S3 rename fails
		}
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(storedConn)
}

func (h *ConnectionHandler) UpdateConnectionSettings(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	if id == "" {
		response.SendError(w, http.StatusBadRequest, "connection id is required")
		return
	}

	conn := h.ownedConnection(w, r, id)
	if conn == nil {
		return
	}

	var req struct {
		S3CleanupOnRetention *bool `json:"s3_cleanup_on_retention"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	if req.S3CleanupOnRetention != nil {
		if err := h.service.repo.UpdateSettings(conn, *req.S3CleanupOnRetention); err != nil {
			sendConnectionError(w, err)
			return
		}
	}

	response.SendSuccess(w, "Connection settings updated successfully", nil)
}

func (h *ConnectionHandler) DeleteConnection(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	if id == "" {
		response.SendError(w, http.StatusBadRequest, "connection id is required")
		return
	}

	conn := h.ownedConnection(w, r, id)
	if conn == nil {
		return
	}

	// Check if cleanup_s3 query parameter is provided
	cleanupS3 := r.URL.Query().Get("cleanup_s3") == "true"

	// Cleanup S3 backups if requested
	if cleanupS3 && h.backupService != nil {
		if err := h.backupService.CleanupS3BackupsForConnection(id); err != nil {
			fmt.Printf("Warning: Failed to cleanup S3 backups for connection %s: %v\n", id, err)
			// Continue with connection deletion even if S3 cleanup fails
		}
	}

	if err := h.service.repo.DeleteOwned(id, conn.UserID); err != nil {
		sendConnectionError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ConnectionHandler) DiscoverDatabases(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	if id == "" {
		response.SendError(w, http.StatusBadRequest, "connection id is required")
		return
	}

	conn := h.ownedConnection(w, r, id)
	if conn == nil {
		return
	}
	databases, err := h.service.DiscoverDatabases(r.Context(), conn)
	if err != nil {
		response.SendError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"databases": databases,
	})
}

func (h *ConnectionHandler) UpdateSelectedDatabases(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	if id == "" {
		response.SendError(w, http.StatusBadRequest, "connection id is required")
		return
	}

	conn := h.ownedConnection(w, r, id)
	if conn == nil {
		return
	}

	var req struct {
		Databases []string `json:"databases"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil {
		response.SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.service.UpdateSelectedDatabases(conn, req.Databases); err != nil {
		sendConnectionError(w, err)
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Selected databases updated successfully",
	})
}
