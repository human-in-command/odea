"""Throwaway trial of #3513: link an existing thread to a crew. Never merged."""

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

VERSION = "1.5.0-rc.5"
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

SECRET, WORD = "PAST-SECRET-7431", "zibeline"


def owner(method, path, body=None):
    status, got = call(method, path, body, ok=False)
    print(f"{method} {path} -> {status} {json.dumps(got, ensure_ascii=False, default=str)[:600]}", flush=True)
    assert status < 300, f"{method} {path} -> {status} {str(got)[:250]}"
    return got


def as_session(witness, path, body):
    status, got = call("POST", path, body, session=witness, ok=False)
    print(f"POST {path} (agent) -> {status} {json.dumps(got, ensure_ascii=False, default=str)[:600]}", flush=True)
    assert status < 300, f"POST {path} -> {status} {str(got)[:250]}"
    return got


def run_in(witness, session, name, lines):
    """Makes a real session run commands, and returns what they printed."""
    (STATE / f"run-{name}.sh").write_text("".join(line + "\n" for line in lines))
    since = mark()
    thread = as_session(witness, "/api/v3/threads", {"subject": name, "participants": ["#" + session["code"]]})["id"]
    as_session(witness, f"/api/v3/threads/{thread}/requests",
               {"content": f"E2E-RUN:{name}", "recipients": ["#" + session["code"]]})
    await_(f"the commands {name}", lambda: f"ran {name} sid=" in turns(since), 240)
    got = turns(since)
    got = got[got.index(f"run {name} sid="):got.index(f"ran {name} sid=")]
    print(f"::group::{name}, session {session['sid']}")
    print(got)
    print("::endgroup::")
    return got


def output(got):
    return "\n".join(line for line in got.splitlines() if not line.startswith("$ "))


def reads(witness, session, name, thread, past):
    def run():
        got = output(run_in(witness, session, name, [
            f"odea read {thread} -n 50", f"odea recall {thread}", f"odea search {WORD}"]))
        assert "FRESH-MARK" in got, "does not even read what was written since"
        seen = SECRET in got or WORD in got
        assert seen == past, f"past {'read' if seen else 'not read'}, expected {'read' if past else 'closed'}"
        return "reads the past" if seen else "reads only what follows its entry"
    return run


def delivered(session):
    def run():
        blocks = [b for b in turns().split("--- turn start ")[1:] if b.startswith(f"sid={session['sid']} ")]
        leaked = [line for b in blocks for line in b.splitlines()
                  if (SECRET in line or WORD in line) and not line.startswith("$ ")]
        assert not leaked, f"{len(leaked)} line(s): {leaked[0][:200]}"
        return f"nothing of the past in its {len(blocks)} turn(s)"
    return run


def main():
    ctx["phase"] = "A. a team already at work"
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
    old_hand, billing, night = launch("e2e-old-hand"), launch("e2e-billing"), launch("e2e-night")
    witness = declare()
    thread = as_session(witness, "/api/v3/threads", {"subject": "Old work", "participants": ["#" + old_hand["code"]]})["id"]
    as_session(witness, f"/api/v3/threads/{thread}/messages", {"content": f"{SECRET} {WORD}: written before the structure"})

    ctx["phase"] = "B. structure, crew, card"
    plan = json.loads((ROOT / "tests/contract/guide_trial/support.json").read_text())
    plan["plan"]["seats"].append({"key": "night", "name": "Night", "above": "desk", "levels": {"highest": "standard"},
                                  "held_by": 1, "questions_owner": False, "sessions_end": "when_stopped"})
    plan["plan"]["threads"].append({"key": "nights", "name": "Nights", "goal": "Keep watch.", "end": {"kind": "never"},
                                    "participants": [{"party": "seat", "seat": s, "entry": "present", "woken_by_all": True}
                                                     for s in ("desk", "night")]})
    made = owner("POST", "/api/v3/ui/structures", plan)
    structure = made["id"]
    crew_view = check("the owner validates and installs", lambda: (
        owner("POST", f"/api/v3/ui/structures/{structure}/versions/1/validate", {"validated_version": 0}),
        owner("POST", f"/api/v3/ui/structures/{structure}/crews", {"name": "Shop", "version": 1, "mode": "observe"}))[1])
    crew = crew_view["crews"][0]["id"] if crew_view and crew_view.get("crews") else 1
    card_path = f"/api/v3/ui/crews/{crew}/threads/daily/link"
    card = check("the card", lambda: owner("GET", f"{card_path}?thread_id={thread}"), bool(crew_view))
    if card:
        print("::group::card")
        print(json.dumps(card, ensure_ascii=False, indent=1))
        print("::endgroup::")
    assert card, "no card: nothing else can be tried"
    check("the card names the readers and who is there", lambda: (
        f"readers {[r.get('seat') or r['party'] for r in card['readers']]}; "
        f"participants {[(p['handle'], p['party'], p['foreseen']) for p in card['participants']]}"))
    approval = {"thread_id": thread, "structure_id": card["structure_id"], "version": card["version"],
                "readers": [{k: r[k] for k in ("party", "seat") if k in r} for r in card["readers"]],
                "participants": [p["id"] for p in card["participants"]], "lost_invitations": card["lost_invitations"]}

    def partial():
        status, got = call("POST", card_path, {**approval, "readers": approval["readers"][:1]}, ok=False)
        assert status == 409, f"{status} {str(got)[:200]}"
        return str(got)[:250]
    check("linking with a list not approved as shown is refused", partial)
    assert check("the owner approves and the thread is linked", lambda: owner("POST", card_path, approval) and "linked")

    ctx["phase"] = "C. who reads the past"
    for seat, session in (("billing", billing), ("night", night)):
        check(f"a session is placed on {seat}", lambda s=seat, x=session: owner(
            "POST", f"/api/v3/ui/crews/{crew}/seats/{s}/sessions", {"session_id": x["sid"]}) and "placed")
    check("the session not seated for this thread is invited with the history, by an agent", lambda: json.dumps(as_session(
        witness, f"/api/v3/threads/{thread}/participants",
        {"agent": "#" + night["code"], "history": True, "reason": "to help"}))[:250])
    as_session(witness, f"/api/v3/threads/{thread}/messages", {"content": "FRESH-MARK: written after the link"})
    time.sleep(30)
    check("seat approved by the card (billing)", reads(witness, billing, "billing-reads", thread, True))
    check("participant present before, no seat (old hand)", reads(witness, old_hand, "old-reads", thread, True))
    check("seat not on the card (night)", reads(witness, night, "night-reads", thread, False))
    check("nothing of the past delivered to night", delivered(night))

    ctx["phase"] = "D. blocking, then the crew removed"
    check("the owner switches to block", lambda: owner(
        "POST", f"/api/v3/ui/crews/{crew}/mode", {"mode": "block", "reason": "trial"}) and "block")
    check("the participant present before still writes", lambda: "run rc=0" in run_in(
        witness, old_hand, "old-writes", [f"echo still-here | odea write {thread}"]) or (_ for _ in ()).throw(
            AssertionError("write refused")))
    check("the owner removes the crew", lambda: owner(
        "POST", f"/api/v3/ui/crews/{crew}/remove", {"reason": "trial", "apply_now": True}) and "removed")
    time.sleep(30)
    check("night after the removal", reads(witness, night, "night-after", thread, False))
    check("old hand after the removal", reads(witness, old_hand, "old-after", thread, True))
    server_log("end of the trial")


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
