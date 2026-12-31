import json
import os
import pty
import re
import secrets
import subprocess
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
MODEL = "trial-model"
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
if [[ -n "${out}" ]]; then
    mkdir -p "${out}"
    printf '{"outcome":"finished","session_id":"%s","steps":1,"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15},"config":{"active_model":"trial-model"}}\n' "${session}" >"${out}/export.json"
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
            print(view)
            return json.loads(view).get("fini", json.loads(view).get("finished")) or not reader.is_alive()

        wait("the end of the installation", finished, 120)
        how = "confirmation page answered by a script (same requests as the button)"
    wait("odea install to exit", lambda: not reader.is_alive(), 60)
    code = os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1])
    view = wait("the machine on the Machines screen", machine_view, 60)
    run(ODEA, "version", check=True)
    run(ODEA, "state")
    if code:
        raise RuntimeError(f"odea install exited {code} (machine listed anyway): {''.join(output)[-400:]}")
    return f"machine listed, odea install exit 0, {how}"


@step("3a. launchd service starts by itself", needs=["2. Connector installed by the public command, machine on the Machines screen"])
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


def turns():
    return LOG.read_text(errors="replace").count("first turn completed")


@step("4. Session launched from Odea with a fake agent starts and writes in its thread", needs=["2. Connector installed by the public command, machine on the Machines screen"])
def launch():
    config = HOME / ".odea" / "config.json"
    data = json.loads(config.read_text())
    data.setdefault("tools", {}).setdefault("vibe", {})["models"] = [MODEL]
    config.write_text(json.dumps(data))
    run("launchctl", "kickstart", "-k", AGENT, check=True)
    view = wait("the connector to declare the fake tool", lambda: (lambda m: m if m and any(i.get("tool") == "vibe" and not i.get("credential_missing") for i in m.get("installations", [])) else None)(machine_view()), 120)
    print("installations:", json.dumps(view["installations"]))
    for kind, key in (("tool", "vibe"), ("root", str(REPO.parent.resolve())), ("repository", str(REPO.resolve()))):
        call("POST", "/api/v3/ui/machines/choices", {"machine_id": view["id"], "kind": kind, "key": key, "state": "confirmed"})
    wait("the choices to be applied", lambda: re.search(r"owner choices applied .*: [1-9]\d* tool", LOG.read_text(errors="replace")), 120)
    launched = call("POST", "/api/v3/ui/sessions/launch", {
        "new_thread": {"subject": "macOS trial"},
        "machine": MACHINE,
        "tool": "vibe",
        "model": MODEL,
        "folder": str(REPO.resolve()),
        "role": ROLE,
        "brief": "Wait for the instructions written in this thread.",
    })[0]
    state["thread"] = launched["thread_id"]
    wait("the session and the end of its first turn", lambda: session() and turns() >= 1, 120)
    state["session"] = session()
    call("POST", "/api/v3/ui/message", {"thread_id": state["thread"], "content": f"Write now. E2E-DO:write:{state['thread']}:started"})
    reply = wait("reply:started in the thread", lambda: message("reply:started"), 90)
    code = (reply.get("author") or {}).get("session_code")
    if code != state["session"]["code"]:
        raise RuntimeError(f"reply written by {code}, expected {state['session']['code']}")
    return f"session {code} declared, first turn completed, wrote in its thread"


@step("5. A message wakes it while idle, odea whoami recognizes it", needs=["4. Session launched from Odea with a fake agent starts and writes in its thread"])
def wake():
    time.sleep(60)
    before = (HOME / "fake-vibe" / "turns.log").read_text().count("--- turn of session")
    since = time.time()
    call("POST", "/api/v3/ui/message", {"thread_id": state["thread"], "content": f"Still there? E2E-DO:write:{state['thread']}:woken"})
    reply = wait("reply:woken in the thread", lambda: message("reply:woken"), 90)
    delay = int(time.time() - since)
    log = (HOME / "fake-vibe" / "turns.log").read_text()
    print(log)
    if log.count("--- turn of session") <= before:
        raise RuntimeError("no new turn was started")
    code = state["session"]["code"]
    last = log.rsplit("--- turn of session", 1)[1]
    if code not in last:
        raise RuntimeError(f"odea whoami did not give session {code}: {last[:400]}")
    if (reply.get("author") or {}).get("session_code") != code:
        raise RuntimeError("reply written by another session")
    return f"new turn and reply {delay}s after the message (60s idle before), whoami gives {code}"


version = subprocess.check_output(["sw_vers", "-productVersion"], text=True).strip()
arch = subprocess.check_output(["uname", "-m"], text=True).strip()
table = [f"### macOS {version} · {arch} · Odea {VERSION}", "", "| Point | Result | Detail |", "|---|---|---|"]
table += [f"| {n} | **{r}** | {d.replace('|', '/')} |" for n, r, d in results]
print("\n".join(table))
Path(os.environ["GITHUB_STEP_SUMMARY"]).write_text("\n".join(table) + "\n")
if any(r != "works" for _, r, _ in results):
    for title, path in (("odea.log", LOG), ("server.log", TEMP / "server.log"), ("turns.log", HOME / "fake-vibe" / "turns.log")):
        if path.exists():
            print(f"::group::{title}")
            text = "\n".join(path.read_text(errors="replace").splitlines()[-150:])
            print(subprocess.run(["python3", "-I", SRC / "tests" / "contract" / "redact_logs.py", "--filter"], input=text, capture_output=True, text=True).stdout)
            print("::endgroup::")
    raise SystemExit(1)
