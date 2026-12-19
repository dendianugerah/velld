package settings

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

var errInvalidNotificationDestination = errors.New("invalid notification destination")

const (
	dataAllowedHosts         = "VELLD_DATA_ALLOWED_HOSTS"
	notificationAllowedHosts = "VELLD_NOTIFICATION_ALLOWED_HOSTS"
)

func ValidateDataHost(host string, port int) error {
	if err := validatePort(port); err != nil {
		return err
	}
	return validateOutboundHost(host, dataAllowedHosts)
}

func validatePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("use a port between 1 and 65535")
	}
	return nil
}

func validateOutboundHost(host, policy string) error {
	if !validHostname(host) {
		return fmt.Errorf("use a DNS hostname or IP address")
	}
	if allowed, configured := os.LookupEnv(policy); configured {
		for _, entry := range strings.Split(allowed, ",") {
			if canonicalHost(host) == canonicalHost(strings.TrimSpace(entry)) {
				return nil
			}
		}
		return fmt.Errorf("destination is not allowed by %s", policy)
	}
	return nil
}

func canonicalHost(host string) string {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Unmap().String()
	}
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

func validHostname(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Zone() == ""
	}
	host = strings.TrimSuffix(host, ".")
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func validateStorageEndpoint(endpoint string) error {
	host := endpoint
	if strings.HasPrefix(endpoint, "[") && strings.HasSuffix(endpoint, "]") {
		host = endpoint[1 : len(endpoint)-1]
		if ip, err := netip.ParseAddr(host); err != nil || !ip.Is6() {
			return fmt.Errorf("use a bracketed IPv6 address")
		}
	} else if strings.Contains(endpoint, ":") {
		var portText string
		var err error
		host, portText, err = net.SplitHostPort(endpoint)
		if err != nil {
			return fmt.Errorf("use a hostname with an optional port, without a scheme or path")
		}
		port, err := strconv.Atoi(portText)
		if err != nil || validatePort(port) != nil || strings.HasPrefix(portText, "+") {
			return fmt.Errorf("use a port between 1 and 65535")
		}
	}
	return validateOutboundHost(host, dataAllowedHosts)
}

func validateSMTPDestination(host *string, port *int) error {
	if host != nil && *host != "" {
		if err := validateOutboundHost(*host, notificationAllowedHosts); err != nil {
			return fmt.Errorf("%w: invalid SMTP host: %v", errInvalidNotificationDestination, err)
		}
	}
	if port != nil {
		if err := validatePort(*port); err != nil {
			return fmt.Errorf("%w: invalid SMTP port: %v", errInvalidNotificationDestination, err)
		}
	}
	return nil
}

func ValidateWebhookURL(raw string) error {
	target, err := url.Parse(raw)
	allowHTTP := os.Getenv("VELLD_ALLOW_HTTP_WEBHOOKS") == "true"
	if err != nil || !target.IsAbs() || target.Host == "" || target.User != nil ||
		strings.Contains(raw, "#") || strings.HasSuffix(target.Host, ":") ||
		(target.Scheme != "https" && !(allowHTTP && target.Scheme == "http")) {
		return fmt.Errorf("%w: use an HTTPS URL without credentials or a fragment", errInvalidNotificationDestination)
	}
	if port := target.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || validatePort(n) != nil {
			return fmt.Errorf("%w: use a port between 1 and 65535", errInvalidNotificationDestination)
		}
	}
	if err := validateOutboundHost(target.Hostname(), notificationAllowedHosts); err != nil {
		return fmt.Errorf("%w: %v", errInvalidNotificationDestination, err)
	}
	return nil
}
