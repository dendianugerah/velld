![Velld dashboard showing connections and recent backups](docs/images/dashboard.png)

# velld

Self-hosted backups for PostgreSQL, MySQL, MariaDB, MongoDB, SQLite, and Cloudflare D1.

[Documentation](https://velld.vercel.app/docs)

## Quick start

With Docker Compose, Git, and OpenSSL:

```bash
git clone https://github.com/dendianugerah/velld.git
cd velld
umask 077
cp -n .env.example .env
```

In `.env`, set `JWT_SECRET` and `ENCRYPTION_KEY` to separate values generated with `openssl rand -hex 32`, and set `ADMIN_USERNAME_CREDENTIAL` and `ADMIN_PASSWORD_CREDENTIAL`. Add `ALLOW_REGISTER=false` so the published images create the admin account and disable public signup.

The shipped port mappings aren't limited to localhost. For local-only access, change them in `docker-compose.prebuilt.yml` to `"127.0.0.1:3000:3000"` for the web app and `"127.0.0.1:8080:8080"` for the API. Use HTTPS for remote access.

```bash
docker compose -f docker-compose.prebuilt.yml up -d
```

Open [localhost:3000](http://localhost:3000) and sign in with the admin credentials you set.

These images are built from `main`. For unreleased features on `dendi/develop` or to opt in to Docker discovery, see the [installation guide](https://velld.vercel.app/docs/installation).

Using an SSH jump host? [Verify its host key and mount the known_hosts file](https://velld.vercel.app/docs/databases#connect-over-ssh) before testing the connection.

If you configure email notifications, `SMTP_FROM` sets the recipient, not the sender. Velld sends from `SMTP_USER`.

## Contributing and security

- [Contributor guide](CONTRIBUTING.md)
- [Security policy and private vulnerability reporting](SECURITY.md)

## License

[MIT](LICENSE)
