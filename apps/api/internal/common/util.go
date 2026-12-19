package common

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func ParseTime(timeStr string) (time.Time, error) {
	formats := []string{
		time.RFC3339,                // "2006-01-02T15:04:05Z07:00"
		"2006-01-02 15:04:05-07:00", // SQLite format with timezone
		"2006-01-02 15:04:05+07:00", // SQLite format with timezone
		"2006-01-02 15:04:05",       // SQLite format without timezone
	}

	var lastErr error
	for _, format := range formats {
		t, err := time.Parse(format, timeStr)
		if err == nil {
			return t, nil
		}
		lastErr = err
	}
	return time.Time{}, fmt.Errorf("could not parse time '%s': %v", timeStr, lastErr)
}

type AuthClaims struct {
	jwt.RegisteredClaims
	UserID   uuid.UUID `json:"user_id"`
	Username string    `json:"username"`
}

type authClaimsKey struct{}

func WithAuthClaims(ctx context.Context, claims *AuthClaims) context.Context {
	return context.WithValue(ctx, authClaimsKey{}, claims)
}

func GetAuthClaims(ctx context.Context) (*AuthClaims, bool) {
	claims, ok := ctx.Value(authClaimsKey{}).(*AuthClaims)
	return claims, ok && claims != nil
}

func GetUserIDFromContext(ctx context.Context) (uuid.UUID, error) {
	if claims, ok := GetAuthClaims(ctx); ok && claims.UserID != uuid.Nil {
		return claims.UserID, nil
	}

	if claims, ok := ctx.Value("user").(jwt.MapClaims); ok {
		if id, ok := claims["user_id"].(string); ok {
			if userID, err := uuid.Parse(id); err == nil && userID != uuid.Nil {
				return userID, nil
			}
		}
	}
	return uuid.Nil, fmt.Errorf("invalid user ID")
}

var CommonBinaryPaths = map[string][]string{
	"windows": {
		"C:\\Program Files\\PostgreSQL\\*\\bin",
		"C:\\Program Files\\MySQL\\*\\bin",
		"C:\\Program Files\\MariaDB*\\bin",
		"C:\\Program Files\\MongoDB\\*\\bin",
	},
	"linux": {
		"/usr/bin",
		"/usr/local/bin",
		"/opt/postgresql*/bin",
		"/opt/mysql*/bin",
	},
	"darwin": {
		"/opt/homebrew/bin",
		"/usr/local/bin",
		"/opt/homebrew/opt/postgresql@*/bin",
		"/opt/homebrew/opt/mysql@*/bin",
	},
}

func FindBinaryPath(dbType, toolName string) string {
	execName := GetPlatformExecutableName(toolName)

	// 1. Try user-defined path if provided
	// if userPath != nil && *userPath != "" {
	// 	toolPath := filepath.Join(*userPath, execName)
	// 	if _, err := os.Stat(toolPath); err == nil {
	// 		return *userPath
	// 	}
	// }

	// 2. Search common installation paths with wildcard support
	if paths, ok := CommonBinaryPaths[runtime.GOOS]; ok {
		for _, pathPattern := range paths {
			matches, _ := filepath.Glob(pathPattern)
			for _, path := range matches {
				toolPath := filepath.Join(path, execName)
				if _, err := os.Stat(toolPath); err == nil {
					return path
				}
			}
		}
	}

	// 3. Try PATH environment as last resort
	if path, err := exec.LookPath(execName); err == nil {
		return filepath.Dir(path)
	}

	return ""
}

func GetPlatformExecutableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func SanitizeConnectionName(name string) string {
	name = strings.ToLower(name)

	re := regexp.MustCompile(`[^a-z0-9]+`)
	sanitized := re.ReplaceAllString(name, "_")

	sanitized = strings.Trim(sanitized, "_")

	if len(sanitized) > 200 {
		sanitized = sanitized[:200]
		sanitized = strings.TrimRight(sanitized, "_")
	}

	if sanitized == "" {
		sanitized = "backup"
	}

	return sanitized
}
