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

In `.env`, set `JWT_SECRET` and `ENCRYPTION_KEY` to separate values generated with `openssl rand -hex 32`, and set `ADMIN_USERNAME_CREDENTIAL` and `ADMIN_PASSWORD_CREDENTIAL`.

```bash
docker compose -f docker-compose.prebuilt.yml up -d
```

Open [localhost:3000](http://localhost:3000) and sign in with the admin credentials you set.

These images are built from `main`. For unreleased features on `dendi/develop` or to opt in to Docker discovery, see the [installation guide](https://velld.vercel.app/docs/installation).

## License

[MIT](LICENSE)
