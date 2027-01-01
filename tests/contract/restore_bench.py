"""Throwaway trial: backup, handoff, restore, on one version. Never merged."""

from __future__ import annotations

import sys
import json
import os
import re
import shutil
import subprocess
import tempfile
import time
import traceback
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

VERSION = "1.5.0-rc.4"
REPOSITORY = "ghcr.io/human-in-command/odea"
BASE = "http://127.0.0.1:7820"
ROOT = Path(__file__).resolve().parents[2]
FAKES = ROOT / "tests/contract/fake-tool/bench"
ADMIN = {"login": "admin", "personal_code": "bench-admin-pass-2026"}

WORK = Path(tempfile.mkdtemp(prefix="bench-"))
HOME = WORK / "home"
REPO = HOME / "work/demo"
ODEA = HOME / ".odea"
STATE = HOME / "fake-agent"
TURNS = STATE / "turns.log"
CONNECTOR_LOG = WORK / "connector.log"

rows: list[tuple[str, str, str, str]] = []
ctx: dict = {"cookie": "", "token": "", "daemon": None, "phase": ""}


def sh(*args, check=True, **kwargs):
    done = subprocess.run(args, cwd=ROOT, capture_output=True, text=True, **kwargs)
    if check and done.returncode:
        raise AssertionError(f"{' '.join(map(str, args))[:120]} -> {done.returncode}: {(done.stdout + done.stderr)[-1500:]}")
    return done.stdout + done.stderr


def call(method, path, body=None, raw=None, session=None, machine=False, anonymous=False, ok=True):
    headers, data = {}, raw
    if body is not None:
        data, headers["Content-Type"] = json.dumps(body).encode(), "application/json"
    elif raw is not None:
        headers["Content-Type"] = "text/plain"
    if session is not None:
        headers.update({"X-Odea-Token": ctx["token"], "X-Odea-Session": str(session)})
    elif machine:
        headers["X-Odea-Token"] = ctx["token"]
    elif not anonymous:
        headers.update({"Cookie": ctx["cookie"], "X-Odea-Interface": "1"})
    else:
        headers["X-Odea-Interface"] = "1"
    request = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            status, payload, got = response.status, response.read(), response.headers
    except urllib.error.HTTPError as error:
        status, payload, got = error.code, error.read(), error.headers
    if ok and status >= 300:
        raise AssertionError(f"{method} {path} -> {status} {payload[:400]!r}")
    for value in got.get_all("Set-Cookie") or []:
        if value.startswith("__Host-odea_interface=") and session is None:
            ctx["cookie"] = value.split(";", 1)[0]
    if got.get("Content-Type", "").startswith("application/json"):
        payload = json.loads(payload)
    return (status, payload) if not ok else payload


def await_(what, ready, timeout=120):
    deadline = time.monotonic() + timeout
    while True:
        try:
            got = ready()
            if got:
                return got
        except (OSError, AssertionError) as error:
            got = str(error)
        if time.monotonic() > deadline:
            raise AssertionError(f"still waiting for {what} ({str(got)[:200]})")
        time.sleep(1)


def check(point, run, needs=True):
    if not needs:
        rows.append((ctx["phase"], point, "not tried", "an earlier step failed"))
        return None
    started = time.monotonic()
    print(f"=== {ctx['phase']}: {point}", flush=True)
    try:
        detail = run()
    except Exception as error:
        traceback.print_exc()
        rows.append((ctx["phase"], point, "FAILS", str(error)[:300]))
        return None
    rows.append((ctx["phase"], point, "passes", str(detail or "")[:300]))
    print(f"--- passes in {time.monotonic() - started:.0f}s: {detail}", flush=True)
    return detail if detail is not None else True



def image(version):
    return f"{REPOSITORY}:{version}"


def name_image(version):
    with open(ROOT / ".env", "a") as env:
        env.write(f"\nODEA_IMAGE={image(version)}\n")


def ready():
    def probe():
        with urllib.request.urlopen(BASE + "/readyz", timeout=5) as response:
            return response.status == 200
    await_("/readyz", probe, 180)


def running_version():
    return sh("docker", "compose", "exec", "-T", "odea", "printenv", "ODEA_VERSION").strip()


def start(version, served=None):
    name_image(version)
    sh("docker", "compose", "up", "-d", "--no-build")
    ready()
    got = running_version()
    assert got == version, f"running {got}"
    manifest = call("GET", "/api/v3/onboarding/agora/versions", anonymous=True)
    assert manifest["version"] == (served or version), f"connector served: {manifest['version']}"
    return f"server {got}, connector served {manifest['version']}"


def sql(query):
    return sh("docker", "compose", "exec", "-T", "postgres", "psql", "-U", "agora", "-d", "agora", "-At", "-c", query).strip()


def server_log(label):
    logs = sh("docker", "compose", "logs", "--no-color", "odea", check=False)
    bad = [line for line in logs.splitlines() if re.search(r'"level":"(ERROR|WARN)"|level=(ERROR|WARN)|panic', line)]
    print(f"::group::server warnings and errors, {label} ({len(bad)})")
    print("\n".join(line[:600] for line in bad[-80:]))
    print("::endgroup::")



def connector_version():
    return sh(str(ODEA / "bin/odea"), "version", "--verifier").strip()


def stop_daemon():
    daemon = ctx["daemon"]
    if daemon:
        daemon.kill()
        daemon.wait()
        ctx["daemon"] = None


def start_daemon(updates):
    stop_daemon()
    env = {
        "HOME": str(HOME), "PATH": f"{ODEA / 'bin'}:/usr/bin:/bin",
        "ODEA_SOCKET": str(HOME / "s.sock"), "ODEA_URL": BASE,
        "ODEA_NO_SYSTEMCTL": "1", "ODEA_NO_DOCKER": "1", "ODEA_NO_STARTUP": "1", "ODEA_BROWSER": "none",
    }
    if not updates:
        env["ODEA_NO_UPDATE"] = "1"
    log = open(CONNECTOR_LOG, "a")
    ctx["daemon"] = subprocess.Popen(
        [str(ODEA / "bin/odea"), "connector", "--config", str(ODEA / "config.json")],
        env=env, stdout=log, stderr=log)


def install_binary(version):
    container = sh("docker", "compose", "ps", "-q", "odea").strip()
    stop_daemon()
    (ODEA / "bin").mkdir(parents=True, exist_ok=True)
    sh("docker", "cp", f"{container}:/data/poste/{version}/odea-linux-amd64", str(ODEA / "bin/odea"))
    (ODEA / "bin/odea").chmod(0o755)
    assert connector_version() == version, connector_version()


def auto_update(wanted):
    start_daemon(updates=True)
    await_(f"the connector to move to {wanted}", lambda: connector_version() == wanted, 420)
    time.sleep(20)
    assert ctx["daemon"].poll() is None, f"the connector exited with {ctx['daemon'].returncode}"
    return f"moved by itself to {connector_version()}"


def turns(since=0):
    return TURNS.read_text()[since:] if TURNS.exists() else ""


def mark():
    return len(turns())


def machine_view():
    for machine in call("GET", "/api/v3/machines")["machines"]:
        if machine["machine"] == ctx["machine"]:
            return machine
    raise AssertionError("machine not listed")


def sessions_of(role):
    return [(s["session_id"], s["code"]) for s in machine_view()["sessions"] if s.get("role") == role]


def declare():
    name = "witness-" + uuid.uuid4().hex[:8]
    return call("POST", "/api/v3/sessions", machine=True, body={
        "agent_type": "claude-code", "adapter": "claude-code", "name": name, "repo": "demo",
        "role": "witness", "session_key": name})["session_id"]


def launch(role):
    since = mark()
    created = call("POST", "/api/v3/sessions/launch", {
        "new_thread": {"subject": f"launch {role}"}, "machine": ctx["machine"], "tool": "vibe",
        "model": "e2e-model", "folder": str(REPO), "role": role,
        "brief": "Wait for the instructions written in your threads."})
    def done():
        found = sessions_of(role)
        return len(found) == 1 and f"turn end sid={found[0][0]}\n" in turns(since) and found[0]
    sid, code = await_(f"the first turn of {role}", done)
    return {"sid": sid, "code": code, "role": role, "thread": created["thread_id"]}


def ask(code, word):
    witness = declare()
    since = mark()
    status, opened = call("POST", "/api/v3/threads", session=witness, ok=False,
                          body={"subject": f"to {word}", "participants": ["#" + code]})
    assert status < 300, f"thread to #{code} refused: {status} {str(opened)[:250]}"
    thread = opened["id"]
    status, got = call("POST", f"/api/v3/threads/{thread}/requests", session=witness, ok=False,
                       body={"content": f"E2E-DO:write:{thread}:{word}", "recipients": ["#" + code]})
    assert status < 300, f"request to #{code} refused: {status} {str(got)[:250]}"
    line = await_(f"an answer to {word} from #{code}", lambda: re.search(
        rf"answered {word} sid=(\d+) tool=\w+ via=\w+ rc=(\d+)", turns(since)))
    assert line[2] == "0", f"odea write failed: {turns(since)[-400:]}"
    await_("the reply in the thread", lambda: f"reply:{word}" in json.dumps(
        call("GET", f"/api/v3/threads/{thread}/messages", session=witness)))
    return int(line[1])


def answers(session, word, expected=None):
    def run():
        got = ask(session["code"], word)
        assert got == (expected or session["sid"]), f"answered by session {got}, expected {expected or session['sid']}"
        return f"#{session['code']} answered by session {got}"
    return run


def handoff(session):
    since = mark()
    call("POST", f"/api/v3/ui/sessions/{session['sid']}/handoffs",
         {"reason": "trial", "tool": "vibe", "model": "e2e-model"})
    def done():
        found = [s for s in sessions_of(session["role"]) if s[0] != session["sid"]]
        return len(found) == 1 and f"turn end sid={found[0][0]}\n" in turns(since) and found[0]
    sid, code = await_("the successor", done, 180)
    return dict(session, sid=sid, code=code)



def setup_machine():
    for folder in (REPO, ODEA / "bin", STATE, HOME / ".vibe"):
        folder.mkdir(parents=True, exist_ok=True)
    sh("git", "init", "--quiet", str(REPO))
    sh("git", "-C", str(REPO), "-c", "user.name=e2e", "-c", "user.email=e2e@example.com",
       "commit", "--quiet", "--allow-empty", "-m", "init")
    (HOME / ".vibe/.env").write_text("MISTRAL_API_KEY=placeholder\n")
    ctx["machine"] = "bench-host"
    granted = call("POST", "/api/v3/enroll", {"machine": ctx["machine"], "account": "admin"}, anonymous=True)
    call("POST", f"/api/v3/admin/enrollments/{granted['user_code']}/approve", {})
    ctx["token"] = call("POST", "/api/v3/enroll/token", {"device_code": granted["device_code"]}, anonymous=True)["token"]
    (ODEA / "token").write_text(ctx["token"] + "\n")
    manifest = call("GET", "/api/v3/onboarding/agora/versions", anonymous=True)
    (ODEA / "config.json").write_text(json.dumps({
        "url": BASE, "token_file": str(ODEA / "token"), "publication_key": manifest["public_key"],
        "discovery": {"roots": [str(REPO.parent)]},
        "tools": {"vibe": {"binary": str(FAKES / "vibe"), "models": ["e2e-model"]}},
    }))


def choose():
    def declared():
        return any(i["tool"] == "vibe" and i.get("credential_missing") is not True for i in machine_view()["installations"])
    await_("the fake tool to be declared", declared)
    machine = machine_view()["id"]
    for kind, key in (("tool", "vibe"), ("root", str(REPO.parent)), ("repository", str(REPO))):
        call("POST", "/api/v3/ui/machines/choices", {"machine_id": machine, "kind": kind, "key": key, "state": "confirmed"})
    await_("the connector to apply the choices", lambda: re.search(
        r"owner choices applied .*: 1 tool\(s\), 1 root\(s\)", CONNECTOR_LOG.read_text()))

def snapshot_sessions(label):
    print(f"::group::machine sessions, {label}")
    print(json.dumps(machine_view()["sessions"], ensure_ascii=False, indent=1))
    print("::endgroup::")
    got = sql("SELECT id||' '||code FROM sessions ORDER BY id")
    return "sessions in the database: " + got.replace("\n", ", ")


def first_commands(sid):
    def run():
        log = turns()
        blocks = re.findall(rf"--- turn start sid={sid} .*?\nturn end sid={sid}\n", log, re.S)
        assert blocks, f"no turn of session {sid}"
        refused = [line for block in blocks for line in block.splitlines()
                   if "session_proof_required" in line or "session_required" in line]
        assert not refused, f"{len(refused)} refused line(s): {refused[0][:200]}"
        return f"{len(blocks)} turn(s), no refused command"
    return run


def seen(label, witness, thread):
    def run():
        for what in ("messages", "requests"):
            got = call("GET", f"/api/v3/threads/{thread}/{what}", session=witness)
            print(f"::group::{what} of {label}")
            print(json.dumps(got, ensure_ascii=False, indent=1)[:8000])
            print("::endgroup::")
        return f"thread {thread} dumped"
    return run


def open_request(witness, requester, target, word):
    since = mark()
    thread = call("POST", "/api/v3/threads", session=witness, body={
        "subject": word, "participants": ["#" + requester["code"], "#" + target["code"]]})["id"]
    call("POST", f"/api/v3/threads/{thread}/requests", session=witness, body={
        "content": f"E2E-ASK:{thread}:{target['code']}:{word}", "recipients": ["#" + requester["code"]]})
    asked = await_(f"the request {word}", lambda: re.search(rf"asked {word} sid={requester['sid']} rc=(\d+)", turns(since)))
    assert asked[1] == "0", turns(since)[-600:]
    await_("the target to receive it", lambda: re.search(
        rf"please answer later {word}[\s\S]*?turn end sid={target['sid']}\n", turns(since)))
    return thread


def guide_commands(witness, session):
    def run():
        trial = ROOT / "tests/contract/guide_trial"
        shutil.copy(trial / "support.json", REPO / "support.json")
        shutil.copy(trial / "commands.sh", STATE / "guide-commands.sh")
        since = mark()
        thread = call("POST", "/api/v3/threads", session=witness, body={
            "subject": "guide", "participants": ["#" + session["code"]]})["id"]
        call("POST", f"/api/v3/threads/{thread}/requests", session=witness, body={
            "content": "E2E-GUIDE", "recipients": ["#" + session["code"]]})
        await_("the commands of the guide", lambda: "guide done sid=" in turns(since), 300)
        print("::group::the commands of the guide")
        print(turns(since))
        print("::endgroup::")
        codes = re.findall(r"^guide rc=(\d+)$", turns(since), re.M)
        assert len(codes) == 5 and set(codes) == {"0"}, f"return codes of the five commands: {codes}"
        return "the five commands returned 0"
    return run


def main():
    sh("docker", "pull", image(VERSION))
    ctx["phase"] = "A. before the backup"
    name_image(VERSION)
    sh("docker", "compose", "up", "-d", "--no-build")
    ready()
    assert running_version() == VERSION, running_version()
    call("POST", "/api/v3/ui/setup", {**ADMIN, "email": "admin@example.com", "display_name": "Bench Admin",
                                      "organization_name": "Bench Org"}, anonymous=True)
    setup_machine()
    install_binary(VERSION)
    start_daemon(updates=False)
    choose()
    kept = launch("e2e-kept")
    source = launch("e2e-relayed")
    assert check("control: a session answers", answers(kept, "a-kept"))
    witness = declare()
    first = open_request(witness, kept, source, "open-one")
    backups = WORK / "backups"
    backups.mkdir()

    ctx["phase"] = "B. backup, then handoff"
    assert check("deploy/backup.sh", lambda: sh("deploy/backup.sh", str(backups)).strip().splitlines()[-1].split("/")[-1])
    ready()
    archive = next(backups.glob("*.tar.gz"))
    successor = handoff(source)
    check("handoff after the backup", lambda: f"{source['sid']} #{source['code']} -> {successor['sid']} #{successor['code']}")
    check("the open request before the restore", seen("open-one before the restore", witness, first))

    ctx["phase"] = "C. restore while the connector is off"
    stop_daemon()
    assert check("deploy/restore.sh --force", lambda: (
        sh("deploy/restore.sh", "--force", str(archive)), ready(), f"running {running_version()}")[2])
    call("POST", "/api/v3/ui/login", {"login": "admin", "code": ADMIN["personal_code"]}, anonymous=True)
    opened = check("a request written while the connector is off", lambda: call(
        "POST", "/api/v3/threads", session=witness,
        body={"subject": "while-off", "participants": ["#" + source["code"]]})["id"])
    if opened:
        check("that request is accepted", lambda: json.dumps(call(
            "POST", f"/api/v3/threads/{opened}/requests", session=witness,
            body={"content": "please answer later while-off", "recipients": ["#" + source["code"]]}))[:250])
        check("what its writer sees, connector off", seen("while-off, connector off", witness, opened))

    ctx["phase"] = "D. connector started again"
    since, log_since = mark(), len(CONNECTOR_LOG.read_text())
    start_daemon(updates=False)
    time.sleep(420)
    check("request open at backup time, 7 min later", seen("open-one after", witness, first))
    if opened:
        check("request written while off, 7 min later", seen("while-off after", witness, opened))
    check("state", lambda: snapshot_sessions("7 minutes after the start"))
    print("::group::everything the sessions were told since the start")
    print(turns(since)[-12000:] or "(no turn at all)")
    print("::endgroup::")
    print("::group::connector log since the start")
    print(CONNECTOR_LOG.read_text()[log_since:][-12000:])
    print("::endgroup::")
    check("control: the untouched session answers", answers(kept, "d-kept"))
    server_log("after the restore")

    ctx["phase"] = "E. guide, section 7, as written"
    check("the five commands from an agent session", guide_commands(witness, kept))
    server_log("after the guide")


def report():
    table = "| Phase | Point | Result | Detail |\n|---|---|---|---|\n" + "".join(
        "| " + " | ".join(c.replace("|", "/").replace("\n", " ") for c in row) + " |\n" for row in rows)
    print("BENCH TABLE\n" + table, flush=True)



if __name__ == "__main__":
    try:
        main()
    except Exception:
        traceback.print_exc()
        rows.append((ctx["phase"], "the trial itself", "FAILS", "stopped here, see the log"))
    finally:
        report()
        stop_daemon()
        for name, path in (("connector", CONNECTOR_LOG), ("tool turns", TURNS)):
            print(f"::group::{name}")
            print("\n".join(path.read_text().splitlines()) if path.exists() else "")
            print("::endgroup::")
        server_log("end")
        if any(row[2] == "FAILS" for row in rows):
            sys.exit(1)
