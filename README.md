# go-web-starter

A production-minded Go web application template: `net/http` routing, server-rendered HTML, structured logging, SQL persistence, background jobs, authentication, and Docker-first deployment. Built as a reusable starter rather than a framework.

## Features (and how they scale)

| Practice | Implementation |
|----------|----------------|
| **Caching** | In-process LRU + TTL (`internal/cache`), optional Redis; note counts cached and invalidated on writes |
| **Job queue** | MySQL/SQLite-backed `jobs` table (`internal/jobs`), worker process with retries and stale-lock recovery |
| **Indexes** | Migrations define list/filter indexes; `make dbcheck` / `cmd/dbcheck` runs `EXPLAIN` plans locally |
| **DB pooling** | `database/sql` pool tuned via env; SQLite pool capped for WAL |
| **Rate limiting** | Per-IP and per-user token buckets (`internal/ratelimit`) on auth and write endpoints |
| **Health checks** | `/healthz` (liveness), `/readyz` (DB ping); binaries support `-healthcheck` for Distroless |
| **Pagination** | Offset + keyset helpers (`internal/pagination`) for large lists |
| **Static assets** | Content-hashed URLs, long-cache immutable headers; HTML is `no-store` |
| **Memory limits** | Compose `mem_limit` (app 256m, worker 128m) aligned with small VPS hosting |
| **Auth security** | Argon2id (19 MiB default), server sessions, CSRF, session rotation, proxy-aware client IP |

## Quick start

### Local binary (SQLite)

```bash
cp .env.example .env
make build
make run          # web server on :8080
make worker       # background jobs (separate terminal)
```

Register at `/register`, then use `/notes`.

### Docker Compose (SQLite volume)

```bash
cp .env.example .env
docker compose up -d --build
```

App listens on `127.0.0.1:8080`. SQLite data is stored in the `sqlite_data` volume at `/data/app.db` inside containers.

### MySQL profile

```bash
docker compose --profile mysql up -d --build
```

Set in `.env`:

```env
DB_DRIVER=mysql
DB_DSN=gostarter:gostarter@tcp(mysql:3306)/gostarter?parseTime=true&loc=UTC
```

### Redis cache profile

```bash
docker compose --profile redis up -d
```

```env
CACHE_DRIVER=redis
CACHE_REDIS_URL=redis://redis:6379/0
```

## Configuration

All settings are environment variables (see `.env.example`). Optional `.env` in the project root is loaded when present and does not override variables already set in the environment.

| Variable | Purpose |
|----------|---------|
| `APP_ENV` / `BASE_URL` | Environment name and public URL |
| `HTTP_ADDR` | Listen address |
| `LOG_LEVEL` / `LOG_FORMAT` | `slog` level and json/text |
| `DB_*` | Driver, DSN, pool sizes |
| `CACHE_*` | Memory or Redis cache |
| `WORKER_*` | Job worker concurrency and polling |
| `SESSION_*` | Session TTL and sliding expiry |
| `PASSWORD_*` | Argon2id and hash concurrency guard |
| `RATE_LIMIT_*` | Global and auth endpoint limits |
| `TRUSTED_PROXY_CIDRS` | When to trust forwarded client IP headers |

## Project layout

```
cmd/server/     HTTP application
cmd/worker/     Job worker
cmd/dbcheck/    Local EXPLAIN helper (dev only)
cmd/seedload/   Load-test user seed (dev only)
internal/       Application code (config, db, web, auth, jobs, …)
migrations/     Embedded SQL migrations (sqlite/, mysql/)
web/            Embedded templates and static assets
loadtest/       k6 scripts
deploy/         Hosting post-deploy script
```

## Database and migrations

Migrations run automatically on server and worker startup. To migrate only:

```bash
./bin/server -migrate
```

Drivers: **SQLite** (`modernc.org/sqlite`, pure Go, WAL) and **MySQL** (`parseTime=true`, UTC storage). Timestamps are stored in UTC and **displayed in Pacific/Port_Moresby (UTC+10, no DST)** via `internal/clock` and embedded `time/tzdata`.

Verify indexes locally:

```bash
make explain   # seeds sample notes in dev DB and prints EXPLAIN plans
```

## Background jobs

Enqueue from the app (e.g. demo “queue test email” on `/notes`). The worker claims jobs with driver-specific locking, retries with backoff, and recovers stale locks. Handlers include `email.send` and `notes.export` stubs.

## Auth and security

- Register / login / logout with server-side sessions (hashed token in DB)
- CSRF on all `POST` forms; Origin/Referer checks on unsafe methods
- Argon2id password hashes with bounded concurrency (503 + `Retry-After` when busy)
- Security headers including HSTS when `APP_ENV=production` and `BASE_URL` is HTTPS

## Testing

```bash
make test
make test-race
make vet
make fmt-check
```

MySQL migration tests run when `TEST_MYSQL_DSN` is set (CI provides MySQL 8.4).

## Load testing

See [loadtest/README.md](loadtest/README.md). Seed a local user first:

```bash
make seed-load
k6 run loadtest/smoke.js
```

Scripts refuse non-local `BASE_URL` hosts unless `ALLOW_REMOTE=1`.

## Deployment

### Docker image

Multi-stage build on `golang:1.26-bookworm`, Distroless runtime, non-root user, `/server` and `/worker` binaries:

```bash
make docker-build
```

Health checks: `/server -healthcheck`, `/worker -healthcheck` (DB ping).

### Hosting post-deploy

`deploy/post-deploy.sh` follows a generic hosting layout:

```bash
chmod +x deploy/post-deploy.sh
SITE_ID=gostarter DOMAIN=example.com ./deploy/post-deploy.sh /path/to/checkout
```

Options: `--startup` (reuse existing image), `--dry-run`. Persists `.env` under `persist/<SITE_ID>/.env` with mode `600`.

For nginx-fronted stacks, see `docker-compose.hosting.yml` (external `hosting` network, no published ports).

## Create a new app from this template

1. Copy or clone the repository.
2. Replace the module path in `go.mod` and all imports (`github.com/Emmanue707/go-web-starter` → your module).
3. Update `APP_NAME`, templates, and migrations as needed.
4. Run `go mod tidy` and your CI checks.

## Author

Emmanuel Kokele