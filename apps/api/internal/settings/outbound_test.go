package settings

import "testing"

func TestWebhookDestination(t *testing.T) {
	t.Setenv("VELLD_ALLOW_HTTP_WEBHOOKS", "false")
	t.Setenv(notificationAllowedHosts, "hooks.example.org, 127.0.0.1, ::1")
	for _, tc := range []struct {
		url   string
		valid bool
	}{
		{"https://hooks.example.org/webhook?a=b", true},
		{"https://HOOKS.example.org./webhook", true},
		{"https://[::1]:8443/hooks", true},
		{"https://hooks.example.org:65536/hook", false},
		{"https://hooks.example.org:/hook", false},
		{"https://hooks.example.org/hook#section", false},
		{"https://user:password@hooks.example.org/hook", false},
		{"https://not-allowed.example.org/", false},
		{"http://127.0.0.1:8080/", false},
		{"file:///local/path", false},
		{"//hooks.example.org/hook", false},
	} {
		if err := ValidateWebhookURL(tc.url); (err == nil) != tc.valid {
			t.Errorf("%q: valid=%v, got %v", tc.url, tc.valid, err)
		}
	}
	t.Setenv("VELLD_ALLOW_HTTP_WEBHOOKS", "true")
	if err := ValidateWebhookURL("http://127.0.0.1:8080/"); err != nil {
		t.Fatal(err)
	}
}

func TestDataDestinationPolicy(t *testing.T) {
	t.Setenv(dataAllowedHosts, "db, minio, 10.0.0.2, 2001:db8::1")
	t.Setenv(notificationAllowedHosts, "hooks.example.org")
	for _, host := range []string{"db", "10.0.0.2", "2001:DB8::1"} {
		if err := ValidateDataHost(host, 5432); err != nil {
			t.Errorf("%q: %v", host, err)
		}
	}
	for _, host := range []string{"pg://db", "db:5432", "db/other", "db,another", "hooks.example.org"} {
		if err := ValidateDataHost(host, 5432); err == nil {
			t.Errorf("accepted %q", host)
		}
	}
	if err := ValidateDataHost("db", 0); err == nil {
		t.Error("accepted port 0")
	}
	for _, endpoint := range []string{"minio:9000", "10.0.0.2", "[2001:db8::1]:9000"} {
		if err := validateStorageEndpoint(endpoint); err != nil {
			t.Errorf("%q: %v", endpoint, err)
		}
	}
	for _, endpoint := range []string{"https://minio", "minio/bucket", "minio:-1", "minio:99999", "hooks.example.org"} {
		if err := validateStorageEndpoint(endpoint); err == nil {
			t.Errorf("accepted %q", endpoint)
		}
	}
	host, port := "db", 587
	if err := validateSMTPDestination(&host, &port); err == nil {
		t.Error("allowed data host for notifications")
	}
	t.Setenv(dataAllowedHosts, "")
	if err := ValidateDataHost("db", 5432); err == nil {
		t.Error("empty allowlist did not block configurable host")
	}
}
