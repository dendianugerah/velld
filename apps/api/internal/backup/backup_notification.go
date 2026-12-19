package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/dendianugerah/velld/internal/mail"
	"github.com/dendianugerah/velld/internal/settings"
	"github.com/google/uuid"
)

var notificationSlots = make(chan struct{}, 8)

const (
	notificationBackupFailed       = "backup_failed"
	notificationRestoreCheckFailed = "restore_check_failed"
)

func (s *BackupService) createFailureNotification(connID string, backupErr error) error {
	return s.sendFailureNotification(connID, "", notificationBackupFailed, backupErr)
}

func (s *BackupService) createRestoreCheckFailureNotification(connID, databaseName string, checkErr error) error {
	return s.sendFailureNotification(connID, databaseName, notificationRestoreCheckFailed, checkErr)
}

func (s *BackupService) sendFailureNotification(connID, databaseName, event string, backupErr error) error {

	conn, err := s.connStorage.GetConnection(connID)
	if err != nil {
		log.Printf("Failed to get connection details: %v", err)
		return fmt.Errorf("failed to get connection details: %v", err)
	}

	if conn == nil {
		log.Printf("Connection not found: %s", connID)
		return fmt.Errorf("connection not found: %s", connID)
	}

	if conn.UserID == uuid.Nil {
		log.Printf("Invalid user ID for connection: %s", connID)
		return fmt.Errorf("invalid user ID for connection: %s", connID)
	}

	userSettings, err := s.settingsService.GetUserSettingsInternal(conn.UserID)
	if err != nil {
		log.Printf("Failed to get user settings: %v", err)
		return fmt.Errorf("failed to get user settings: %v", err)
	}

	if userSettings == nil {
		log.Printf("No settings found for user: %s", conn.UserID)
		return fmt.Errorf("no settings found for user: %s", conn.UserID)
	}

	if databaseName == "" {
		databaseName = conn.DatabaseName
	}
	metadata := map[string]interface{}{
		"event":         event,
		"connection_id": connID,
		"database_name": databaseName,
		"database_type": conn.Type,
		"error":         backupErr.Error(),
		"timestamp":     time.Now().Format(time.RFC3339),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	select {
	case notificationSlots <- struct{}{}:
		defer func() { <-notificationSlots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	var webhook, email func(context.Context) error
	if userSettings.NotifyWebhook && userSettings.WebhookURL != nil {
		webhook = func(ctx context.Context) error {
			return sendWebhookNotification(ctx, webhookClient, *userSettings.WebhookURL, metadata)
		}
	}
	if userSettings.NotifyEmail && userSettings.Email != nil {
		email = func(ctx context.Context) error {
			return s.sendEmailNotification(ctx, *userSettings.Email, userSettings, metadata)
		}
	}
	return deliverFailure(ctx, webhook, email)
}

func deliverFailure(ctx context.Context, webhook, email func(context.Context) error) error {
	results := make(chan error, 2)
	count := 0
	for _, send := range []func(context.Context) error{webhook, email} {
		if send != nil {
			count++
			go func() { results <- send(ctx) }()
		}
	}
	var err error
	for range count {
		err = errors.Join(err, <-results)
	}
	return err
}

var webhookClient = &http.Client{
	Timeout:       15 * time.Second,
	CheckRedirect: checkWebhookRedirect,
	Transport: &http.Transport{
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          8,
	},
}

func checkWebhookRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > 3 {
		return errors.New("webhook exceeded three redirect hops")
	}
	if err := settings.ValidateWebhookURL(req.URL.String()); err != nil {
		return err
	}
	if req.Method != http.MethodPost {
		return errors.New("webhook redirect does not preserve POST")
	}
	return nil
}

func sendWebhookNotification(ctx context.Context, client *http.Client, webhookURL string, data map[string]interface{}) error {
	if err := settings.ValidateWebhookURL(webhookURL); err != nil {
		return err
	}
	payload := make(map[string]interface{}, len(data)+1)
	for k, v := range data {
		payload[k] = v
	}
	errorMsg, _ := payload["error"].(string)
	if payload["event"] == notificationRestoreCheckFailed {
		errorMsg = "restore check failed: " + errorMsg
	}
	payload["text"] = fmt.Sprintf("[%s] - %s: %s", payload["timestamp"], payload["database_name"], errorMsg)
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return errors.New("could not build webhook request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			err = requestErr.Err
		}
		return fmt.Errorf("deliver webhook: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func (s *BackupService) sendEmailNotification(ctx context.Context, email string, userSettings *settings.UserSettings, data map[string]interface{}) error {
	if userSettings == nil {
		return fmt.Errorf("settings cannot be nil")
	}

	if userSettings.SMTPHost == nil || userSettings.SMTPUsername == nil ||
		userSettings.SMTPPassword == nil || userSettings.SMTPPort == nil {
		return fmt.Errorf("incomplete SMTP configuration")
	}

	// Check if password is from environment variable (plain text) or database (encrypted)
	password := *userSettings.SMTPPassword

	// If password is configured via env var, it's already plain text
	// Otherwise, it's encrypted in the database and needs to be decrypted
	if userSettings.EnvConfigured == nil || !userSettings.EnvConfigured["smtp_password"] {
		decryptedPassword, err := s.cryptoService.Decrypt(password)
		if err != nil {
			return fmt.Errorf("failed to decrypt SMTP password: %v", err)
		}
		password = decryptedPassword
	}

	smtpConfig := &mail.SMTPConfig{
		Host:     *userSettings.SMTPHost,
		Port:     *userSettings.SMTPPort,
		Username: *userSettings.SMTPUsername,
		Password: password,
	}

	msg := &mail.Message{
		From:    *userSettings.SMTPUsername,
		To:      email,
		Subject: "Velld - Backup Failed",
		Body:    fmt.Sprintf("Backup failed for database '%s'. Error: %v", data["database_name"], data["error"]),
	}
	if data["event"] == notificationRestoreCheckFailed {
		msg.Subject = "Velld - Backup Restore Check Failed"
		msg.Body = fmt.Sprintf("A backup of database '%s' could not be restored into a test database. Error: %v",
			data["database_name"], data["error"])
	}

	return mail.SendEmailContext(ctx, smtpConfig, msg)
}
