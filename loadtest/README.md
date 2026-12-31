# Load tests (k6)

Run these **only against a local stack** (default `http://127.0.0.1:8080`). The helpers refuse public hosts unless you set `ALLOW_REMOTE=1` (not recommended).

## Prepare

1. Seed a load-test user (local/dev only):

```bash
go run ./cmd/seedload
# optional: LOADTEST_EMAIL=... LOADTEST_PASSWORD=... go run ./cmd/seedload
```

2. Install [k6](https://k6.io/docs/get-started/installation/).

### Stack for smoke (default rate limits)

```bash
make run
# or: docker compose up -d --build
```

Smoke uses three VUs and one login each, staggered to stay within production-style limits.

### Stack for ramp (raised limits)

k6 sends traffic from **one source IP**, so every VU shares the same per-IP login and write rate limits. To measure app throughput instead of the limiter, start Compose with the load-test override (production `docker-compose.yml` is unchanged):

```bash
docker compose -f docker-compose.yml -f docker-compose.loadtest.yml up -d --build
go run ./cmd/seedload
```

Or: `make loadtest-up` (same compose files, then seed).

## Smoke

```bash
k6 run loadtest/smoke.js
# or: make loadtest-smoke
```

Checks `/healthz`, home (HTML `Cache-Control: no-store`), hashed CSS/JS from the home page (`immutable` and `max-age`), and the login page plus one login per VU on the first iteration. The session `sid` is stored per VU in script state (k6’s cookie jar is not reused across iterations; module-level maps are keyed by `__VU`) and sent on authenticated requests. Notes list requests use `redirects: 0` and must return the authenticated notes page, not `/login`.

## Ramp

```bash
k6 run loadtest/ramp.js
# or: make loadtest-ramp
```

Use with `docker-compose.loadtest.yml` as above. Stages up to 100 VUs. Each VU retries login about every 5s until it succeeds (`login established` check). Authenticated VUs mix note list reads (`redirects: 0`), note creates (CSRF from the form; expects 302/303/200), and home reads. A 303 on `GET /notes` clears the VU session so login can be retried.

## Thresholds

- `http_req_failed` &lt; 1%
- `checks` &gt; 99%
- Smoke: `p(95)` &lt; 800ms
- Ramp: `p(95)` &lt; 1500ms

Tune stages in `ramp.js` for your machine. The app image is capped at 256 MiB in Compose to mirror small VPS hosting.