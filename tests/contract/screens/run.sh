#!/usr/bin/env bash
# Screen trial: ephemeral PostgreSQL 17 + MinIO, the real server and connector,
# invented data, then every scn_*.mjs in headless Chrome. CI only.
# SCREENS_OUT receives the screenshots, report.json and the redacted logs.
# ONLY=sessions,thread limits the scenarios.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../../.." && pwd)"
OUT="${SCREENS_OUT:?SCREENS_OUT is required}"
mkdir -p "${OUT}/logs"

TMP_DIR="$(mktemp -d -t odea-screens-XXXXXX)"
PG_CONTAINER="odea-screens-pg-$$"
MINIO_CONTAINER="odea-screens-minio-$$"
PIDS=()

cleanup() {
    local rc=$?
    for pid in "${PIDS[@]}"; do
        kill -TERM "${pid}" 2>/dev/null || true
    done
    python3 -I "${REPO_ROOT}/tests/contract/redact_logs.py" "${TMP_DIR}" "${OUT}/logs/redacted" || true
    docker rm -f "${PG_CONTAINER}" "${MINIO_CONTAINER}" >/dev/null 2>&1 || true
    exit "${rc}"
}
trap cleanup EXIT INT TERM

free_port() {
    python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])'
}

wait_for() {
    local what="$1"
    shift
    for _ in $(seq 1 200); do
        if "$@" >/dev/null 2>&1; then
            return 0
        fi
        sleep 0.3
    done
    echo "error: ${what} did not become ready" >&2
    return 1
}

PG_PORT="$(free_port)"
MINIO_PORT="$(free_port)"
HTTP_PORT="$(free_port)"

docker run -d --rm --name "${PG_CONTAINER}" \
    -e POSTGRES_USER=odea -e POSTGRES_PASSWORD=odea_recette_pass -e POSTGRES_DB=odea_recette \
    -p "127.0.0.1:${PG_PORT}:5432" postgres:17-alpine \
    -c fsync=off -c synchronous_commit=off -c full_page_writes=off >/dev/null
wait_for PostgreSQL docker exec "${PG_CONTAINER}" pg_isready -h 127.0.0.1 -U odea -d odea_recette

MINIO_IMAGE="cgr.dev/chainguard/minio@sha256:c20251e189233dc49ed79646784d8ffa01ce5571f9a77754d2a53af0447ab904"
docker run -d --rm --name "${MINIO_CONTAINER}" --tmpfs /data:rw,mode=1777 \
    -e MINIO_ROOT_USER=odeaadmin -e MINIO_ROOT_PASSWORD=odearecettesecret \
    -p "127.0.0.1:${MINIO_PORT}:9000" "${MINIO_IMAGE}" server /data >/dev/null
wait_for MinIO curl -fsS "http://127.0.0.1:${MINIO_PORT}/minio/health/live"

(cd "${REPO_ROOT}/server" && go build -o "${TMP_DIR}/odea-server" ./cmd/odea-server)
(cd "${REPO_ROOT}/connector" && go build -o "${TMP_DIR}/odea" ./cmd/odea)

export SCREENS_URL="http://127.0.0.1:${HTTP_PORT}"
export SCREENS_PG="${PG_CONTAINER}"
export SCREENS_STATE="${TMP_DIR}/state"
export SCREENS_CONNECTOR="${TMP_DIR}/odea"
export SCREENS_CONNECTOR_LOG="${TMP_DIR}/connector.log"
export SCREENS_OUT="${OUT}"

ODEA_DATABASE_URL="postgres://odea:odea_recette_pass@127.0.0.1:${PG_PORT}/odea_recette?sslmode=disable" \
    ODEA_LISTEN_ADDR="127.0.0.1:${HTTP_PORT}" ODEA_STATIC_DIR="${REPO_ROOT}/web" \
    ODEA_WORKER_FAST_INTERVAL="1s" ODEA_S3_ENDPOINT="127.0.0.1:${MINIO_PORT}" \
    ODEA_S3_ACCESS_KEY="odeaadmin" ODEA_S3_SECRET_KEY="odearecettesecret" \
    ODEA_S3_BUCKET="odea-screens" ODEA_S3_USE_SSL="0" \
    "${TMP_DIR}/odea-server" --profile=solo --mode=all --auto-migrate >"${TMP_DIR}/server.log" 2>&1 &
PIDS+=("$!")
wait_for odea-server curl -fsS "${SCREENS_URL}/api/v3/health"

python3 "${SCRIPT_DIR}/bootstrap.py"
daemon_home="${SCREENS_STATE}/home"
env -i HOME="${daemon_home}" PATH="${daemon_home}/bin:/usr/bin:/bin" \
    ODEA_SOCKET="${daemon_home}/s.sock" ODEA_URL="${SCREENS_URL}" \
    ODEA_NO_UPDATE=1 ODEA_NO_SYSTEMCTL=1 ODEA_NO_DOCKER=1 ODEA_NO_STARTUP=1 ODEA_BROWSER=none \
    HTTPS_PROXY=http://127.0.0.1:9 HTTP_PROXY=http://127.0.0.1:9 \
    "${SCREENS_CONNECTOR}" connector --config "${daemon_home}/.odea/config.json" >"${SCREENS_CONNECTOR_LOG}" 2>&1 &
PIDS+=("$!")

# A failed seed still lets the scenarios photograph what exists.
seed_rc=0
python3 "${SCRIPT_DIR}/seed.py" || seed_rc=$?
cp "${daemon_home}/fake-agent/turns.log" "${TMP_DIR}/tool-turns.log" 2>/dev/null || true
node_rc=0
node "${SCRIPT_DIR}/run.mjs" || node_rc=$?
cp "${daemon_home}/fake-agent/turns.log" "${TMP_DIR}/tool-turns.log" 2>/dev/null || true
echo "seed rc=${seed_rc} scenarios rc=${node_rc}"
exit $((seed_rc + node_rc > 0))
