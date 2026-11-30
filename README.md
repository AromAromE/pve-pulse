# PVE-Pulse

Real-time telemetry and command center for a single Proxmox VE node. Go 1.25 + Gin,
built as a learning project in systems engineering: a hand-rolled TTL cache, a tuned
HTTP transport, cache invalidation on writes, API-token auth, and a dead-man's snitch
for a scheduled job.

![CI](https://github.com/AromAromE/pve-pulse/actions/workflows/ci.yml/badge.svg)

Works against any Proxmox VE 8.x node: point it at your host with three environment
variables, or run it with `DEMO_MODE=true` and no Proxmox at all.

## Layout

```
cmd/server/main.go        composition root: config -> deps -> router -> http.Server
internal/config/          env loading + fail-fast validation
internal/cache/           sync.RWMutex TTL cache
internal/proxmox/         API-token client, DTOs, demo mock engine
internal/api/             Gin handlers, routes, auth/CORS middleware, cache-aside
internal/cron/            dead-man's snitch for the Hermes heartbeat
```

Dependencies point one way: `cmd/server → api → proxmox → config`, plus `api → cache`
and `api → cron`. Nothing imports `api`, so the client and cache stay reusable.

## Quick start

```bash
cp .env.example .env      # fill PVE_HOST / PVE_TOKEN, or leave DEMO_MODE=true
go run ./cmd/server
```

No Proxmox needed:

```bash
make demo                 # DEMO_MODE=true go run ./cmd/server
curl -s localhost:8080/healthz
curl -s localhost:8080/api/v1/node/status
```

## Configuration

| Variable | Default | Notes |
|---|---|---|
| `PVE_HOST` | — | required unless `DEMO_MODE=true`, e.g. `https://192.168.1.100:8006` |
| `PVE_NODE` | `pve` | node name used in every Proxmox API path |
| `PVE_TOKEN` | — | required unless demo; `USER@REALM!TOKENID=UUID` |
| `PVE_INSECURE_TLS` | `true` | skip verification of a self-signed Proxmox cert; set `false` to verify |
| `PORT` | `8080` | listen port |
| `CACHE_TTL_SECONDS` | `4` | telemetry cache TTL |
| `DEMO_MODE` | `false` | serve mock telemetry, never contact Proxmox |
| `API_TOKEN` | — | when set, every `/api/v1` route requires `Authorization: Bearer <token>` |
| `CRON_OVERDUE_MINUTES` | `90` | heartbeat older than this = overdue |
| `HERMES_TRIGGER_URL` | — | optional webhook for on-demand runs |

Numeric values that are not positive fall back to their defaults, so a typo cannot
silently disable caching or the overdue alarm.

## API

All data routes live under `/api/v1`. `GET /healthz` is public on purpose so
container healthchecks work without a secret.

| Method | Path | Purpose |
|---|---|---|
| GET | `/healthz` | liveness, demo flag, uptime |
| GET | `/api/v1/node/status` | CPU, RAM, swap, uptime, load average |
| GET | `/api/v1/node/guests` | unified LXC + QEMU list |
| GET | `/api/v1/node/storage` | storage pool usage |
| POST | `/api/v1/node/guests/:type/:vmid/power` | `start` / `stop` / `shutdown` / `reboot` |
| POST | `/api/v1/cron/hermes/ping` | record heartbeat `{status, duration_ms, message}` |
| GET | `/api/v1/cron/hermes` | last run, elapsed, overdue |
| POST | `/api/v1/cron/hermes/trigger` | fire the configured trigger webhook |

Telemetry responses carry `X-Cache: HIT|MISS`. With `API_TOKEN` set, add
`-H "Authorization: Bearer $API_TOKEN"` to every call.

```bash
TOKEN=...   # only if API_TOKEN is configured

curl -H "Authorization: Bearer $TOKEN" localhost:8080/api/v1/node/status

curl -X POST -H "Authorization: Bearer $TOKEN" \
     localhost:8080/api/v1/node/guests/lxc/100/power?action=reboot

curl -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
     -d '{"action":"shutdown"}' localhost:8080/api/v1/node/guests/qemu/200/power
```

A successful power command returns `202 Accepted` with the Proxmox task `UPID` and
purges the guest cache, so the next poll shows the transition instead of stale state.

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
     -d '{"status":"success","duration_ms":1234,"message":"nightly backup ok"}' \
     localhost:8080/api/v1/cron/hermes/ping
```

Before the first heartbeat, `GET /api/v1/cron/hermes` reports `overdue: true` — silence
is treated as failure, not as health. A `failed` heartbeat is still proof of life.

## Docker

```bash
cp .env.example .env      # real values
docker compose up -d --build
docker compose ps
curl -s localhost:8080/healthz
```

Multi-stage build: static binary on `golang:1.25-alpine`, runtime on `alpine:3.22` as
UID 10001, `read_only` rootfs, `no-new-privileges`, capped logs, healthcheck on
`/healthz`.

## Tests and CI

```bash
make test                 # go test ./...
go test -race ./...       # needs cgo + a C compiler
```

`.github/workflows/ci.yml` runs gofmt, `go vet`, build, tests, and the race detector on
every push and pull request. `internal/api/handlers_test.go` drives the real router
(cache body identity, power validation, cache purge, heartbeat validation, auth,
preflight, JSON 404); `internal/cron/cron_test.go` uses an injected clock instead of
sleeping.

## Security notes

- Set `API_TOKEN` before exposing this beyond your LAN. Without it, anyone who can
  reach the port can shut down guests; startup logs a warning.
- `Access-Control-Allow-Origin: *` is acceptable only while requests carry no cookies.
  Revisit when a login is added.
- `PVE_INSECURE_TLS` defaults to `true` for the self-signed certificate Proxmox ships.
  Set it to `false` once you install a trusted certificate.
- The Proxmox API token should be scoped to the minimum role that can read node/guest
  status and issue power actions.
