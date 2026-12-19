package common

import (
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Secrets struct {
	JWTSecret               string
	EncryptionKey           string
	AdminUsernameCredential string
	AdminPasswordCredential string
}

func LoadSecrets() (Secrets, error) {
	_ = godotenv.Load("../../.env")
	_ = godotenv.Load(".env")
	return secretsFromEnv(os.Getenv)
}

func secretsFromEnv(getenv func(string) string) (Secrets, error) {
	jwtSecret := strings.TrimSpace(getenv("JWT_SECRET"))
	if err := validateSecret("JWT_SECRET", jwtSecret); err != nil {
		return Secrets{}, err
	}
	if jwtSecret == "your-super-secret-jwt-key-here-use-openssl-rand-hex-32" || len(jwtSecret) < 32 {
		return Secrets{}, fmt.Errorf("JWT_SECRET must be a non-sample secret of at least 32 bytes; generate one with openssl rand -hex 32")
	}

	encryptionKey := strings.TrimSpace(getenv("ENCRYPTION_KEY"))
	if err := validateSecret("ENCRYPTION_KEY", encryptionKey); err != nil {
		return Secrets{}, err
	}
	if err := validateEncryptionKey(encryptionKey); err != nil {
		return Secrets{}, err
	}

	secrets := Secrets{
		JWTSecret:               jwtSecret,
		EncryptionKey:           encryptionKey,
		AdminUsernameCredential: getenv("ADMIN_USERNAME_CREDENTIAL"),
		AdminPasswordCredential: getenv("ADMIN_PASSWORD_CREDENTIAL"),
	}
	return secrets, ValidateAdminCredentials(secrets.AdminUsernameCredential, secrets.AdminPasswordCredential)
}

func ValidateAdminCredentials(username, password string) error {
	if username != "" {
		if err := validateSecret("ADMIN_USERNAME_CREDENTIAL", username); err != nil {
			return err
		}
		if strings.TrimSpace(username) == "your-super-username-admin" {
			return fmt.Errorf("ADMIN_USERNAME_CREDENTIAL must not use the shipped sample")
		}
	}
	if password != "" {
		if err := validateSecret("ADMIN_PASSWORD_CREDENTIAL", password); err != nil {
			return err
		}
		if strings.TrimSpace(password) == "your-super-password-admin" {
			return fmt.Errorf("ADMIN_PASSWORD_CREDENTIAL must not use the shipped sample")
		}
		if len(password) > 72 {
			return fmt.Errorf("ADMIN_PASSWORD_CREDENTIAL must be at most 72 bytes")
		}
	}
	return nil
}

func validateSecret(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required but not set", name)
	}
	if strings.Contains(value, "$(") || strings.ContainsRune(value, '`') {
		return fmt.Errorf("%s must be a value, not a shell command", name)
	}
	return nil
}

func validateEncryptionKey(key string) error {
	key = strings.TrimSpace(key)

	if len(key) != 64 {
		return fmt.Errorf("[ERROR] ENCRYPTION_KEY must be exactly 64 hexadecimal characters (32 bytes), got %d characters.\n"+
			"Generate a valid key with: openssl rand -hex 32", len(key))
	}

	if _, err := hex.DecodeString(key); err != nil {
		return fmt.Errorf("ENCRYPTION_KEY must be hexadecimal; generate one with openssl rand -hex 32")
	}

	return nil
}
