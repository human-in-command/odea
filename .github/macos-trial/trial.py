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
SRC = HOME / "checkout"
APP = HOME / "odea"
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
    done = subprocess.run(args, capture_output=True, text=True, timeout=kw.pop("timeout", 180), **kw)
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



def message(text):
    for item in call("GET", f"/api/v3/threads/{state['thread']}/messages")[0]["items"]:
        if text in item.get("content", ""):
            return item
    return None


SERVER = "1. Docker by Colima (not Docker Desktop)"
CHECK = "2. Guide step 1: docker, compose and daemon check"
UP = "3. Guide step 2: compose file from main, image pinned to the published version, up --no-build"
HEALTH = "4. Guide step 3: compose ps and /healthz"
ACCOUNT = "5. Account created (First-Run Setup, same request as the browser)"
NOTE = "6. A message written and read back"
AGAIN = "7. Data kept after docker compose down then up"


def guide(command, cwd=None, check=True, env=None):
    return run("/bin/bash", "-c", command, cwd=cwd or str(APP if APP.exists() else HOME), check=check, env=env, timeout=900)


def healthy():
    try:
        return urllib.request.urlopen(BASE + "/healthz", timeout=2).status == 200
    except OSError:
        return False


@step(SERVER)
def colima():
    out = run("colima", "start", "--vm-type", "vz", "--cpu", "3", "--memory", "8", "--disk", "40", timeout=1200)
    if out.returncode:
        log = HOME / ".colima" / "_lima" / "colima" / "ha.stderr.log"
        detail = log.read_text(errors="replace")[-1500:] if log.exists() else ""
        print(detail)
        run("/bin/bash", "-c", "sysctl kern.hv_support; grep -hiE 'fatal|error|VZ|virtuali' ~/.colima/_lima/colima/*.log | tail -30")
        cause = [l for l in (out.stdout + detail + out.stderr + subprocess.run("grep -hiE 'VZErrorDomain|not available|not supported' ~/.colima/_lima/colima/*.log", shell=True, capture_output=True, text=True).stdout).splitlines() if re.search("VZErrorDomain|not available|not supported", l, re.I)]
        raise RuntimeError("colima start failed: " + (cause[-1] if cause else out.stderr.strip())[-300:])
    return run("colima", "version", check=True).stdout.splitlines()[0]


@step(CHECK, needs=[SERVER])
def check():
    return guide("docker --version && docker compose version && docker info >/dev/null").stdout.strip().replace("\n", ", ")


@step(UP, needs=[CHECK])
def up():
    guide("mkdir -p odea && cd odea\ncurl -fsSLO https://raw.githubusercontent.com/human-in-command/odea/main/docker-compose.yml", cwd=str(HOME))
    (APP / ".env").write_text(f"ODEA_IMAGE=ghcr.io/human-in-command/odea:{VERSION}\n")
    since = time.time()
    done = subprocess.run("docker compose up -d --no-build", shell=True, cwd=APP, capture_output=True, text=True, timeout=600)
    print(done.stdout, done.stderr)
    if done.returncode:
        raise RuntimeError(done.stderr[-500:])
    state["since"] = since
    warnings = [l for l in done.stderr.splitlines() if re.search("warn|error", l, re.I)]
    return f"exit 0 in {int(time.time() - since)}s; warnings: {' / '.join(warnings)[:300] or 'none'}"


@step(HEALTH, needs=[UP])
def health():
    wait("/healthz", healthy, 120)
    took = int(time.time() - state["since"])
    guide("docker compose ps")
    code = guide('curl -fsS -o /dev/null -w "%{http_code}\\n" http://127.0.0.1:7820/healthz').stdout.strip()
    restarts = guide("docker inspect --format '{{.Name}} {{.RestartCount}}' $(docker compose ps -q)").stdout.split()
    logs = guide("docker compose logs --no-color odea").stdout
    errors = [l for l in logs.splitlines() if re.search('"level":"ERROR"|level=ERROR|panic', l)]
    if errors:
        raise RuntimeError(f"errors in the server log: {errors[0][:300]}")
    return f"HTTP {code}, {took}s after up began, restarts {restarts[1::2]}, no ERROR line in the server log"


@step(ACCOUNT, needs=[HEALTH])
def account():
    req = urllib.request.Request(BASE + "/api/v3/ui/setup", method="POST", headers={"Content-Type": "application/json", "X-Odea-Interface": "1"}, data=json.dumps({
        "login": "admin", "email": "admin@example.com", "display_name": "Trial Admin",
        "organization_name": "Trial Org", "personal_code": secrets.token_urlsafe(24),
    }).encode())
    with urllib.request.urlopen(req, timeout=20) as resp:
        for value in resp.headers.get_all("Set-Cookie") or []:
            cookie = SimpleCookie(value)
            if "__Host-odea_interface" in cookie:
                state["cookie"] = cookie["__Host-odea_interface"].value
    if not state.get("cookie"):
        raise RuntimeError("setup returned no session cookie")
    return "admin account created, session cookie received"


@step(NOTE, needs=[ACCOUNT])
def note():
    opened = call("POST", "/api/v3/ui/threads", {"subject": "macOS Docker trial"})[0]
    print("thread answer keys:", sorted(opened))
    state["note"] = (opened.get("thread") or opened).get("id") or opened["thread_id"]
    state["thread"] = state["note"]
    call("POST", "/api/v3/ui/message", {"thread_id": state["note"], "content": "kept-note"})
    wait("the message", lambda: message("kept-note"), 30)
    return "thread opened, message read back"


def readable():
    wait("/healthz", healthy, 180)
    state["thread"], previous = state["note"], state.get("thread")
    try:
        wait("the message", lambda: message("kept-note"), 30)
    finally:
        state["thread"] = previous


@step(AGAIN, needs=[NOTE])
def again():
    guide("docker compose down")
    guide("docker compose up -d --no-build")
    readable()
    return "same session cookie, message still there"

CONNECT = "8. Connector of the same Mac, installed by the command Odea shows"


@step(CONNECT, needs=[ACCOUNT])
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
    if VERSION not in version_line:
        raise RuntimeError(f"installed version: {version_line}")
    run(ODEA, "state")
    if code:
        raise RuntimeError(f"odea install exited {code} (machine listed anyway): {''.join(output)[-400:]}")
    return f"machine listed, odea install exit 0, binaries served by the image, {version_line}, {how}"


@step("9. launchd service starts by itself", needs=[CONNECT])
def started():
    run("launchctl", "print", AGENT, check=True)
    pid, status = wait("a running service", lambda: service() if service()[1] == "running" else None, 60)
    return f"state running, pid {pid}"


def session():
    view = machine_view() or {}
    found = [s for s in view.get("sessions", []) if s.get("role") == ROLE]
    return found[0] if found else None


TURNS = HOME / "fake-vibe" / "turns.log"


def fake_turns():
    return TURNS.read_text(errors="replace").count("--- turn of session") if TURNS.exists() else 0


@step("10. Session launched from Odea with a fake agent starts", needs=[CONNECT])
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


@step("11. The session writes in its thread", needs=["10. Session launched from Odea with a fake agent starts"])
def write():
    time.sleep(20)
    call("POST", "/api/v3/ui/message", {"thread_id": state["thread"], "content": f"Write now. E2E-DO:write:{state['thread']}:started"})
    reply = wait("reply:started in the thread", lambda: message("reply:started"), 90)
    code = (reply.get("author") or {}).get("session_code")
    if code != state["session"]["code"]:
        raise RuntimeError(f"reply written by {code}, expected {state['session']['code']}")
    return "reply in the thread, signed by the session"


@step("12. A message wakes the idle session", needs=["10. Session launched from Odea with a fake agent starts"])
def wake():
    time.sleep(60)
    before = fake_turns()
    since = time.time()
    call("POST", "/api/v3/ui/message", {"thread_id": state["thread"], "content": f"Still there? E2E-DO:write:{state['thread']}:woken"})
    wait("a new turn of the fake agent", lambda: fake_turns() > before, 120)
    return f"new turn {int(time.time() - since)}s after the message"


@step("13. odea whoami recognizes the session", needs=["10. Session launched from Odea with a fake agent starts"])
def whoami():
    time.sleep(10)
    last = TURNS.read_text().rsplit("--- turn of session", 1)[1]
    code = state["session"]["code"]
    if code not in last:
        lines = [l for l in last.splitlines() if "odea" in l.lower() and not l.startswith("PATH=")]
        raise RuntimeError(f"no {code} in whoami: {' / '.join(lines)[:400]}")
    return f"whoami gives {code}"




@step("14. Guide: docker compose run --rm odea recover", needs=[ACCOUNT])
def recover():
    out = subprocess.run("docker compose run --rm odea recover --login admin", shell=True, cwd=APP, capture_output=True, text=True, timeout=180)
    if out.returncode or "http" not in out.stdout:
        raise RuntimeError(f"exit {out.returncode}: {out.stderr[-300:]}")
    return "exit 0, a link is printed"


def stock():
    return dict(os.environ, PATH=f"{os.environ['RUNNER_TEMP']}/bin:/usr/bin:/bin:/usr/sbin:/sbin")


@step("15. Guide: deploy/backup.sh with the bash of macOS", needs=[NOTE])
def backup():
    out = guide("deploy/backup.sh", cwd=str(SRC), env=stock(), check=False)
    archives = sorted(HOME.glob("odea-backup-*.tar.gz"))
    if out.returncode or "backup OK" not in out.stdout + out.stderr or not archives:
        raise RuntimeError(f"exit {out.returncode}: {(out.stdout + out.stderr)[-400:]}")
    state["archive"] = archives[-1]
    readable()
    return f"backup OK, {archives[-1].name}, server answers again"


@step("16. Guide: deploy/restore.sh after down -v", needs=["15. Guide: deploy/backup.sh with the bash of macOS"])
def restore():
    guide("docker compose down -v")
    out = guide(f'deploy/restore.sh "{state["archive"]}"', cwd=str(SRC), env=stock(), check=False)
    if out.returncode or "restore OK" not in out.stdout + out.stderr:
        raise RuntimeError(f"exit {out.returncode}: {(out.stdout + out.stderr)[-400:]}")
    readable()
    return "restore OK, message still there"


version = subprocess.check_output(["sw_vers", "-productVersion"], text=True).strip()
arch = subprocess.check_output(["uname", "-m"], text=True).strip()
table = [f"### macOS {version} · {arch} · Colima · image {VERSION}", "", "| Point | Result | Detail |", "|---|---|---|"]
table += [f"| {n} | **{r}** | {d.replace('|', '/')} |" for n, r, d in results]
print("\n".join(table))
Path(os.environ["GITHUB_STEP_SUMMARY"]).write_text("\n".join(table) + "\n")
if any(r != "works" for _, r, _ in results):
    if APP.exists():
        guide("docker compose logs --no-color --tail=60 odea", check=False)
    if LOG.exists():
        print("\n".join(LOG.read_text(errors="replace").splitlines()[-80:]))
    raise SystemExit(1)
