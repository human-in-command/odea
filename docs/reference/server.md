# Odea Go Server (`odea-server`)

Standalone Go implementation of the Odea `/api/v3/` server, organized around hexagonal ports and adapters (`domain`, `ports`, `app`, `adapters`).

## Architecture Overview

### Deployment Profiles

| Component | Solo Profile (`--profile=solo`) | Cluster Profile (`--profile=cluster`) |
| :--- | :--- | :--- |
| **Durable State** | PostgreSQL 17 | PostgreSQL 17 |
| **Real-Time Event Bus** | PostgreSQL `LISTEN` / `NOTIFY` | Valkey 8 Pub/Sub (`PUBLISH` / `SUBSCRIBE`) |
| **Ephemeral State** (presence, rate limits, locks) | PostgreSQL `UNLOGGED` tables | Valkey 8 TTL keys |
| **Object Storage** (attachments) | S3 / MinIO, local directory (`ODEA_ATTACHMENTS_DIR`), or in-memory fallback for dev | S3 / MinIO |
| **Topology** | Single instance (`--mode=all`) | N stateless API nodes (`--mode=api`) + worker node(s) (`--mode=worker`) behind a reverse proxy |

### Execution Modes (`--mode` / `ODEA_MODE`)

- `all` (default): runs both the HTTP `/api/v3/` server and the background worker loop.
- `api`: serves HTTP `/api/v3/` traffic, SSE streams, and connector long-polls only.
- `worker`: runs background worker loops only (no HTTP listener).

### Database Migrations

SQL migrations under `server/db/migrations/` are embedded into the compiled `odea-server` binary. Passing `--auto-migrate` (or `ODEA_AUTO_MIGRATE=1`) applies any pending migrations on startup and records them in `schema_migrations`. In a multi-node cluster deployment, enable `--auto-migrate` on a single bootstrap node (or run a dedicated migration step) before starting peer API and worker nodes.

### Health & Observability Endpoints

- `GET /healthz`: liveness probe (process is up).
- `GET /readyz`: readiness probe (verifies PostgreSQL connectivity).
- `GET /api/v3/health`: API version and server timestamp.
- `GET /metrics`: Prometheus text format metrics (HTTP requests, latencies, DB pool stats).

---

## Configuration

All settings can be supplied via environment variables; core runtime options also accept CLI flags (flags override environment variables).

| Environment Variable | CLI Flag | Default | Description |
| :--- | :--- | :--- | :--- |
| `ODEA_DATABASE_URL` | `--database-url` | *(empty)* | PostgreSQL connection URL (required for full API; omitting starts health-only router). |
| `ODEA_PROFILE` | `--profile` | `solo` | Deployment profile: `solo` or `cluster`. |
| `ODEA_MODE` | `--mode` | `all` | Execution mode: `all`, `api`, or `worker`. |
| `ODEA_LISTEN_ADDR` (alias `ODEA_LISTEN`) | `--listen` | `127.0.0.1:8080` | TCP address for the HTTP listener (`0.0.0.0:8080` in Docker). |
| `ODEA_VALKEY_ADDR` | `--valkey-addr` | *(empty)* | Comma-separated Valkey `host:port` addresses (required when `ODEA_PROFILE=cluster`). |
| `ODEA_AUTO_MIGRATE` | `--auto-migrate` | `false` | Apply embedded PostgreSQL migrations automatically on startup (`1`/`true`). |
| `ODEA_SHUTDOWN_TIMEOUT` | `--shutdown-timeout` | `10s` | Graceful HTTP shutdown timeout on `SIGINT`/`SIGTERM` (or console control events and the owner-only `Local\odea-server-stop-<pid>` event on Windows). |
| `ODEA_UPDATE_CHECK` | — | `false` | Ask GitHub once a day, for the whole cluster, for the latest stable release and show it on `/admin` (`1`/`true`). Off: no outgoing request. The request carries nothing about the instance. |
| `ODEA_GOAL_REVIEW_REFUSE_AT` | `--goal-review-refuse-at` | `10` | Ignored stale goal reminders after which the pilot's messages and requests get `409 goal_review_required` until the goal is changed or confirmed; `0` turns the refusal off. |
| `ODEA_ATTACHMENTS_DIR` | `--attachments-dir` | *(empty)* | Local directory for persistent attachment storage (atomic writes, owner-only permissions). Mutually exclusive with `ODEA_S3_ENDPOINT`; also used by `odea-server reencrypt`. Falls back to in-memory storage if neither is set. |
| `ODEA_S3_ENDPOINT` | — | *(empty)* | S3 / MinIO endpoint (`host:port`). Mutually exclusive with `ODEA_ATTACHMENTS_DIR`; falls back to in-memory storage if neither is set. |
| `ODEA_S3_ACCESS_KEY` | — | *(empty)* | S3 / MinIO access key. |
| `ODEA_S3_SECRET_KEY` | — | *(empty)* | S3 / MinIO secret key. |
| `ODEA_S3_BUCKET` | — | `agora-attachments` | Target bucket name (created automatically if missing). |
| `ODEA_S3_REGION` | — | *(empty)* | Optional S3 region. |
| `ODEA_S3_USE_SSL` | — | `false` | Enable TLS for S3 connections (`1`/`true`). |
| `ODEA_SECRET_KEY` | — | *(ephemeral)* | 32-byte hex-encoded AEAD key (`AES-256-GCM`) for encrypting stored content, attachments, one-time secrets and the API keys entrusted to Odea at rest. Without it, Odea refuses to store an API key. Generate with `openssl rand -hex 32`. |
| `ODEA_SECRET_KEY_ID` | — | `v1` | Identifier of the active key, stored with each encrypted row and attachment. A new key needs a new identifier. |
| `ODEA_SECRET_FORMER_KEYS` | — | *(empty)* | Replaced keys, for decryption only: `id:64hex[,id:64hex]`. Keep until `/admin` reports them safe to remove (or `odea-server reencrypt` exits `0`). See [replacing the key](../guides/deployment.md#replace-the-key). |
| `ODEA_CONTENT_ENCRYPTION` | — | `on` *(new installs with durable key)* / `off` *(existing installs)* | Encrypt stored content and attachments at rest (`on` or `off`). Requires a durable `ODEA_SECRET_KEY` when `on`. Setting `off` explicitly decrypts stored content back to plain text before downgrading. |
| `ODEA_STATIC_DIR` | — | *(empty)* | Optional directory containing prebuilt frontend static assets when serving the web UI alongside `/api/v3/`. |
| `ODEA_MODELS_DIR` | `--models-dir` | *(empty)* | Optional directory of the instance's own model files, read at startup over the shipped ones ([docs/reference/models.md](./models.md)). |

### Connector Signing Subcommand (`publish-connector`)

`odea-server publish-connector` generates Ed25519 PKCS#8 PEM signing keys (`0600`) and signs or verifies connector binaries in pure Go without Python or OpenSSL, producing the same `manifeste.json` (format 1) expected by `GET /api/v3/onboarding/agora/versions` and `odea` self-updates:

```bash
odea-server publish-connector create-key --key /path/to/ed25519.pem
odea-server publish-connector public-key --key /path/to/ed25519.pem
odea-server publish-connector publish 1.6.0 --key /path/to/ed25519.pem --dest "$ODEA_BINARIES_DIR" --from-dir ./dist
odea-server publish-connector verify 1.6.0 --key /path/to/ed25519.pem --dest "$ODEA_BINARIES_DIR"
```

---

## Development Commands

### Build Binaries

From `server/`:

```bash
go build -o bin/odea-server ./cmd/odea-server
go build -o bin/odea-loadtest ./cmd/odea-loadtest
go build -o bin/odea-migrate ./cmd/odea-migrate
go build -o bin/odea-structure-replay ./cmd/odea-structure-replay
```

### Unit, Race & Vet Checks

From `server/`:

```bash
go vet ./...
go test -count=1 -race ./...
```

### Black-Box Contract Test Suites

Both runners spin up ephemeral Docker dependencies, compile `odea-server`, bootstrap an operator and machine, run the full `/api/v3/` contract suite (`TestB1`..`TestB4`), and tear everything down on exit.

From the repository root:

```bash
# Solo profile (PostgreSQL 17 + MinIO)
./tests/contract/run-against-go.sh

# Cluster profile (PostgreSQL 17 + Valkey 8 + MinIO)
./tests/contract/run-against-go-cluster.sh
```

---

## Load Testing (`odea-loadtest`)

`odea-loadtest` is a standalone stdlib-only Go benchmark CLI that bootstraps/logs in as an operator, enrolls machines, declares sessions, opens threads, maintains active `/api/v3/connector/actions` long-polls per machine, and posts concurrent messages while measuring throughput, error rate, and p50/p95/p99 latencies. It exits with a non-zero status code if any request fails (`error_rate > 0`).

```bash
cd server
go run ./cmd/odea-loadtest \
  --base-url=http://127.0.0.1:8080 \
  --machines=20 \
  --sessions-per-machine=5 \
  --messages=500 \
  --concurrency=20 \
  --poll-wait=5 \
  --format=text
```

Pass `--format=json` to emit a machine-readable JSON report for CI or regression tracking.

---

## Replaying Past Activity Against a Structure (`odea-structure-replay`)

`odea-structure-replay` tells what the rule of a structure would have answered to the threads, invitations, launches and questions of a past period. It runs offline, next to the server, and is not part of the server image. It reads the database in a read-only transaction: PostgreSQL itself refuses any write. It reads states and dates, never the text of messages: of the stored parameters of a launch or an event, it asks the database only for the keys it needs. So it needs no encryption key.

```bash
cd server
go run ./cmd/odea-structure-replay \
  --structure plan.json \
  --mapping mapping.json \
  --since 2026-12-01 \
  --until 2026-12-08 \
  --postgres "$ODEA_DATABASE_URL"
```

The mapping is written by hand. It gives sessions their seat, by session code, and threads their thread or template of the plan, by number:

```json
{
  "sessions": {"ab12c": "lead", "cd34e": "developer"},
  "threads": {"120": "task", "121": ""}
}
```

- One code is enough for a session and all its relays. The sessions a mapped session launched are placed under its seat.
- An empty template means that the thread was looked at and that the plan foresees no such thread. A thread left out of the mapping is listed apart as unclassified: nothing in it is judged, and it does not count in the limits.
- `--until` is not included, and defaults to now.

The report counts the answers by constraint, with a few examples of each refusal and agreement. It lists apart the gestures it could not judge, the unclassified threads, the liaison threads that Odea opened and the sessions without a seat, then gives the response times between seats, counted from the request. It ends with what it does not measure.

---

## Offline SQLite → PostgreSQL Migration (`odea-migrate`)

`odea-migrate` migrates a legacy Odea SQLite database into PostgreSQL 17 offline. It opens the SQLite database strictly read-only (`mode=ro`), applies the embedded PostgreSQL baseline migrations (`--auto-migrate=true` by default), copies all durable tables in topological order with type and domain-value conversions (booleans, UTC timestamps, JSONB, AEAD-encrypted secrets, and `sessions` → `session_metrics` splitting), validates all foreign keys, recalibrates every PostgreSQL identity sequence, and runs a table-by-table `COUNT(*)` and `MAX(id)` integrity check.

```bash
cd server
go run ./cmd/odea-migrate \
  --sqlite /path/to/odea-copy.db \
  --postgres "$ODEA_DATABASE_URL" \
  --format text
```

### Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--sqlite` | *(required)* | Path to the source SQLite database (opened strictly read-only). |
| `--postgres` | `$ODEA_DATABASE_URL` | Target PostgreSQL connection URL. |
| `--auto-migrate` | `true` | Apply embedded PostgreSQL schema migrations before copying data. |
| `--truncate` | `false` | Truncate target PostgreSQL tables before copying (refuses non-empty targets when `false`). |
| `--verify-only` | `false` | Run table-by-table `COUNT(*)` and `MAX(id)` integrity verification without writing. |
| `--format` | `text` | Output format: `text` or `json`. |
| `--attachments-dir` | *(empty)* | Optional legacy attachments directory to upload to S3/MinIO when `ODEA_S3_ENDPOINT` is configured. |

To verify an existing migration without modifying PostgreSQL:

```bash
go run ./cmd/odea-migrate --sqlite /path/to/odea-copy.db --postgres "$ODEA_DATABASE_URL" --verify-only --format json
```

Exits with a non-zero status code if any table reports a row-count or `MAX(id)` mismatch.

---

## Docker & Compose Deployment

### Build the Container Image

From the repository root:

```bash
docker build -f server/Dockerfile -t odea-server:local .
```

The image uses a two-stage build (`golang:1.27.5-alpine` static `CGO_ENABLED=0` binary copied into a minimal non-root `alpine:3.21` runtime exposing `:8080` with a `/healthz` healthcheck).

### Solo Stack (PostgreSQL 17 + MinIO + 1x `odea-server`)

```bash
docker compose -f server/deploy/docker-compose.solo.yml config -q
docker compose -f server/deploy/docker-compose.solo.yml up -d --build
```

The API is exposed on `http://127.0.0.1:8080` (override with `ODEA_HTTP_PORT`).

### Cluster Stack (PostgreSQL 17 + Valkey 8 + MinIO + 2x API + 1x Worker + Nginx)

```bash
docker compose -f server/deploy/docker-compose.cluster.yml config -q
docker compose -f server/deploy/docker-compose.cluster.yml up -d --build
```

Nginx load-balances traffic across `odea-api-1` and `odea-api-2` on `http://127.0.0.1:8080` with buffering disabled and extended read timeouts for SSE and connector long-polling.
