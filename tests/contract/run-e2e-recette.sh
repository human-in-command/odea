#!/usr/bin/env bash
# Autonomous end-to-end functional acceptance runner for odea-server.
# Spins up ephemeral PostgreSQL 17 + MinIO containers, builds odea-server and
# the real Go connector binary, runs TestE2EFullRecette (API + Playwright
# /guest + live connector daemon + real worker wakeups + a session run by a
# fake coding tool), audits logs for unexpected 4xx/5xx errors, and cleans up all
# temporary resources. No model, no account: the tool is fake-tool/vibe.
#
# ODEA_E2E_LOG_DIR keeps the raw logs in a folder. They hold throwaway
# credentials: redact them with redact_logs.py before they leave the machine.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="${ODEA_E2E_TREE:-$(cd "${SCRIPT_DIR}/../.." && pwd)}"
SERVER_DIR="${REPO_ROOT}/server"
CONNECTOR_DIR="${REPO_ROOT}/connector"
STATIC_DIR="${REPO_ROOT}/web"

python3 -I "${SCRIPT_DIR}/redact_logs.py" --self-test

for cmd in go docker python3 node git; do
    if ! command -v "${cmd}" >/dev/null 2>&1; then
        echo "error: ${cmd} not found in PATH" >&2
        exit 1
    fi
done

TMP_DIR="$(mktemp -d -t odea-e2e-recette-XXXXXX)"
PG_CONTAINER="odea-recette-pg-$$-${RANDOM}"
MINIO_CONTAINER="odea-recette-minio-$$-${RANDOM}"
SERVER_PID=""

cleanup() {
    local rc=$?
    if [[ -n "${SERVER_PID}" ]] && kill -0 "${SERVER_PID}" 2>/dev/null; then
        kill -TERM "${SERVER_PID}" 2>/dev/null || true
        for _ in $(seq 1 30); do
            if ! kill -0 "${SERVER_PID}" 2>/dev/null; then
                break
            fi
            sleep 0.1
        done
        if kill -0 "${SERVER_PID}" 2>/dev/null; then
            kill -KILL "${SERVER_PID}" 2>/dev/null || true
        fi
        wait "${SERVER_PID}" 2>/dev/null || true
    fi
    docker rm -f "${PG_CONTAINER}" >/dev/null 2>&1 || true
    docker rm -f "${MINIO_CONTAINER}" >/dev/null 2>&1 || true
    if [[ -n "${ODEA_E2E_LOG_DIR:-}" ]]; then
        mkdir -p "${ODEA_E2E_LOG_DIR}"
        cp "${TMP_DIR}"/*.log "${ODEA_E2E_LOG_DIR}/" 2>/dev/null || true
    fi
    rm -rf "${TMP_DIR}"
    exit "${rc}"
}
trap cleanup EXIT INT TERM

free_port() {
    python3 -c '
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
'
}

PG_PORT="$(free_port)"
MINIO_PORT="$(free_port)"
HTTP_PORT="$(free_port)"

docker run -d --rm \
    --name "${PG_CONTAINER}" \
    -e POSTGRES_USER=odea \
    -e POSTGRES_PASSWORD=odea_recette_pass \
    -e POSTGRES_DB=odea_recette \
    -p "127.0.0.1:${PG_PORT}:5432" \
    postgres:17-alpine \
    -c fsync=off -c synchronous_commit=off -c full_page_writes=off >/dev/null

PG_READY=0
for _ in $(seq 1 60); do
    if docker exec "${PG_CONTAINER}" pg_isready -U odea -d odea_recette >/dev/null 2>&1; then
        PG_READY=1
        break
    fi
    sleep 0.25
done
if [[ "${PG_READY}" -ne 1 ]]; then
    echo "error: ephemeral PostgreSQL 17 container did not become ready" >&2
    docker logs "${PG_CONTAINER}" >&2 || true
    exit 1
fi

MINIO_IMAGE="${ODEA_TEST_MINIO_IMAGE:-cgr.dev/chainguard/minio@sha256:c20251e189233dc49ed79646784d8ffa01ce5571f9a77754d2a53af0447ab904}"
docker run -d --rm \
    --name "${MINIO_CONTAINER}" \
    --tmpfs /data:rw,mode=1777 \
    -e MINIO_ROOT_USER=odeaadmin \
    -e MINIO_ROOT_PASSWORD=odearecettesecret \
    -p "127.0.0.1:${MINIO_PORT}:9000" \
    "${MINIO_IMAGE}" \
    server /data >/dev/null

MINIO_READY=0
for _ in $(seq 1 60); do
    if python3 -c "
import sys, urllib.request
try:
    with urllib.request.urlopen('http://127.0.0.1:${MINIO_PORT}/minio/health/live', timeout=1) as r:
        sys.exit(0 if r.status == 200 else 1)
except Exception:
    sys.exit(1)
"; then
        MINIO_READY=1
        break
    fi
    sleep 0.25
done
if [[ "${MINIO_READY}" -ne 1 ]]; then
    echo "error: ephemeral MinIO container did not become ready" >&2
    docker logs "${MINIO_CONTAINER}" >&2 || true
    exit 1
fi

SERVER_BIN="${TMP_DIR}/odea-server"
CONNECTOR_BIN="${TMP_DIR}/odea"

(
    cd "${SERVER_DIR}"
    go build -o "${SERVER_BIN}" ./cmd/odea-server
)
(
    cd "${CONNECTOR_DIR}"
    go build -o "${CONNECTOR_BIN}" ./cmd/odea
)

BASE_URL="http://127.0.0.1:${HTTP_PORT}"
DATABASE_URL="postgres://odea:odea_recette_pass@127.0.0.1:${PG_PORT}/odea_recette?sslmode=disable"
SERVER_LOG="${TMP_DIR}/server.log"
CONNECTOR_LOG="${TMP_DIR}/connector.log"

(
    export ODEA_DATABASE_URL="${DATABASE_URL}"
    export ODEA_LISTEN_ADDR="127.0.0.1:${HTTP_PORT}"
    export ODEA_PROFILE="solo"
    export ODEA_AUTO_MIGRATE="1"
    export ODEA_MODE="all"
    export ODEA_STATIC_DIR="${STATIC_DIR}"
    export ODEA_WORKER_FAST_INTERVAL="1s"
    export ODEA_S3_ENDPOINT="127.0.0.1:${MINIO_PORT}"
    export ODEA_S3_ACCESS_KEY="odeaadmin"
    export ODEA_S3_SECRET_KEY="odearecettesecret"
    export ODEA_S3_BUCKET="odea-recette"
    export ODEA_S3_USE_SSL="0"
    exec "${SERVER_BIN}" --profile=solo --mode=all --auto-migrate
) >"${SERVER_LOG}" 2>&1 &
SERVER_PID=$!

READY=0
for _ in $(seq 1 100); do
    if ! kill -0 "${SERVER_PID}" 2>/dev/null; then
        echo "error: odea-server exited prematurely" >&2
        cat "${SERVER_LOG}" >&2
        exit 1
    fi
    if python3 -c "
import sys, urllib.request
try:
    with urllib.request.urlopen('${BASE_URL}/api/v3/health', timeout=1) as r:
        sys.exit(0 if r.status == 200 else 1)
except Exception:
    sys.exit(1)
"; then
        READY=1
        break
    fi
    sleep 0.15
done
if [[ "${READY}" -ne 1 ]]; then
    echo "error: odea-server did not become healthy" >&2
    cat "${SERVER_LOG}" >&2
    exit 1
fi

ADMIN_PASS="recette-admin-pass-2026"

BOOTSTRAP_OUT="$(python3 - "${BASE_URL}" "${ADMIN_PASS}" <<'PY'
import json
import sys
import urllib.request
from http.cookies import SimpleCookie

base = sys.argv[1]
admin_pass = sys.argv[2]

def call(method, path, body=None, headers=None):
    data = json.dumps(body).encode("utf-8") if body is not None else None
    hdrs = {"Accept": "application/json"}
    if data is not None:
        hdrs["Content-Type"] = "application/json"
    if headers:
        hdrs.update(headers)
    req = urllib.request.Request(base + path, data=data, headers=hdrs, method=method)
    with urllib.request.urlopen(req, timeout=10) as resp:
        raw = resp.read().decode("utf-8")
        return resp.status, json.loads(raw) if raw else {}, resp.headers

st, setup_res, setup_hdrs = call(
    "POST",
    "/api/v3/ui/setup",
    body={
        "login": "admin",
        "email": "admin@example.com",
        "display_name": "Recette Admin",
        "organization_name": "Recette Org",
        "personal_code": admin_pass,
    },
    headers={"X-Odea-Interface": "1"},
)
if st != 201:
    raise SystemExit(f"setup failed: {st} {setup_res}")

def extract_cookie(hdrs):
    for val in hdrs.get_all("Set-Cookie") or []:
        c = SimpleCookie()
        c.load(val)
        if "__Host-odea_interface" in c and c["__Host-odea_interface"].value:
            return c["__Host-odea_interface"].value
    return ""

op_cookie = extract_cookie(setup_hdrs)
if not op_cookie:
    raise SystemExit("setup did not return __Host-odea_interface cookie")

st, enroll_res, _ = call(
    "POST",
    "/api/v3/enroll",
    body={"machine": "recette-host", "account": "admin"},
)
if st not in (200, 201):
    raise SystemExit(f"enroll failed: {st} {enroll_res}")

st, approve_res, _ = call(
    "POST",
    f"/api/v3/admin/enrollments/{enroll_res['user_code']}/approve",
    body={},
    headers={
        "Cookie": f"__Host-odea_interface={op_cookie}",
        "X-Odea-Interface": "1",
    },
)
if st != 200:
    raise SystemExit(f"approve failed: {st} {approve_res}")

st, token_res, _ = call(
    "POST",
    "/api/v3/enroll/token",
    body={"device_code": enroll_res["device_code"]},
)
if st != 200 or not token_res.get("token"):
    raise SystemExit(f"enroll token failed: {st} {token_res}")

print(json.dumps({
    "token": token_res["token"],
    "operator_cookie": op_cookie,
    "machine": "recette-host",
    "admin_login": "admin",
}))
PY
)"

export ODEA_CONTRACT_URL="${BASE_URL}"
export ODEA_CONTRACT_TOKEN="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["token"])' "${BOOTSTRAP_OUT}")"
export ODEA_CONTRACT_OPERATOR_COOKIE="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["operator_cookie"])' "${BOOTSTRAP_OUT}")"
export ODEA_CONTRACT_MACHINE="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["machine"])' "${BOOTSTRAP_OUT}")"
export ODEA_CONTRACT_ADMIN_LOGIN="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["admin_login"])' "${BOOTSTRAP_OUT}")"
export ODEA_E2E_RECETTE="1"
export ODEA_E2E_ADMIN_PASS="${ADMIN_PASS}"
export ODEA_E2E_CONNECTOR_BIN="${CONNECTOR_BIN}"
export ODEA_E2E_CONNECTOR_LOG="${CONNECTOR_LOG}"
export ODEA_E2E_FAKE_VIBE="${SCRIPT_DIR}/fake-tool/vibe"
export ODEA_E2E_TOOL_CONNECTOR_LOG="${TMP_DIR}/connector-tool.log"
export ODEA_E2E_TOOL_TURNS_LOG="${TMP_DIR}/tool-turns.log"

cd "${SCRIPT_DIR}"
if [[ -n "${ODEA_E2E_RUN:-}" ]]; then
    export ODEA_E2E_FAKE_GESTURES="${SCRIPT_DIR}/fake-tool/gestures"
    GOWORK=off go test -v -count=1 -timeout 15m -run "${ODEA_E2E_RUN}" ./...
    # Rows of any table a structure would write to; no structure exists here.
    for table in $(docker exec "${PG_CONTAINER}" psql -U odea -d odea_recette -Atc \
        "SELECT schemaname || '.' || tablename FROM pg_tables WHERE tablename ~ '(structure|crew|seat)'"); do
        rows="$(docker exec "${PG_CONTAINER}" psql -U odea -d odea_recette -Atc "SELECT count(*) FROM ${table}")"
        echo "structure table ${table}: ${rows} row(s)"
        [[ "${rows}" == 0 ]] || { echo "FAIL: ${table} is written without a structure" >&2; exit 1; }
    done
    exit 0
fi

GOWORK=off go test -v -race -count=1 -timeout 10m -run TestE2EFullRecette ./...

# Audit the server and connector logs for any unexpected 4xx/5xx response.
python3 - "${SERVER_LOG}" "${CONNECTOR_LOG}" "${ODEA_E2E_TOOL_CONNECTOR_LOG}" <<'PY'
import json
import re
import sys

server_log, connector_logs = sys.argv[1], sys.argv[2:]

# The refusals TestE2EFullRecette provokes on purpose:
# (method, path, status, at least, at most).
EXPECTED = [
    ("GET", r"/api/v3/ui/me", 401, 1, 1),  # revoked cookie after logout
    ("POST", r"/api/v3/threads/\d+/blocks/\d+/verdict", 403, 1, 1),  # agent verdict
    ("GET", r"/api/v3/projects/summary", 403, 1, 1),  # collector only
    ("POST", r"/api/v3/ui/services/\d+/publish", 403, 1, 1),  # agent publish
    ("POST", r"/api/v3/ui/projects/\d+/mandate", 403, 1, 1),  # agent mandate
    ("GET", r"/api/v3/threads/\d+/sheets", 403, 0, 1),  # guest, sheets
    ("POST", r"/api/v3/threads/\d+/sessions", 409, 1, 1),  # max level without the human
    ("POST", r"/api/v3/threads/\d+/messages", 409, 1, 1),  # question before --confirm
    # A guest page closed while its long wait is in flight: the browser context is torn down at the
    # end of the Playwright run (499 client_closed_request). At most one per mode whose rights allow
    # the wait (read_write, read_only, read_ask; write_only has no wait).
    ("GET", r"/api/v3/gateway/wait", 499, 0, 3),
]

counts = [0] * len(EXPECTED)
unexpected = []
with open(server_log, "r", encoding="utf-8", errors="replace") as f:
    for line in f:
        try:
            rec = json.loads(line)
        except ValueError:
            continue
        if not isinstance(rec, dict) or rec.get("msg") not in ("http request", "slow request"):
            continue
        status = rec.get("status")
        if not isinstance(status, int) or status < 400:
            continue
        for i, (method, path, want, _, _) in enumerate(EXPECTED):
            if status == want and rec.get("method") == method and re.fullmatch(path, rec.get("path", "")):
                counts[i] += 1
                break
        else:
            unexpected.append(json.dumps(rec))

for (method, path, status, low, high), got in zip(EXPECTED, counts):
    if not low <= got <= high:
        unexpected.append(f"{method} {path} {status}: seen {got} times, want {low} to {high}")

for log in connector_logs:
    with open(log, "r", encoding="utf-8", errors="replace") as f:
        unexpected.extend(f"{log}: {line.strip()}" for line in f if re.search(r"\bHTTP [45]\d\d\b", line))

if unexpected:
    print("FAIL: unexpected 4xx/5xx:", file=sys.stderr)
    for entry in unexpected:
        print(" ", entry, file=sys.stderr)
    sys.exit(1)

print("OK: only the intended refusals in the server and connector logs")
PY
