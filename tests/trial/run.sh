#!/usr/bin/env bash
set -euo pipefail
ROOT="$(git rev-parse --show-toplevel)"
(cd "$ROOT/server" && go build -o /tmp/trial-server ./cmd/odea-server)
export ODEA_DATABASE_URL="postgres://odea:odea@127.0.0.1:5432/odea?sslmode=disable"
export ODEA_LISTEN_ADDR="127.0.0.1:8099" ODEA_PROFILE=solo ODEA_MODE=all ODEA_AUTO_MIGRATE=1
export ODEA_STATIC_DIR="$ROOT/web"
/tmp/trial-server --profile=solo --mode=all --auto-migrate >/tmp/trial-server.log 2>&1 &
trap 'kill %1 2>/dev/null || true' EXIT
for _ in $(seq 1 100); do curl -sf http://127.0.0.1:8099/api/v3/health >/dev/null && break; sleep 0.2; done
curl -sf http://127.0.0.1:8099/api/v3/health >/dev/null || { tail -20 /tmp/trial-server.log; exit 1; }
node "$ROOT/tests/trial/reply-version.mjs" http://127.0.0.1:8099
