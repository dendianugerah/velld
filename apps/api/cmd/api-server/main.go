package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/dendianugerah/velld/internal"
	"github.com/dendianugerah/velld/internal/auth"
	"github.com/dendianugerah/velld/internal/backup"
	"github.com/dendianugerah/velld/internal/common"
	"github.com/dendianugerah/velld/internal/common/response"
	"github.com/dendianugerah/velld/internal/connection"
	"github.com/dendianugerah/velld/internal/database"
	"github.com/dendianugerah/velld/internal/middleware"
	"github.com/dendianugerah/velld/internal/settings"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	_ "github.com/mattn/go-sqlite3"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	secrets, err := common.LoadSecrets()
	if err != nil {
		return fmt.Errorf("invalid API configuration: %w", err)
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = filepath.Join("data", "velld.db")
	}

	dbDir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		return fmt.Errorf("create database directory: %w", err)
	}

	db, err := database.Init(dbPath)
	if err != nil {
		return fmt.Errorf("initialize metadata database: %w", err)
	}
	defer db.Close()

	connManager := connection.NewConnectionManager()

	authRepo := auth.NewAuthRepository(db)
	authService := auth.NewAuthService(authRepo, secrets.JWTSecret)

	created, err := authService.BootstrapAdmin(secrets.AdminUsernameCredential, secrets.AdminPasswordCredential)
	if err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}
	if created {
		log.Println("Admin user created")
	}

	cryptoService, err := common.NewEncryptionService(secrets.EncryptionKey)
	if err != nil {
		return fmt.Errorf("initialize encryption: %w", err)
	}

	connRepo := connection.NewConnectionRepository(db, cryptoService)
	connService := connection.NewConnectionService(connRepo, connManager)

	authHandler := auth.NewAuthHandler(authService)

	authMiddleware := middleware.NewAuthMiddleware(secrets.JWTSecret)

	r := mux.NewRouter()

	healthHandler := internal.NewHealthHandler(db)
	r.HandleFunc("/health", healthHandler.CheckHealth).Methods("GET", "OPTIONS")

	// Public routes
	api := r.PathPrefix("/api").Subrouter()
	api.HandleFunc("/auth/login", authHandler.Login).Methods("POST", "OPTIONS")

	// Protected routes
	protected := api.PathPrefix("").Subrouter()
	protected.Use(authMiddleware.RequireAuth)
	protected.HandleFunc("/auth/profile", authHandler.GetProfile).Methods("GET", "OPTIONS")

	backupRepo := backup.NewBackupRepository(db)
	settingsRepo := settings.NewSettingsRepository(db)
	settingsService := settings.NewSettingsService(settingsRepo, cryptoService)

	backupService := backup.NewBackupService(
		connRepo,
		"./backups",
		backupRepo,
		settingsService,
		cryptoService,
	)
	if err := backupService.InitializePG18Rehearsals(); err != nil {
		return fmt.Errorf("initialize upgrade checks: %w", err)
	}
	go backupService.ResumeRestoreChecks()
	go backupService.CleanExpiredBackupBranches()

	// Create connHandler after backupService is available
	connHandler := connection.NewConnectionHandler(connService, backupService)
	var adminID uuid.UUID
	if secrets.AdminUsernameCredential != "" {
		if admin, err := authRepo.GetUserByUsername(secrets.AdminUsernameCredential); err == nil {
			adminID = admin.ID
		}
	}
	dockerHandler := connection.NewDockerDiscoveryHandler(connRepo, adminID, func(id string) error {
		return backupService.ScheduleBackup(&backup.ScheduleBackupRequest{
			ConnectionID: id, CronSchedule: "0 0 0 * * *", RetentionDays: 30,
		})
	})

	protected.HandleFunc("/connections/test", connHandler.TestConnection).Methods("POST", "OPTIONS")
	protected.HandleFunc("/connections/docker", dockerHandler.List).Methods("GET", "OPTIONS")
	protected.HandleFunc("/connections/docker/{id}/test", dockerHandler.Test).Methods("POST", "OPTIONS")
	protected.HandleFunc("/connections/docker/{id}", dockerHandler.Import).Methods("POST", "OPTIONS")
	protected.HandleFunc("/connections/{id}/discover", connHandler.DiscoverDatabases).Methods("GET", "OPTIONS")
	protected.HandleFunc("/connections/{id}/databases", connHandler.UpdateSelectedDatabases).Methods("PUT", "OPTIONS")
	protected.HandleFunc("/connections/{id}/settings", connHandler.UpdateConnectionSettings).Methods("POST", "OPTIONS")
	protected.HandleFunc("/connections/{id}", connHandler.GetConnection).Methods("GET", "OPTIONS")
	protected.HandleFunc("/connections/{id}", connHandler.DeleteConnection).Methods("DELETE", "OPTIONS")
	protected.HandleFunc("/connections", connHandler.SaveConnection).Methods("POST", "OPTIONS")
	protected.HandleFunc("/connections", connHandler.ListConnections).Methods("GET", "OPTIONS")
	protected.HandleFunc("/connections", connHandler.UpdateConnection).Methods("PUT", "OPTIONS")

	backupHandler := backup.NewBackupHandler(backupService)

	protected.HandleFunc("/connections/{id}/pitr", backupHandler.PointInTimeRecovery).Methods("GET", "POST", "DELETE", "OPTIONS")
	protected.HandleFunc("/backups/schedule", backupHandler.ScheduleBackup).Methods("POST", "OPTIONS")
	protected.HandleFunc("/backups", backupHandler.CreateBackup).Methods("POST", "OPTIONS")
	protected.HandleFunc("/backups", backupHandler.ListBackups).Methods("GET", "OPTIONS")
	protected.HandleFunc("/backups/{id}", backupHandler.GetBackup).Methods("GET", "OPTIONS")
	protected.HandleFunc("/backups/{id}", backupHandler.DeleteBackup).Methods("DELETE", "OPTIONS")
	protected.HandleFunc("/backups/{id}/download", backupHandler.DownloadBackup).Methods("GET", "OPTIONS")
	protected.HandleFunc("/backups/{id}/branch", backupHandler.CreateBackupBranch).Methods("POST", "OPTIONS")
	protected.HandleFunc("/test-databases", backupHandler.ListTestDatabases).Methods("GET", "OPTIONS")
	protected.HandleFunc("/test-databases/{id}", backupHandler.DeleteTestDatabase).Methods("DELETE", "OPTIONS")
	protected.HandleFunc("/backups/{id}/pg18-rehearsal", backupHandler.PG18Rehearsal).Methods("GET", "POST", "OPTIONS")
	protected.HandleFunc("/backups/{id}/schema-diff", backupHandler.SchemaDiff).Methods("POST", "OPTIONS")
	protected.HandleFunc("/connections/{id}/upgrade", backupHandler.GetUpgradeInfo).Methods("GET", "OPTIONS")
	protected.HandleFunc("/connections/{id}/upgrade", backupHandler.UpgradeConnection).Methods("POST", "OPTIONS")
	protected.HandleFunc("/backups/restore", backupHandler.RestoreBackup).Methods("POST", "OPTIONS")
	protected.HandleFunc("/backups/{connection_id}/schedule/disable", backupHandler.DisableBackupSchedule).Methods("POST", "OPTIONS")
	protected.HandleFunc("/backups/{connection_id}/schedule", backupHandler.UpdateBackupSchedule).Methods("PUT", "OPTIONS")

	settingsHandler := settings.NewSettingsHandler(settingsService)

	protected.HandleFunc("/settings", settingsHandler.GetSettings).Methods("GET", "OPTIONS")
	protected.HandleFunc("/settings", settingsHandler.UpdateSettings).Methods("PUT", "OPTIONS")
	protected.HandleFunc("/settings/storage/test", settingsHandler.TestStorage).Methods("POST", "OPTIONS")

	server := newHTTPServer(response.LogRequests(middleware.CORS(r)))
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", server.Addr, err)
	}
	log.Printf("Server starting on %s", server.Addr)
	return serveHTTP(ctx, server, listener)
}

func newHTTPServer(handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":8080",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
		// No WriteTimeout: backup downloads stream without a fixed deadline.
	}
}

func serveHTTP(ctx context.Context, server *http.Server, listener net.Listener) error {
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return fmt.Errorf("shut down HTTP server: %w", err)
		}
		if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
	}
	return nil
}
