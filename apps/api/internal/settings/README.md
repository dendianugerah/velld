# Outbound destinations

These settings are for Velld operators. Normal connection identities, S3 settings, and notification settings remain accessible through authenticated administration routes.

- Database and SSH destinations accept one hostname or IP address and a port. Private addresses and local database servers are supported. For SSH, the database hostname is resolved on the jump host.
- S3-compatible endpoints use a hostname or `host:port`, not a URL. Enable **Use SSL** for HTTPS. HTTP remains available for local S3-compatible services. Cloudflare R2 and D1 use their service endpoints over HTTPS.
- Webhooks require HTTPS. If a trusted local integration only supports HTTP, set `VELLD_ALLOW_HTTP_WEBHOOKS=true` in the API environment. Webhook URLs cannot contain embedded credentials or fragments. SMTP uses a hostname and a separate port.

Optional API environment variables:

| Variable | Scope |
| --- | --- |
| `VELLD_NOTIFICATION_ALLOWED_HOSTS` | Initial webhook destinations and SMTP hosts. |
| `VELLD_DATA_ALLOWED_HOSTS` | Destinations used by database connection tests/discovery, SSH jump hosts and their database destinations, and S3/R2 storage. D1 uses a fixed endpoint. |

Set either variable to a comma-separated list of exact hostnames or IPs (no schemes, ports, or wildcards). Unset it to allow any syntactically valid host in that group; set it to an empty value to deny all configurable hosts in that group. For example, `VELLD_DATA_ALLOWED_HOSTS=postgres,minio,10.0.0.12`. Restart the API after changing these settings.

These are application-level checks on configured destinations, not a firewall. Use network-level egress restrictions where strict destination isolation is required, including DNS changes, redirects, and traffic from backup tools.
