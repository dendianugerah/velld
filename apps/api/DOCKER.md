# Velld API images

The root Compose file builds `apps/api/Dockerfile`. All API variants support SQLite and Cloudflare D1 without external database tools. For PostgreSQL, MySQL/MariaDB, and MongoDB, pick an image that bundles the matching clients.

## Image support matrix

| Dockerfile | PostgreSQL | MySQL / MariaDB | MongoDB | Distribution |
| --- | --- | --- | --- | --- |
| `Dockerfile` | PostgreSQL 18 clients | Alpine MariaDB clients + MySQL 8.0 `mysqlbinlog` | MongoDB Database Tools 100.20.1 | `ghcr.io/dendianugerah/velld/api`: Linux amd64 and arm64 |
| `Dockerfile.postgres` | PostgreSQL 18 clients | — | — | Source build only; amd64 smoke test in CI |
| `Dockerfile.mysql` | — | Alpine MariaDB clients + MySQL 8.0 `mysqlbinlog` | — | Source build only; amd64 smoke test in CI |
| `Dockerfile.mongo` | — | — | MongoDB Database Tools 100.20.1 | Source build only; amd64 smoke test in CI |

- PostgreSQL tools (`pg_dump`, `pg_restore`, `psql`, `pg_basebackup`) come from Alpine's `postgresql18-client` package. MariaDB tools (`mariadb`, `mariadb-dump` and their MySQL-named aliases) come from Alpine's `mariadb-client` package (11.8 at the time of writing). Alpine package patch versions can change with rebuilds.
- `mysqlbinlog` comes from Ubuntu 22.04's `mysql-server-core-8.0` package. `mongodump` and `mongorestore` come from the pinned `mongo:8.0.38` image; the tools have their own version, independent of the server.

The [release workflow](../../.github/workflows/docker-publish.yml) publishes the full API and the web image to GHCR. Prebuilt Compose uses the same `VELLD_VERSION` tag for both: `latest` tracks the default branch (`main`), and release tags use the version without the leading `v` (with major/minor aliases where generated). Published builds also get branch tags where applicable and a `sha-<short-commit>` tag. Pull requests build without pushing. The three engine-specific variants are built and smoke-tested in CI, but are not published to GHCR.

Build from this directory:

```bash
docker build -t velld-api .
docker build -f Dockerfile.postgres -t velld-api-postgres .
```

To change the source-build Compose image, set `services.api.build.dockerfile` in the root `docker-compose.yml`. The prebuilt Compose file pulls GHCR images instead.

Database-specific images only bundle the listed clients. Use the full image for mixed engines. Velld's MySQL commands use MariaDB client flags; Oracle MySQL clients are not a drop-in replacement.

## Runtime

Configure required secrets and admin credentials using the [root setup guide](../../README.md#quick-start). Keep SQLite (`/app/data`) and backups (`/app/backups`) in persistent volumes.

The optional root `docker-compose.discovery.yml` mounts `/var/run/docker.sock` and adds the host gateway. It enables discovery, native-engine restore checks, and disposable recovery containers. The API talks to the Docker Engine API, not a Docker CLI. Socket access grants control of the host's Docker daemon.

## Tests

From this directory, with the Go version in `go.mod` and a C compiler:

```bash
go vet ./...
go test ./...
```

Integration tests also require Docker, PostgreSQL 14–16 client tools, MariaDB's `mysqldump`/`mysql`, and `mongodump`/`mongorestore`:

```bash
go test -v -count=1 -tags integration -run '^TestDocker' ./internal/backup
```

The suite starts and removes disposable containers on Docker-assigned loopback ports. It fails if Docker or required clients are unavailable.
