import hashlib
import json
import os
import pty
import re
import secrets
import subprocess
import sys
import threading
import time
import traceback
import urllib.request
from http.cookiejar import CookieJar
from http.cookies import SimpleCookie
from pathlib import Path

HOME = Path.home()
TEMP = Path(os.environ["RUNNER_TEMP"])
SRC = Path(os.environ["GITHUB_WORKSPACE"]) / "src"
VERSION = os.environ["VERSION"]
BASE = "http://127.0.0.1:7820"
LOG = HOME / ".odea" / "logs" / "odea.log"
ODEA = HOME / ".odea" / "bin" / "odea"
MACHINE = "mac-trial"
ROLE = "trial-developer"
REPO = HOME / "projects" / "demo"
AGENT = f"gui/{os.getuid()}/org.odea.poste"
results = []
state = {}

FAKE = r'''#!/bin/bash
set -u
case "${1:-}" in
--version) echo "vibe 3.1.5"; exit 0 ;;
--help) echo "usage: vibe --prompt TEXT [--output MODE] [--output-dir DIR] [--model NAME] [--thinking LEVEL]"; exit 0 ;;
esac
prompt="" session="" out=""
while (($#)); do
    case "$1" in
    --prompt) prompt="${2:-}" && shift ;;
    --resume) session="${2:-}" && shift ;;
    --output-dir) out="${2:-}" && shift ;;
    --output | --workdir | --model | --thinking | --max-price) shift ;;
    esac
    shift
done
[[ -n "${session}" ]] || session="$(uuidgen)"
state="${HOME}/fake-vibe"
mkdir -p "${state}/done"
log="${state}/turns.log"
{
    printf -- '--- turn of session %s\n' "${ODEA_SESSION_ID:-?}"
    echo "PATH=${PATH}"
    echo "odea=$(command -v odea)"
    odea whoami
} >>"${log}" 2>&1
while IFS=: read -r _ thread word; do
    [[ -e "${state}/done/${thread}-${word}" ]] && continue
    : >"${state}/done/${thread}-${word}"
    printf 'reply:%s' "${word}" | odea write "${thread}" >>"${log}" 2>&1
done < <(grep -oE 'E2E-DO:write:[0-9]+:[a-z0-9-]+' <<<"${prompt}" | sed 's/E2E-DO://')
if [[ "${prompt}" == *E2E-DO:hang* && ! -e "${state}/hang.pids" ]]; then
    python3 -c 'import os, time; os.setsid(); time.sleep(900)' &
    detached=$!
    sleep 900 &
    plain=$!
    echo "$$ ${plain} ${detached}" >"${state}/hang.pids"
    wait
fi
if [[ -n "${out}" ]]; then
    mkdir -p "${out}"
    printf '{"outcome":"finished","session_id":"%s","steps":1,"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15},"config":{"active_model":"mistral-5-0-nano"}}\n' "${session}" >"${out}/export.json"
fi
printf '{"role":"assistant","content":"done","message_id":"%s-%s"}\n' "${session}" "$$"
'''


def run(*args, check=False, **kw):
    done = subprocess.run(args, capture_output=True, text=True, timeout=180, **kw)
    print(f"$ {' '.join(map(str, args))}\n{done.stdout}{done.stderr}[exit {done.returncode}]")
    if check and done.returncode:
        raise RuntimeError(f"{args[0]} failed: {done.stderr.strip()[-400:]}")
    return done


def call(method, path, body=None, operator=True):
    headers = {"Accept": "application/json"}
    if body is not None:
        headers["Content-Type"] = "application/json"
    if operator and state.get("cookie"):
        headers["Cookie"] = "__Host-odea_interface=" + state["cookie"]
        headers["X-Odea-Interface"] = "1"
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=20) as resp:
            raw = resp.read().decode()
            return json.loads(raw) if raw else {}, resp.headers
    except urllib.error.HTTPError as err:
        raise RuntimeError(f"{method} {path}: HTTP {err.code} {err.read().decode()[:600]}")


def wait(what, check, seconds=90):
    end = time.time() + seconds
    while time.time() < end:
        value = check()
        if value:
            return value
        time.sleep(1)
    raise RuntimeError(f"still waiting after {seconds}s for {what}")


def step(name, needs=()):
    def wrap(fn):
        print(f"\n::group::{name}")
        failed = [n for n in needs if not any(r[0] == n and r[1] == "works" for r in results)]
        if failed:
            results.append((name, "not tried", f"depends on: {failed[0]}"))
        else:
            try:
                results.append((name, "works", fn() or ""))
            except Exception as err:
                traceback.print_exc()
                results.append((name, "broken", str(err).replace("\n", " ")[:500]))
        print("::endgroup::")
        print(f"{name}: {results[-1][1]} {results[-1][2]}")
    return wrap


def machine_view():
    for item in call("GET", "/api/v3/machines")[0]["machines"]:
        if item["machine"] == MACHINE:
            return item
    return None


def service():
    out = subprocess.run(["launchctl", "print", AGENT], capture_output=True, text=True)
    pid = re.search(r"^\s*pid = (\d+)", out.stdout, re.M)
    status = re.search(r"^\s*state = (\S+)", out.stdout, re.M)
    return (int(pid.group(1)) if pid else 0), (status.group(1) if status else "absent")


@step("1. Server on the Mac (Homebrew PostgreSQL, compiled odea-server, no Docker)")
def server():
    pg = Path(subprocess.check_output(["brew", "--prefix", "postgresql@17"], text=True).strip()) / "bin"
    ssl = Path(subprocess.check_output(["brew", "--prefix", "openssl@3"], text=True).strip()) / "bin"
    data = TEMP / "pg"
    run(pg / "initdb", "-D", data, "-U", "odea", "--auth=trust", "-E", "UTF8", check=True)
    run(pg / "pg_ctl", "-D", data, "-o", "-p 5433 -k /tmp -h 127.0.0.1", "-l", TEMP / "pg.log", "-w", "start", check=True)
    run(pg / "createdb", "-h", "127.0.0.1", "-p", "5433", "-U", "odea", "odea", check=True)
    env = dict(os.environ, PATH=f"{ssl}:{os.environ['PATH']}")
    publish = ["python3", SRC / "tools" / "odea-publish", "--key", TEMP / "key" / "ed25519.pem"]
    run(*publish, "create-key", env=env, check=True)
    run(*publish, "--dest", TEMP / "poste", "publish", VERSION, "--from-dir", TEMP / "dist", "--partial", env=env, check=True)
    env.update(
        ODEA_DATABASE_URL="postgres://odea@127.0.0.1:5433/odea?sslmode=disable",
        ODEA_LISTEN_ADDR="127.0.0.1:7820",
        ODEA_PROFILE="solo",
        ODEA_MODE="all",
        ODEA_AUTO_MIGRATE="1",
        ODEA_STATIC_DIR=str(SRC / "web"),
        ODEA_BINARIES_DIR=str(TEMP / "poste"),
        ODEA_SECRET_KEY=secrets.token_hex(32),
    )
    subprocess.Popen([TEMP / "odea-server"], env=env, stdout=open(TEMP / "server.log", "w"), stderr=subprocess.STDOUT)

    def healthy():
        try:
            return urllib.request.urlopen(BASE + "/healthz", timeout=2).status == 200
        except OSError:
            return False

    wait("/healthz", healthy, 60)
    req = urllib.request.Request(BASE + "/api/v3/ui/setup", method="POST", headers={"Content-Type": "application/json", "X-Odea-Interface": "1"}, data=json.dumps({
        "login": "admin",
        "email": "admin@example.com",
        "display_name": "Trial Admin",
        "organization_name": "Trial Org",
        "personal_code": secrets.token_urlsafe(24),
    }).encode())
    with urllib.request.urlopen(req, timeout=20) as resp:
        for value in resp.headers.get_all("Set-Cookie") or []:
            cookie = SimpleCookie(value)
            if "__Host-odea_interface" in cookie:
                state["cookie"] = cookie["__Host-odea_interface"].value
    if not state.get("cookie"):
        raise RuntimeError("setup returned no session cookie")
    return "healthz 200, first-run setup done"


@step("2. Connector installed by the public command, machine on the Machines screen", needs=["1. Server on the Mac (Homebrew PostgreSQL, compiled odea-server, no Docker)"])
def install():
    (HOME / ".local" / "bin").mkdir(parents=True, exist_ok=True)
    fake = HOME / ".local" / "bin" / "vibe"
    fake.write_text(FAKE)
    fake.chmod(0o755)
    (HOME / ".vibe").mkdir(exist_ok=True)
    (HOME / ".vibe" / ".env").write_text("MISTRAL_API_KEY=placeholder\n")
    REPO.mkdir(parents=True, exist_ok=True)
    run("git", "init", "--quiet", REPO, check=True)
    run("git", "-C", REPO, "-c", "user.name=trial", "-c", "user.email=trial@example.com", "commit", "--quiet", "--allow-empty", "-m", "init", check=True)

    command = call("POST", "/api/v3/ui/installations", {"machine": ""})[0]["commands"]["unix"]
    print("public command shown by Odea:", command.rsplit(" ", 1)[0], "<code>")
    os.environ["PATH"] = f"{HOME}/.local/bin:{os.environ['PATH']}"
    os.environ["ODEA_BROWSER"] = "none"
    os.environ.pop("SSH_CONNECTION", None)
    output = []
    pid, fd = pty.fork()
    if pid == 0:
        os.execv("/bin/sh", ["sh", "-c", command])

    def drain():
        while True:
            try:
                chunk = os.read(fd, 4096)
            except OSError:
                return
            if not chunk:
                return
            output.append(chunk.decode(errors="replace"))
            print(chunk.decode(errors="replace"), end="")

    reader = threading.Thread(target=drain, daemon=True)
    reader.start()

    def page_or_end():
        found = re.search(r"http://127\.0\.0\.1:\d+/\?c=[0-9a-f]+", "".join(output))
        if found:
            return found.group(0)
        return "ended" if not reader.is_alive() else None

    url = wait("the confirmation page of odea install", page_or_end, 120)
    how = "no confirmation page"
    if url != "ended":
        origin = url.split("/?")[0]
        opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(CookieJar()))
        opener.open(url, timeout=20).read()
        detection = opener.open(origin + "/api/detection", timeout=20).read().decode()
        print("\ndetection:", detection)
        req = urllib.request.Request(origin + "/api/valider", method="POST", headers={"Origin": origin, "Content-Type": "application/json"},
                                     data=json.dumps({"machine": MACHINE, "decoches": [], "coches": []}).encode())
        opener.open(req, timeout=20).read()

        def finished():
            view = opener.open(origin + "/api/avancement", timeout=20).read().decode()
            return json.loads(view).get("fini", json.loads(view).get("finished")) or not reader.is_alive()

        wait("the end of the installation", finished, 120)
        how = "confirmation page answered by a script (same requests as the button)"
    wait("odea install to exit", lambda: not reader.is_alive(), 60)
    code = os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1])
    view = wait("the machine on the Machines screen", machine_view, 60)
    version_line = run(ODEA, "version", check=True).stdout.strip()
    release = TEMP / "dist" / ("odea-darwin-" + ("arm64" if os.uname().machine == "arm64" else "amd64"))
    if hashlib.sha256(ODEA.resolve().read_bytes()).digest() != hashlib.sha256(release.read_bytes()).digest():
        raise RuntimeError("the installed binary is not the published release file")
    if VERSION not in version_line:
        raise RuntimeError(f"installed version: {version_line}")
    run(ODEA, "state")
    if code:
        raise RuntimeError(f"odea install exited {code} (machine listed anyway): {''.join(output)[-400:]}")
    return f"machine listed, odea install exit 0, installed file identical to the published {release.name} ({version_line}), {how}"


@step("3a. launchd service starts by itself", needs=["1. Server on the Mac (Homebrew PostgreSQL, compiled odea-server, no Docker)"])
def started():
    run("launchctl", "print", AGENT, check=True)
    pid, status = wait("a running service", lambda: service() if service()[1] == "running" else None, 60)
    return f"state running, pid {pid}"


@step("3b. launchd restarts it after kill -9", needs=["3a. launchd service starts by itself"])
def restarted():
    before = service()[0]
    since = time.time()
    run("kill", "-9", str(before), check=True)
    pid, status = wait("a new process", lambda: service() if service()[1] == "running" and service()[0] not in (0, before) else None, 90)
    delay = int(time.time() - since)
    time.sleep(15)
    if service() != (pid, "running"):
        raise RuntimeError(f"the new process did not stay up: {service()}")
    return f"pid {before} -> {pid} in {delay}s, still up 15s later"


def message(text):
    for item in call("GET", f"/api/v3/threads/{state['thread']}/messages")[0]["items"]:
        if text in item.get("content", ""):
            return item
    return None


def session():
    view = machine_view() or {}
    found = [s for s in view.get("sessions", []) if s.get("role") == ROLE]
    return found[0] if found else None


TURNS = HOME / "fake-vibe" / "turns.log"


def fake_turns():
    return TURNS.read_text(errors="replace").count("--- turn of session") if TURNS.exists() else 0


@step("4a. Session launched from Odea with a fake agent starts", needs=["1. Server on the Mac (Homebrew PostgreSQL, compiled odea-server, no Docker)"])
def launch():
    view = wait("the connector to declare the fake tool", lambda: (lambda m: m if m and any(i.get("tool") == "vibe" and not i.get("credential_missing") for i in m.get("installations", [])) else None)(machine_view()), 120)
    print("installations:", json.dumps(view["installations"]))
    for kind, key in (("tool", "vibe"), ("root", str(REPO.parent.resolve())), ("repository", str(REPO.resolve()))):
        call("POST", "/api/v3/ui/machines/choices", {"machine_id": view["id"], "kind": kind, "key": key, "state": "confirmed"})
    wait("the choices to be applied", lambda: re.search(r"owner choices applied .*: [1-9]\d* tool", LOG.read_text(errors="replace")), 120)
    launched = call("POST", "/api/v3/ui/sessions/launch", {
        "new_thread": {"subject": "macOS trial"},
        "machine": MACHINE,
        "tool": "vibe",
        "folder": str(REPO.resolve()),
        "role": ROLE,
        "brief": "Wait for the instructions written in this thread.",
    })[0]
    state["thread"] = launched["thread_id"]
    wait("a turn of the fake agent", lambda: fake_turns() >= 1, 120)
    state["session"] = wait("the session on the Machines screen", session, 30)
    return f"session {state['session']['code']} declared, fake agent ran"


@step("4b. The session writes in its thread", needs=["4a. Session launched from Odea with a fake agent starts"])
def write():
    time.sleep(20)
    call("POST", "/api/v3/ui/message", {"thread_id": state["thread"], "content": f"Write now. E2E-DO:write:{state['thread']}:started"})
    reply = wait("reply:started in the thread", lambda: message("reply:started"), 90)
    code = (reply.get("author") or {}).get("session_code")
    if code != state["session"]["code"]:
        raise RuntimeError(f"reply written by {code}, expected {state['session']['code']}")
    return "reply in the thread, signed by the session"


@step("5a. A message wakes the idle session", needs=["4a. Session launched from Odea with a fake agent starts"])
def wake():
    time.sleep(60)
    before = fake_turns()
    since = time.time()
    call("POST", "/api/v3/ui/message", {"thread_id": state["thread"], "content": f"Still there? E2E-DO:write:{state['thread']}:woken"})
    wait("a new turn of the fake agent", lambda: fake_turns() > before, 120)
    return f"new turn {int(time.time() - since)}s after the message"


@step("5b. odea whoami recognizes the session", needs=["4a. Session launched from Odea with a fake agent starts"])
def whoami():
    time.sleep(10)
    last = TURNS.read_text().rsplit("--- turn of session", 1)[1]
    code = state["session"]["code"]
    if code not in last:
        lines = [l for l in last.splitlines() if "odea" in l.lower() and not l.startswith("PATH=")]
        raise RuntimeError(f"no {code} in whoami: {' / '.join(lines)[:400]}")
    return f"whoami gives {code}"


PROBE = """
import json, socket, struct, sys
s = socket.socket(socket.AF_UNIX)
s.settimeout(10)
try:
    s.connect(sys.argv[1])
    body = json.dumps({"v": 1, "command": "whoami"}).encode()
    s.sendall(struct.pack(">I", len(body)) + body)
    got = s.recv(4096)
except OSError as err:
    print("error", type(err).__name__, err)
else:
    print("answered", len(got), "bytes")
"""


@step("6. Another user is refused by the local socket", needs=["2. Connector installed by the public command, machine on the Machines screen"])
def stranger():
    path = HOME / ".odea" / "run" / "odea.sock"
    probe = [sys.executable, "-c", PROBE, str(path)]
    own = run(*probe).stdout.strip()
    if not re.match(r"answered [1-9]", own):
        raise RuntimeError(f"the probe gets no answer as the owner: {own}")
    closed = run("sudo", "-u", "nobody", *probe, cwd="/").stdout.strip()
    print("modes:", [(str(p), oct(p.stat().st_mode & 0o777)) for p in (HOME, path.parent.parent, path.parent, path)])
    opened = [(p, p.stat().st_mode & 0o777) for p in (*reversed(path.parents), path) if str(p).startswith(str(HOME))]
    try:
        for p, mode in opened:
            p.chmod(mode | (0o666 if p == path else 0o055))
        reached = run("sudo", "-u", "nobody", *probe, cwd="/").stdout.strip()
    finally:
        for p, mode in opened:
            p.chmod(mode)
    refused = [l for l in LOG.read_text(errors="replace").splitlines() if "peer from another user" in l]
    if reached.startswith("answered") and reached != "answered 0 bytes":
        raise RuntimeError(f"another user got an answer: {reached}")
    if not refused:
        raise RuntimeError(f"no refusal in odea.log; as is: {closed}; permissions opened: {reached}")
    return f"owner: {own}; other user, permissions as installed: {closed}; permissions opened for the test: {reached}, log: {refused[-1][-90:]}"


def processes(pids):
    return subprocess.run(["ps", "-o", "pid,ppid,pgid,stat,command", "-p", ",".join(map(str, pids))], capture_output=True, text=True).stdout


def alive(pid):
    state_text = subprocess.run(["ps", "-o", "stat=", "-p", str(pid)], capture_output=True, text=True).stdout.strip()
    return bool(state_text) and not state_text.startswith("Z")


def entry(code):
    return [s for s in (machine_view() or {}).get("sessions", []) if s.get("code") == code]


def terminate(found):
    print("session before:", json.dumps(found))
    target = found.get("id") or found.get("session_id") or found.get("code")
    print("terminate answer:", json.dumps(call("POST", f"/api/v3/ui/sessions/{target}/terminate", {"comment": "macOS trial"})[0]))


def gone(code):
    def check():
        found = entry(code)
        return not found or str(found[0].get("state") or found[0].get("status")) in ("ended", "terminated", "closed", "stopped")
    wait(f"session {code} to leave the Machines screen", check, 90)
    print("session after:", json.dumps(entry(code)))


@step("7a. A session is terminated from Odea during a turn, with a setsid child", needs=["4b. The session writes in its thread"])
def stop_turn():
    pids_file = HOME / "fake-vibe" / "hang.pids"
    connector = service()[0]
    call("POST", "/api/v3/ui/message", {"thread_id": state["thread"], "content": "Work now. E2E-DO:hang"})
    wait("the hanging turn", lambda: pids_file.exists() and pids_file.read_text().strip(), 120)
    pids = [int(x) for x in pids_file.read_text().split()]
    time.sleep(3)
    print("connector pid", connector, "\nbefore (agent, plain child, setsid child):\n" + processes(pids))
    if not all(alive(p) for p in pids):
        raise RuntimeError(f"the turn was not running: {pids}")
    terminate(entry(state["session"]["code"])[0])
    since = time.time()
    try:
        wait("the three processes to disappear", lambda: not any(alive(p) for p in pids), 60)
    finally:
        print("after:\n" + processes(pids))
    delay = int(time.time() - since)
    gone(state["session"]["code"])
    time.sleep(10)
    if service() != (connector, "running"):
        raise RuntimeError(f"connector changed: {connector} -> {service()}")
    return f"agent {pids[0]}, child {pids[1]}, setsid child {pids[2]} gone in {delay}s; connector pid {connector} still running"


@step("7b. An idle session is terminated from Odea", needs=["4a. Session launched from Odea with a fake agent starts"])
def stop_idle():
    connector = service()[0]
    before = fake_turns()
    call("POST", "/api/v3/ui/sessions/launch", {"new_thread": {"subject": "macOS trial idle"}, "machine": MACHINE, "tool": "vibe", "folder": str(REPO.resolve()), "role": "trial-idle", "brief": "Wait."})
    wait("a turn of the second session", lambda: fake_turns() > before, 120)
    found = wait("the second session", lambda: [s for s in (machine_view() or {}).get("sessions", []) if s.get("role") == "trial-idle"], 30)[0]
    time.sleep(30)
    terminate(entry(found["code"])[0])
    gone(found["code"])
    time.sleep(10)
    if service() != (connector, "running"):
        raise RuntimeError(f"connector changed: {connector} -> {service()}")
    return f"session {found['code']} gone; connector pid {connector} still running"


version = subprocess.check_output(["sw_vers", "-productVersion"], text=True).strip()
arch = subprocess.check_output(["uname", "-m"], text=True).strip()
table = [f"### macOS {version} · {arch} · Odea {VERSION}", "", "| Point | Result | Detail |", "|---|---|---|"]
table += [f"| {n} | **{r}** | {d.replace('|', '/')} |" for n, r, d in results]
print("\n".join(table))
Path(os.environ["GITHUB_STEP_SUMMARY"]).write_text("\n".join(table) + "\n")
for title, path in (("odea.log", LOG), ("server.log", TEMP / "server.log"), ("turns.log", TURNS)):
    if path.exists():
        print(f"::group::{title}")
        text = "\n".join(path.read_text(errors="replace").splitlines()[-150:])
        print(subprocess.run(["python3", "-I", SRC / "tests" / "contract" / "redact_logs.py", "--filter"], input=text, capture_output=True, text=True).stdout)
        print("::endgroup::")
if any(r != "works" for _, r, _ in results):
    raise SystemExit(1)
