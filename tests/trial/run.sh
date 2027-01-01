#!/usr/bin/env bash
set -euo pipefail
ROOT="$(git rev-parse --show-toplevel)"
mkdir -p /tmp/before && git -C "$ROOT" archive HEAD~2 web | tar -x -C /tmp/before
(cd "$ROOT/server" && go build -o /tmp/trial-server ./cmd/odea-server)
export ODEA_DATABASE_URL="postgres://odea:odea@127.0.0.1:5432/odea?sslmode=disable"
export ODEA_PROFILE=solo ODEA_MODE=all ODEA_AUTO_MIGRATE=1
start() {
  ODEA_LISTEN_ADDR="127.0.0.1:$1" ODEA_STATIC_DIR="$2" /tmp/trial-server --profile=solo --mode=all --auto-migrate >"/tmp/trial-server-$1.log" 2>&1 &
  for _ in $(seq 1 100); do curl -sf "http://127.0.0.1:$1/api/v3/health" >/dev/null && return; sleep 0.2; done
  tail -20 "/tmp/trial-server-$1.log"; return 1
}
trap 'kill $(jobs -p) 2>/dev/null || true' EXIT
start 8098 /tmp/before/web
start 8099 "$ROOT/web"
node "$ROOT/tests/trial/setup-org.mjs" http://127.0.0.1:8098 http://127.0.0.1:8099
