# Contributing

Use Go 1.25 or newer with a C toolchain for SQLite, Node.js 22, and Bun 1.4.5 (the CI version). Use Bun for JavaScript dependencies and scripts. For Compose, install Docker with Compose v2 and OpenSSL.

## Run a source checkout

Follow [installation](https://velld.vercel.app/docs/installation) to configure a local `.env`. From the repository root, run `bun install --frozen-lockfile` and `bun run dev`, or build the checkout with `docker compose up -d --build`. The prebuilt Compose file pulls published `main` images; it won't include your changes.

## Run the checks

From the repository root:

```bash
bun install --frozen-lockfile
bun run check:web
bun run build:web
```

From `apps/api`:

```bash
go vet ./...
go test ./...
go test -race ./...
go test -v -count=1 -tags integration -run '^TestDocker' ./internal/backup
```

The Docker integration suite starts disposable database containers. Run it with a reachable Docker daemon and access to pull the test images. Put PostgreSQL 16 client tools, the MariaDB client tools, MySQL 8's `mysqlbinlog`, and MongoDB Database Tools (`mongodump` and `mongorestore`) on your `PATH`, as in the [Go CI workflow](.github/workflows/go-test.yml). If running integration tests with your own connection strings, use disposable test databases, not production.

For docs changes, run `bun install --frozen-lockfile` in `docs/web`, then run `bun run check:docs` from the repository root to build the site and check links.

## File an issue

For security issues, follow [SECURITY.md](SECURITY.md) instead. Before posting anything publicly:

- Remove passwords, tokens, SMTP credentials, signing and encryption keys, and complete connection strings.
- Replace private hostnames, URLs, account identifiers, and customer data with placeholders.
- Check logs, screenshots, and attachments. Don't share `.env`, SQLite metadata, or database dumps.
