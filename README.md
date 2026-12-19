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

The current Compose files publish ports only on localhost. Older Compose files can expose ports 3000 and 8080 on all interfaces; prefix those port mappings with `127.0.0.1:` for local-only access. See [remote access](https://velld.vercel.app/docs/installation#remote-access) before changing `VELLD_BIND_ADDRESS`.

```bash
docker compose -f docker-compose.prebuilt.yml up -d
```

Open [localhost:3000](http://localhost:3000) and sign in with the admin credentials you set.

The prebuilt file uses `VELLD_VERSION=latest` by default (images built from `main`). To pin both images, set `VELLD_VERSION` to a published tag. For unreleased features on `dendi/develop` or to opt in to Docker discovery, see the [installation guide](https://velld.vercel.app/docs/installation).

Using an SSH jump host? [Verify its host key and mount the known_hosts file](https://velld.vercel.app/docs/databases#connect-over-ssh) before testing the connection.

If you configure email notifications, `SMTP_FROM` sets the recipient, not the sender. Velld sends from `SMTP_USER`.

## Contributing and security

- [Contributor guide](CONTRIBUTING.md)
- [Security policy and private vulnerability reporting](SECURITY.md)

## License

[MIT](LICENSE)
