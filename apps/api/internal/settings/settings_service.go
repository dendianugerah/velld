package settings

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/google/uuid"
)

type SettingsService struct {
	repo          *SettingsRepository
	cryptoService *common.EncryptionService
}

func NewSettingsService(repo *SettingsRepository, crypto *common.EncryptionService) *SettingsService {
	return &SettingsService{
		repo:          repo,
		cryptoService: crypto,
	}
}

func (s *SettingsService) GetUserSettings(userID uuid.UUID) (*UserSettings, error) {
	settings, err := s.repo.GetUserSettings(userID)
	if err != nil {
		return nil, err
	}

	// Apply environment variable overrides (env vars take precedence and are read-only in UI)
	s.applyDefaults(settings)

	// Remove sensitive data before returning
	settings.SMTPPassword = nil
	settings.S3SecretKey = nil
	return settings, nil
}

func (s *SettingsService) GetUserSettingsInternal(userID uuid.UUID) (*UserSettings, error) {
	settings, err := s.repo.GetUserSettings(userID)
	if err != nil {
		return nil, err
	}

	s.applyDefaults(settings)

	if settings.NotifyWebhook {
		if settings.WebhookURL == nil || *settings.WebhookURL == "" {
			settings.NotifyWebhook = false
		} else if err := ValidateWebhookURL(*settings.WebhookURL); err != nil {
			log.Printf("Webhook notification disabled for this operation: %v", err)
			settings.NotifyWebhook = false
		}
	}
	if settings.NotifyEmail {
		if err := validateSMTPDestination(settings.SMTPHost, settings.SMTPPort); err != nil {
			log.Printf("Email notification disabled for this operation: %v", err)
			settings.NotifyEmail = false
		}
	}

	return settings, nil
}

func (s *SettingsService) applyDefaults(settings *UserSettings) {
	settings.EnvConfigured = make(map[string]bool)

	if smtpHost := os.Getenv("SMTP_HOST"); smtpHost != "" {
		settings.SMTPHost = &smtpHost
		settings.EnvConfigured["smtp_host"] = true
	}

	if smtpPortStr := os.Getenv("SMTP_PORT"); smtpPortStr != "" {
		if port, err := strconv.Atoi(smtpPortStr); err == nil {
			settings.SMTPPort = &port
			settings.EnvConfigured["smtp_port"] = true
		}
	}

	if smtpUser := os.Getenv("SMTP_USER"); smtpUser != "" {
		settings.SMTPUsername = &smtpUser
		settings.EnvConfigured["smtp_username"] = true
	}

	if smtpPass := os.Getenv("SMTP_PASSWORD"); smtpPass != "" {
		settings.SMTPPassword = &smtpPass
		settings.EnvConfigured["smtp_password"] = true
	}

	if smtpFrom := os.Getenv("SMTP_FROM"); smtpFrom != "" {
		settings.Email = &smtpFrom
		settings.EnvConfigured["email"] = true
	}
}

func (s *SettingsService) UpdateUserSettings(userID uuid.UUID, req *UpdateSettingsRequest) (*UserSettings, error) {
	settings, err := s.repo.GetUserSettings(userID)
	if err != nil {
		return nil, err
	}

	envSMTPHost := os.Getenv("SMTP_HOST") != ""
	envSMTPPort := os.Getenv("SMTP_PORT") != ""
	envSMTPUser := os.Getenv("SMTP_USER") != ""
	envSMTPPass := os.Getenv("SMTP_PASSWORD") != ""
	envSMTPFrom := os.Getenv("SMTP_FROM") != ""

	if req.NotifyEmail != nil {
		settings.NotifyEmail = *req.NotifyEmail
	}
	if req.NotifyWebhook != nil {
		settings.NotifyWebhook = *req.NotifyWebhook
	}
	if req.WebhookURL != nil {
		settings.WebhookURL = req.WebhookURL
	}
	if req.WebhookURL != nil && *req.WebhookURL != "" {
		if err := ValidateWebhookURL(*req.WebhookURL); err != nil {
			return nil, err
		}
	}
	if req.Email != nil && !envSMTPFrom {
		settings.Email = req.Email
	}
	if req.SMTPHost != nil && !envSMTPHost {
		settings.SMTPHost = req.SMTPHost
	}
	if req.SMTPPort != nil && !envSMTPPort {
		settings.SMTPPort = req.SMTPPort
	}
	if req.SMTPHost != nil || req.SMTPPort != nil {
		effective := *settings
		s.applyDefaults(&effective)
		if err := validateSMTPDestination(effective.SMTPHost, effective.SMTPPort); err != nil {
			return nil, err
		}
	}
	if req.SMTPUsername != nil && !envSMTPUser {
		settings.SMTPUsername = req.SMTPUsername
	}
	if req.SMTPPassword != nil && !envSMTPPass {
		// Encrypt SMTP password before storing
		encryptedPass, err := s.cryptoService.Encrypt(*req.SMTPPassword)
		if err != nil {
			return nil, err
		}
		settings.SMTPPassword = &encryptedPass
	}

	if err := s.applyStorageSettings(settings, req); err != nil {
		return nil, err
	}

	if err := s.repo.UpdateUserSettings(settings); err != nil {
		return nil, err
	}

	// Remove sensitive data before returning
	settings.SMTPPassword = nil
	settings.S3SecretKey = nil
	return settings, nil
}

func (s *SettingsService) applyStorageSettings(settings *UserSettings, req *UpdateSettingsRequest) error {
	if req.S3Enabled != nil {
		settings.S3Enabled = *req.S3Enabled
	}
	if req.S3Provider != nil {
		if *req.S3Provider != "s3" && *req.S3Provider != "r2" {
			return fmt.Errorf("%w: choose S3 or Cloudflare R2", errInvalidStorageSettings)
		}
		settings.S3Provider = *req.S3Provider
	}
	if req.R2AccountID != nil {
		accountID := strings.TrimSpace(*req.R2AccountID)
		settings.R2AccountID = &accountID
	}
	if (req.S3Provider != nil || req.R2AccountID != nil) && settings.S3Provider == "r2" &&
		(settings.R2AccountID == nil || !r2AccountIDPattern.MatchString(*settings.R2AccountID)) {
		return fmt.Errorf("%w: enter a 32-character hexadecimal Cloudflare account ID", errInvalidStorageSettings)
	}
	if req.S3Endpoint != nil {
		if *req.S3Endpoint != "" && settings.S3Provider != "r2" {
			if err := validateStorageEndpoint(*req.S3Endpoint); err != nil {
				return fmt.Errorf("%w: invalid S3 endpoint: %v", errInvalidStorageSettings, err)
			}
		}
		settings.S3Endpoint = req.S3Endpoint
	}
	if req.S3Region != nil {
		settings.S3Region = req.S3Region
	}
	if req.S3Bucket != nil {
		settings.S3Bucket = req.S3Bucket
	}
	if req.S3AccessKey != nil {
		settings.S3AccessKey = req.S3AccessKey
	}
	if req.S3SecretKey != nil {
		// Encrypt S3 secret key before storing
		encryptedKey, err := s.cryptoService.Encrypt(*req.S3SecretKey)
		if err != nil {
			return err
		}
		settings.S3SecretKey = &encryptedKey
	}
	if req.S3UseSSL != nil {
		settings.S3UseSSL = *req.S3UseSSL
	}
	if req.S3PathPrefix != nil {
		settings.S3PathPrefix = req.S3PathPrefix
	}
	if req.S3PurgeLocal != nil {
		settings.S3PurgeLocal = *req.S3PurgeLocal
	}

	return nil
}
