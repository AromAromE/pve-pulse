# PVE-Pulse

![Dashboard](docs/dashboard.png)

A small Go service with a React dashboard that shows what my Proxmox VE box is doing and
lets me start or stop containers from a browser.

I built it to learn Go properly. Not another CRUD API: this one has a hand-written TTL
cache, a dead-man's switch for a cron job, bearer auth, a multi-stage Docker build, and
the dashboard compiled into the same binary as the API.

It runs on a single LXC container on my homelab. No nginx, no second container, no
database.

## What it does

- **Node telemetry**: CPU, memory, swap, uptime, load average.
- **Guests**: one list that merges LXC containers and QEMU VMs, with start / stop /
  shutdown / reboot.
- **Storage**: pool usage, including the 1 TB HDD that is always almost full.
- **Hermes heartbeat**: a dead-man's switch for my scheduled backup job. If the job stops
  checking in, the dashboard says so instead of pretending everything is fine.
- **Demo mode**: realistic fake data when there is no Proxmox to talk to, so the UI can
  be developed on a laptop.

## How it fits together

```
browser
   │  HTTP (same origin, no CORS in production)
   ▼
┌──────────────────────────────────────────────┐
│ pve-pulse (single static binary, :8080)      │
│                                              │
│  /            → embedded React build         │
│  /api/v1/*    → handlers → cache → client    │
│  /healthz     → public, for the healthcheck  │
└──────────────────────────────────────────────┘
   │ HTTPS + API token
   ▼
Proxmox VE :8006
```

The browser never talks to Proxmox directly. It talks to the Go service, which talks to
`pveproxy` with an API token. A 4 second cache sits in between so five open tabs do not
turn into five times the upstream requests.

## The parts worth explaining

**Cache aside, with invalidation.** Every telemetry route goes through one generic helper:
look in RAM, call Proxmox on a miss, store only successful results. When you send a power
command, the guest cache entry is deleted immediately. Waiting for the TTL would mean the
dashboard shows `running` for four seconds after you clicked stop.

**A client that fails soft, and says so.** The Proxmox client has an 8 second timeout,
connection pooling, and `InsecureSkipVerify` enabled by default for the self-signed
certificate. If Proxmox is unreachable, it logs a warning and returns fallback data
instead of taking the dashboard down. That is only defensible because the payload carries
`degraded: true` and a `stale_reason`, and the dashboard shows an amber banner. A
monitoring tool that silently serves fabricated numbers is worse than one that shows an
error.

**One token, not a user system.** `API_TOKEN` is compared in constant time and required on
every `/api/v1` route. `/healthz` stays public so Docker can check it. Everyone shares the
same token, so there is no per-user identity and no way to revoke one person without
changing it for everyone. Fine for a homelab, not fine for a team.

**Silence counts as failure.** The Hermes tracker treats "never pinged" as overdue from the
first call. If the cron job never starts, the dashboard alarms. A `failed` run still counts
as proof of life, because the job did run and did report a result.

**One artifact.** Vite builds the dashboard into `internal/webui/dist`, and a `-tags
embedui` build compiles it into the binary with `embed.FS`. A plain `go build` without Node
installed still works and serves a placeholder page, which keeps tests and CI fast.

## Quick start

Requirements: Go 1.25+, Node 22 if you want the dashboard, Docker if you want the container.

Demo mode needs no Proxmox:

```bash
git clone https://github.com/AromAromE/pve-pulse.git
cd pve-pulse
make demo
```

The first `make demo` installs the web dependencies and builds the dashboard, so it takes
a minute. Then open http://localhost:8080. `make demo` forces `DEMO_MODE=true`; if your
`.env` has an `API_TOKEN`, the page will ask for it before showing data.

No `make` (common on Windows)? Two commands do the same thing:

```bash
cd web && npm ci && npm run build
cd .. && DEMO_MODE=true go run -tags embedui ./cmd/server
```

Without Node or Docker:

```bash
go run ./cmd/server        # API only, "/" shows a placeholder
```

With Docker:

```bash
cp .env.example .env
# fill in PVE_HOST, PVE_NODE, PVE_TOKEN
docker compose up -d --build
```

## Configuration

| Variable | Default | Notes |
|---|---|---|
| `PVE_HOST` | none | Required unless `DEMO_MODE=true`, e.g. `https://192.168.1.100:8006` |
| `PVE_NODE` | `pve` | Node name used in every Proxmox path |
| `PVE_TOKEN` | none | Required unless demo. Format: `USER@REALM!TOKENID=UUID` |
| `PVE_INSECURE_TLS` | `true` | Skips certificate verification. Turn it off when you have a real cert |
| `PORT` | `8080` | Listen port |
| `CACHE_TTL_SECONDS` | `4` | Telemetry cache TTL |
| `DEMO_MODE` | `false` | Serve mock data, never contact Proxmox |
| `API_TOKEN` | none | When set, `/api/v1` requires `Authorization: Bearer <token>` |
| `CRON_OVERDUE_MINUTES` | `90` | Heartbeat older than this is overdue |
| `HERMES_TRIGGER_URL` | none | Optional webhook for the "trigger now" button |

Numbers that are zero or negative fall back to their defaults. A typo in
`CACHE_TTL_SECONDS` should not silently disable caching.

## API

Everything except `/healthz` lives under `/api/v1`.

| Method | Path | What it does |
|---|---|---|
| GET | `/healthz` | Liveness, demo flag, uptime |
| GET | `/api/v1/node/status` | CPU, memory, swap, uptime, load |
| GET | `/api/v1/node/guests` | LXC and QEMU guests, merged |
| GET | `/api/v1/node/storage` | Storage pools |
| POST | `/api/v1/node/guests/:type/:vmid/power` | `start`, `stop`, `shutdown`, `reboot` |
| POST | `/api/v1/cron/hermes/ping` | Record a heartbeat |
| GET | `/api/v1/cron/hermes` | Last run, elapsed, overdue |
| POST | `/api/v1/cron/hermes/trigger` | Call the configured webhook |

Telemetry responses include `X-Cache: HIT` or `MISS`. If the header always says `HIT` but
the CPU number never changes, the cache is working and the mock is not.

They also include `degraded` and, when true, a `stale_reason`. `degraded: true` means the
values did not come from Proxmox: the upstream call failed and the client fell back to
fallback data so the dashboard would not go blank. `DEMO_MODE=true` is different, that is
an intentional simulation and does not set `degraded`.

```bash
TOKEN=...

# Read
curl -H "Authorization: Bearer $TOKEN" localhost:8080/api/v1/node/status

# Start a container
curl -X POST -H "Authorization: Bearer $TOKEN" \
  "localhost:8080/api/v1/node/guests/lxc/100/power?action=start"

# Report a cron run
curl -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"status":"success","duration_ms":1234,"message":"nightly backup ok"}' \
  localhost:8080/api/v1/cron/hermes/ping
```

Power commands return `202` with the Proxmox task `UPID`. `202` is not politeness: the
guest has not changed state yet, Proxmox only queued the task. The dashboard shows a
pending state and waits for the next poll instead of flipping the row optimistically.

## Dashboard development

```bash
# terminal 1
DEMO_MODE=true go run ./cmd/server

# terminal 2
cd web
npm install
npm run dev     # http://localhost:5173, proxies /api and /healthz
```

The dev server proxies to the Go server, so development is same-origin. In the browser,
the token is kept in `sessionStorage` and can be pasted through the Token button. A `401`
opens that dialog automatically. Nothing is baked into the bundle.

Polling runs at 4s for status, 5s for guests, 15s for storage, 10s for cron. The status
interval matches the backend cache TTL on purpose; polling faster just reads the same
cached entry.

```bash
cd web && npm run build     # typecheck + build into internal/webui/dist
```

## Tests and CI

```bash
go test ./...
go test -race ./...    # needs cgo and a C compiler
```

`internal/api/handlers_test.go` runs the real router: cache hit/miss body identity, power
validation, cache purge after a power command, auth, preflight, SPA fallback, JSON errors.
`internal/cron/cron_test.go` uses an injected clock instead of sleeping.

CI runs gofmt, `go vet`, builds the dashboard, builds with `-tags embedui`, runs tests, and
runs the race detector on Ubuntu.

## Things it does not do yet

- **One node.** Multi-node clusters would need per-node caching and partial failure
  handling. Not worth it for a single host.
- **One shared token.** No users, roles, or per-device revocation.
- **No history.** The sparklines are built from the last 60 polls in the browser. Restart
  the tab and the graph starts over. There is no time-series database.
- **Power commands do not wait.** The API returns a UPID and moves on. Task polling is not
  implemented, so a failed shutdown looks the same as a slow one until the next poll.
- **No metrics endpoint.** `/metrics` for Prometheus is on the list.
- **Energy estimation is a backlog item.** Proxmox does not expose power draw; it would need
  RAPL on the host, a smart plug, or a rough model from CPU load.

## Why build this

I wanted a project where the hard parts are real: a cache that can serve stale data, a
write path that has to invalidate it, an async API that lies if you return `200`, and a
deployment that is one file instead of a diagram. The homelab is the excuse.

The notes I kept while building it live in my Obsidian vault. The short version is that
most of the learning happened where the code met reality: permission errors from a token
that looked correctly configured, a `404` with a valid HTML body, and charts that stayed
empty until I sampled by poll instead of by value change.
