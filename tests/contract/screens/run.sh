#!/usr/bin/env bash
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
export SCREENS_URL="http://127.0.0.1:${HTTP_PORT}"
export SCREENS_PG="${PG_CONTAINER}"
export SCREENS_STATE="${TMP_DIR}/state"
export SCREENS_CONNECTOR="${TMP_DIR}/odea"
export SCREENS_OUT="${OUT}"
export ONLY="palettes"

start_server() {
    ODEA_DATABASE_URL="postgres://odea:odea_recette_pass@127.0.0.1:${PG_PORT}/odea_recette?sslmode=disable" \
        ODEA_LISTEN_ADDR="127.0.0.1:${HTTP_PORT}" ODEA_STATIC_DIR="$1" \
        ODEA_WORKER_FAST_INTERVAL="1s" ODEA_S3_ENDPOINT="127.0.0.1:${MINIO_PORT}" \
        ODEA_S3_ACCESS_KEY="odeaadmin" ODEA_S3_SECRET_KEY="odearecettesecret" \
        ODEA_S3_BUCKET="odea-screens" ODEA_S3_USE_SSL="0" \
        "${TMP_DIR}/odea-server" --profile=solo --mode=all --auto-migrate >>"${TMP_DIR}/server.log" 2>&1 &
    SERVER_PID="$!"
    PIDS+=("${SERVER_PID}")
    wait_for odea-server curl -fsS "${SCREENS_URL}/api/v3/health"
}

TODAY_SHA="77b5528c5ec4e5f66f3da6880d9b1db94f1f3453"
today_web=""
if git -C "${REPO_ROOT}" fetch --quiet --depth=1 origin "${TODAY_SHA}" &&
    mkdir -p "${TMP_DIR}/today" &&
    git -C "${REPO_ROOT}" archive "${TODAY_SHA}" web | tar -x -C "${TMP_DIR}/today"; then
    today_web="${TMP_DIR}/today/web"
else
    echo "warning: the code of main could not be fetched, no view of today"
fi

start_server "${REPO_ROOT}/web"
python3 "${SCRIPT_DIR}/bootstrap.py"
python3 "${SCRIPT_DIR}/seed.py"

node_rc=0
if [[ -n "${today_web}" ]]; then
    kill -TERM "${SERVER_PID}" && wait "${SERVER_PID}" || true
    start_server "${today_web}"
    node "${SCRIPT_DIR}/palettes.mjs" today || node_rc=1
    kill -TERM "${SERVER_PID}" && wait "${SERVER_PID}" || true
    start_server "${REPO_ROOT}/web"
fi
node "${SCRIPT_DIR}/palettes.mjs" branch || node_rc=1
node "${SCRIPT_DIR}/palettes.mjs" boards || node_rc=1
exit "${node_rc}"
