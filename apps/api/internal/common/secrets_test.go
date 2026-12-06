package common

import (
	"strings"
	"testing"
)

func TestSecretsFromEnv(t *testing.T) {
	for _, tc := range []struct {
		name, key, value string
	}{
		{name: "valid"},
		{"missing JWT", "JWT_SECRET", ""},
		{"weak JWT", "JWT_SECRET", "too-short-signing-value"},
		{"sample JWT", "JWT_SECRET", "your-super-secret-jwt-key-here-use-openssl-rand-hex-32"},
		{"JWT substitution", "JWT_SECRET", "$(secret-command)"},
		{"JWT backticks", "JWT_SECRET", "`private-command`"},
		{"missing encryption key", "ENCRYPTION_KEY", ""},
		{"invalid encryption key", "ENCRYPTION_KEY", strings.Repeat("z", 64)},
		{"encryption substitution", "ENCRYPTION_KEY", "prefix$(secret-command)"},
		{"sample admin name", "ADMIN_USERNAME_CREDENTIAL", "your-super-username-admin"},
		{"sample admin password", "ADMIN_PASSWORD_CREDENTIAL", "your-super-password-admin"},
		{"admin name substitution", "ADMIN_USERNAME_CREDENTIAL", "$(private-admin)"},
		{"admin password substitution", "ADMIN_PASSWORD_CREDENTIAL", "`private-password`"},
		{"bcrypt byte limit", "ADMIN_PASSWORD_CREDENTIAL", strings.Repeat("é", 37)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{
				"JWT_SECRET": strings.Repeat("0123456789abcdef", 2), "ENCRYPTION_KEY": strings.Repeat("ab", 32),
				"ADMIN_USERNAME_CREDENTIAL": "test-admin", "ADMIN_PASSWORD_CREDENTIAL": strings.Repeat("é", 36),
			}
			if tc.key != "" {
				env[tc.key] = tc.value
			}
			got, err := secretsFromEnv(func(key string) string { return env[key] })
			if tc.key == "" {
				if err != nil || got.AdminPasswordCredential != env["ADMIN_PASSWORD_CREDENTIAL"] {
					t.Fatalf("valid configuration rejected: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("expected an error identifying %s", tc.key)
			}
			if tc.value != "" && strings.Contains(err.Error(), tc.value) {
				t.Fatal("validation error leaked the configured value")
			}
		})
	}
}
