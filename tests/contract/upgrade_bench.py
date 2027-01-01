"""Throwaway trial: 1.4.0 to the image under test, and back. Never merged."""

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

OLD_VERSION = "1.4.0"
NEW_VERSION = "1.5.0-rc.2"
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



def thread_snapshot(thread):
    base = f"/api/v3/ui/threads/{thread}"
    messages = call("GET", f"{base}/messages?after=0&limit=100")
    found = {}
    def walk(node):
        if isinstance(node, dict):
            if isinstance(node.get("id"), int) and isinstance(node.get("content"), str):
                found[node["id"]] = node["content"]
            for child in node.values():
                walk(child)
        elif isinstance(node, list):
            for child in node:
                walk(child)
    walk(messages)
    return found


def seed():
    data = {"threads": {}, "files": {}}
    for subject in ("Bench alpha: été", "Bench beta"):
        thread = call("POST", "/api/v3/ui/threads", {"subject": subject})["id"]
        for number in range(3):
            call("POST", f"/api/v3/ui/threads/{thread}/messages", {"content": f"{subject} message {number} — accents éàç"})
        content = f"attachment of {subject}\n".encode() * 2000
        uploaded = call("POST", f"/api/v3/ui/threads/{thread}/attachments?name=note.txt", raw=content)
        data["files"][f"/api/v3/ui/threads/{thread}/attachments/{uploaded['attachment']['id']}"] = content
        data["threads"][thread] = subject
    first = next(iter(data["threads"]))
    deck = call("POST", f"/api/v3/threads/{first}/decks", {"title": "Zibeline inventory"})["id"]
    call("POST", f"/api/v3/threads/{first}/decks/{deck}/blocks", {"type": "text", "content": "panel written before the upgrade"})
    data["deck"] = f"/api/v3/ui/threads/{first}/decks/{deck}"
    return data


def snapshot(data):
    deck = json.dumps(call("GET", data["deck"]), ensure_ascii=False)
    assert "panel written before the upgrade" in deck and "Zibeline inventory" in deck, "deck content missing"
    for path, content in data["files"].items():
        got = call("GET", path)
        assert got == content, f"attachment differs: {path}"
    return {thread: thread_snapshot(thread) for thread in data["threads"]}


def compare(data, before):
    def run():
        after = snapshot(data)
        total = 0
        for thread, messages in before.items():
            for key, content in messages.items():
                assert after[thread].get(key) == content, f"thread {thread} message {key} missing or changed"
                total += 1
        listing = json.dumps(call("GET", "/api/v3/ui/threads"), ensure_ascii=False)
        for subject in data["threads"].values():
            assert subject in listing, f"thread {subject!r} not listed"
        return f"{len(before)} threads, {total} messages, {len(data['files'])} attachments identical, deck readable"
    return run


def search(words):
    def run():
        got = json.dumps(call("GET", "/api/v3/search?q=" + urllib.parse.quote(words)), ensure_ascii=False)
        assert words.split()[0].lower() in got.lower(), got[:200]
        return f"'{words}' found"
    return run


def codes(sessions):
    rows_ = sql(f"SELECT id||':'||code FROM sessions WHERE id IN ({','.join(str(s['sid']) for s in sessions)}) ORDER BY id")
    return rows_.replace("\n", " ")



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


def main():
    sh("docker", "pull", image(OLD_VERSION))

    ctx["phase"] = "A. 1.4.0"
    name_image(OLD_VERSION)
    sh("docker", "compose", "up", "-d", "--no-build")
    ready()
    call("POST", "/api/v3/ui/setup", {**ADMIN, "email": "admin@example.com", "display_name": "Bench Admin",
                                      "organization_name": "Bench Org"}, anonymous=True)
    data = seed()
    setup_machine()
    install_binary(OLD_VERSION)
    start_daemon(updates=False)
    choose()
    kept = launch("e2e-kept")
    source = launch("e2e-relayed")
    check("fake session answers", answers(kept, "a-kept"))
    successor = handoff(source)
    check("handoff to a successor", lambda: f"#{source['code']} -> #{successor['code']}")
    check("message to the replaced session's code", answers(source, "a-old", successor["sid"]))
    before = snapshot(data)
    codes_before = codes([kept, source, successor])
    applied_before = sql("SELECT count(*) FROM schema_migrations")

    ctx["phase"] = "B. backup, then upgrade"
    backups = WORK / "backups"
    backups.mkdir()
    check("deploy/backup.sh", lambda: sh("deploy/backup.sh", str(backups)).strip().splitlines()[-1].split("/")[-1])
    ready()
    archive = next(backups.glob("*.tar.gz"))
    check("server starts on the new version, migrations applied", lambda: (
        start(NEW_VERSION), f"migrations {applied_before} -> {sql('SELECT count(*) FROM schema_migrations')}")[0])
    check("threads, messages, attachments, deck unchanged", compare(data, before))
    check("old deck title found by search (background marks)", lambda: await_("search", search("Zibeline"), 90))
    check("sign-in with the same code", lambda: call("POST", "/api/v3/ui/login",
          {"login": "admin", "code": ADMIN["personal_code"]}, anonymous=True) and "ok")

    ctx["phase"] = "C. connector 1.4 on server 1.5"
    def old_connector():
        assert connector_version() == OLD_VERSION
        await_("the machine online", lambda: machine_view() and True)
        return f"connector {connector_version()}, automatic update switched off for this step"
    check("connector keeps its token", old_connector)
    def same_codes():
        now = codes([kept, source, successor])
        assert now == codes_before, f"{codes_before} became {now}"
        return now
    check("session codes unchanged", same_codes)
    check("session launched before the upgrade answers", answers(kept, "c-kept"))
    check("message to the replaced session's code still reaches the successor", answers(source, "c-old", successor["sid"]))
    fresh = check("new launch", lambda: launch("e2e-c"))
    check("new session answers", answers(fresh, "c-fresh") if fresh else None, bool(fresh))
    moved = check("handoff of a session launched before the upgrade", lambda: handoff(kept))
    if moved:
        time.sleep(6)
    check("message to the code just replaced", answers(kept, "c-moved", moved["sid"]) if moved else None, bool(moved))

    ctx["phase"] = "D. connector 1.5 on server 1.5"
    check("connector updates itself", lambda: auto_update(NEW_VERSION))
    check("session launched before the upgrade answers", answers(successor, "d-successor"))
    after_update = check("new launch", lambda: launch("e2e-d"))
    check("new session answers", answers(after_update, "d-new") if after_update else None, bool(after_update))
    relayed_new = check("handoff made on 1.5", lambda: handoff(after_update), bool(after_update))
    check("message to the code replaced on 1.5",
          answers(after_update, "d-old", relayed_new["sid"]) if relayed_new else None, bool(relayed_new))
    server_log("after the upgrade")
    written = call("POST", "/api/v3/ui/threads", {"subject": "Written after the backup"})["id"]
    call("POST", f"/api/v3/ui/threads/{written}/messages", {"content": "lost by the restore"})
    written_before = thread_snapshot(written)

    ctx["phase"] = "E. image only back to 1.4 (no restore): connector 1.5 on server 1.4"
    back = check("server 1.4 starts on the migrated database", lambda: start(OLD_VERSION, served=NEW_VERSION))
    check("data unchanged, data written under 1.5 readable", lambda: (
        compare(data, before)(), len(thread_snapshot(written)))[0], bool(back))
    def stays():
        time.sleep(150)
        assert connector_version() == NEW_VERSION, connector_version()
        return f"still {NEW_VERSION} after 150 s"
    check("connector stays on 1.5", stays, bool(back))
    def same_written():
        assert thread_snapshot(written) == written_before, "the thread written on 1.5 changed"
        return "unchanged"
    check("messages written on 1.5 unchanged", same_written, bool(back))
    check("successor of the handoff made on 1.5 answers",
          answers(relayed_new, "e-relayed-new") if back and relayed_new else None, bool(back and relayed_new))
    check("code replaced on 1.5 still reaches its successor",
          answers(after_update, "e-old-new", relayed_new["sid"]) if back and relayed_new else None,
          bool(back and relayed_new))
    check("session answers", answers(successor, "e-successor") if back else None, bool(back))
    under_old = check("new launch", lambda: launch("e2e-e"), bool(back))
    check("new session answers", answers(under_old, "e-new") if under_old else None, bool(under_old))
    relayed = check("handoff", lambda: handoff(under_old), bool(under_old))
    check("message to the replaced session's code",
          answers(under_old, "e-old", relayed["sid"]) if relayed else None, bool(relayed))
    server_log("image back to 1.4")

    ctx["phase"] = "F. upgrade a second time, after the image-only return"
    again = check("server 1.5 starts again", lambda: start(NEW_VERSION), bool(back))
    check("session declared under 1.4 answers",
          answers(relayed, "f-relay") if relayed and again else None, bool(relayed and again))
    check("code replaced under 1.4 still reaches the successor",
          answers(under_old, "f-old", relayed["sid"]) if relayed and again else None, bool(relayed and again))
    check("sessions without a lineage", lambda: sql("SELECT count(*) FROM sessions WHERE lineage_id IS NULL"), bool(again))
    second = check("handoff of a session declared under 1.4", lambda: handoff(relayed), bool(relayed and again))
    check("message to its code", answers(relayed, "f-second", second["sid"]) if second else None, bool(second))

    ctx["phase"] = "G. return to 1.4 by the backup"
    highest = int(sql("SELECT max(id) FROM sessions"))
    restored = check("deploy/restore.sh --force", lambda: (
        sh("deploy/restore.sh", "--force", str(archive)), ready(), f"running {running_version()}")[2])
    check("image and connector served are 1.4", lambda: start_check(), bool(restored))
    def old_cookie():
        status, _ = call("GET", "/api/v3/ui/threads", ok=False)
        assert status == 401, f"a sign-in made after the backup answers {status}"
        return "a browser signed in after the backup is signed out"
    check("sign-in made after the backup", old_cookie, bool(restored))
    check("sign-in with the same code", lambda: call("POST", "/api/v3/ui/login",
          {"login": "admin", "code": ADMIN["personal_code"]}, anonymous=True) and "ok", bool(restored))
    check("data identical to the backup", compare(data, before), bool(restored))
    def lost():
        status, _ = call("GET", f"/api/v3/ui/threads/{written}", ok=False)
        assert status == 404, f"the thread written after the backup answers {status}"
        return "the thread written after the backup is gone"
    check("what was written after the backup is gone", lost, bool(restored))
    for marker in (STATE / "done").glob("handoff-*"):
        marker.unlink()
    down = check("connector goes back to 1.4 by itself", lambda: auto_update(OLD_VERSION), bool(restored))
    check("session launched before the backup, replaced after it, answers", answers(kept, "g-kept") if down else None, bool(down))
    check("session launched before the backup and untouched since answers (through the code it replaced)", answers(source, "g-old", successor["sid"]) if down else None, bool(down))
    last = check("new launch (ids are reused after a restore)", lambda: launch("e2e-g"), bool(down))
    check("new session answers", answers(last, "g-new") if last else None, bool(last))
    def past():
        count = 1
        while declare() < highest:
            count += 1
        return f"{count} sessions declared, past session {highest}"
    passed = check("use up the session numbers given after the backup", past, bool(down))
    later = check("launch once past those numbers", lambda: launch("e2e-h"), bool(passed))
    check("that session answers", answers(later, "h-new") if later else None, bool(later))
    server_log("after the restore")


def start_check():
    got = running_version()
    served = call("GET", "/api/v3/onboarding/agora/versions", anonymous=True)["version"]
    assert (got, served) == (OLD_VERSION, OLD_VERSION), f"server {got}, connector served {served}"
    return f"server {got}, connector served {served}"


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
