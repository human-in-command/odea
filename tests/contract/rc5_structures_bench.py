"""Throwaway trial for 1.5.0-rc.5: guide #1868 + #3516 + #1860 p1 + #397 + #1858 + #1852. Never merged."""

from __future__ import annotations

import json
import os
import re
import subprocess
import sys
import tempfile
import time
import traceback
import urllib.error
import urllib.request
import uuid
from pathlib import Path

VERSION = os.environ.get("ODEA_TRIAL_VERSION", "1.5.0-rc.5")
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


def await_(what, ready_fn, timeout=120):
    deadline = time.monotonic() + timeout
    while True:
        try:
            got = ready_fn()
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


def start_daemon(updates=False):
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


def launch(role, model="e2e-small"):
    since = mark()
    created = call("POST", "/api/v3/sessions/launch", {
        "new_thread": {"subject": f"launch {role}"}, "machine": ctx["machine"], "tool": "vibe",
        "model": model, "folder": str(REPO), "role": role,
        "brief": "Wait for the instructions written in your threads."})
    def done():
        found = sessions_of(role)
        return len(found) == 1 and f"turn end sid={found[0][0]}\n" in turns(since) and found[0]
    sid, code = await_(f"the first turn of {role}", done)
    return {"sid": sid, "code": code, "role": role, "thread": created["thread_id"]}


def ask_write(code, word):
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
        "tools": {"vibe": {"binary": str(FAKES / "vibe"), "models": ["e2e-small", "e2e-large"]}},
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


def owner(method, path, body=None):
    status, got = call(method, path, body, ok=False)
    print(f"{method} {path} -> {status} {json.dumps(got, ensure_ascii=False, default=str)[:500]}", flush=True)
    assert status < 300, f"{method} {path} -> {status} {str(got)[:250]}"
    return got


def as_session(witness, path, body):
    status, got = call("POST", path, body, session=witness, ok=False)
    print(f"POST {path} (agent) -> {status} {json.dumps(got, ensure_ascii=False, default=str)[:500]}", flush=True)
    assert status < 300, f"POST {path} -> {status} {str(got)[:250]}"
    return got


def run_in(witness, session, name, lines):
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


def extract_guide_section7():
    text = (ROOT / "docs/guides/odea-engineering.md").read_text()
    sec7 = text.split("## 7.", 1)[1]
    json_match = re.search(r"```json\n(.*?)\n```", sec7, re.S)
    bash_match = re.search(r"```bash\n(.*?)\n```", sec7, re.S)
    assert json_match and bash_match, "could not extract guide section 7 json/bash blocks"
    cmds = [line.strip() for line in bash_match.group(1).splitlines() if line.strip()]
    return json_match.group(1), cmds


def find_thread_id(subject):
    got = owner("GET", "/api/v3/threads")
    items = got.get("items") or got.get("threads") or []
    for item in items:
        if item.get("subject") == subject:
            return item["id"]
    raise AssertionError(f"thread {subject!r} not found in {[i.get('subject') for i in items]}")


def main():
    ctx["phase"] = "A. guide #1868 section 7 verbatim"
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

    accounts = owner("GET", "/api/v3/ui/tool-accounts")
    account_list = accounts.get("tool_accounts") or accounts.get("items") or []
    vibe_account = next((a["id"] for a in account_list if a.get("provider") == "mistral"), None)
    print(f"vibe tool_account_id={vibe_account}", flush=True)
    owner("PUT", "/api/v3/ui/model-selection/levels", {"choices": [
        {"tool": "vibe", "provider": "mistral", "rank": 20, "model_id": "e2e-small"},
        {"tool": "vibe", "provider": "mistral", "rank": 30, "model_id": "e2e-large"},
    ]})

    guide_runner = launch("guide-runner", model="e2e-small")
    witness = declare()

    def run_guide():
        support_json, guide_cmds = extract_guide_section7()
        assert len(guide_cmds) == 5, f"expected 5 commands, got {guide_cmds}"
        (REPO / "support.json").write_text(support_json + "\n")
        got = run_in(witness, guide_runner, "guide-sec7", guide_cmds)
        codes = re.findall(r"^run rc=(\d+)$", got, re.M)
        assert len(codes) == 5 and set(codes) == {"0"}, f"return codes: {codes}"
        view = owner("GET", "/api/v3/ui/structures/1")
        crews = view.get("crews") or []
        assert len(crews) == 1 and crews[0]["name"] == "Shop" and crews[0]["mode"] == "observe", crews
        changes = owner("GET", "/api/v3/ui/structures/1/changes")
        return f"5/5 rc=0, crew #{crews[0]['id']} Shop in observe, changes={len(changes.get('changes') or [])}"

    check("the five commands of section 7 return 0", run_guide)

    ctx["phase"] = "B. #3516 + #1860 p1 + #3615 (ask, limits, levels, sheet)"
    plant_fair = {
        "name": "Plant Fair",
        "purpose": "Coordinate a neighborhood plant fair.",
        "plan": {
            "seats": [
                {
                    "key": "desk", "name": "Front desk", "brief": "Coordinate {name}.",
                    "levels": {"highest": "advanced"}, "held_by": 1,
                    "questions_owner": True, "answer_within": "1m", "sessions_end": "when_stopped",
                },
                {
                    "key": "billing", "name": "Billing", "above": "desk", "brief": "Handle billing for {name}.",
                    "levels": {"highest": "standard"}, "held_by": 1,
                    "questions_owner": False, "answer_within": "1m", "sessions_end": "when_stopped",
                    "opens_threads": {
                        "total": 2,
                        "templates": [{"template": "outside-req"}],
                        "on_request_of": ["owner_agents", "outside"],
                    },
                },
                {
                    "key": "helper", "name": "Helper", "above": "desk", "brief": "Help {name}.",
                    "levels": {"highest": "standard"}, "held_by": 1,
                    "questions_owner": False, "answer_within": "2h", "sessions_end": "when_stopped",
                },
            ],
            "threads": [
                {
                    "key": "owner", "name": "PF Owner", "goal": "Report and decide.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "owner", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "desk", "entry": "present", "woken_by_all": True},
                    ],
                },
                {
                    "key": "daily", "name": "PF Daily", "goal": "Follow billing.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "seat", "seat": "desk", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "billing", "entry": "present", "woken_by_all": True},
                    ],
                },
                {
                    "key": "helpers", "name": "PF Helpers", "goal": "Coordinate helpers.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "seat", "seat": "desk", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "helper", "entry": "present", "woken_by_all": True},
                    ],
                },
            ],
            "templates": [
                {
                    "key": "outside-req", "name": "Outside request", "goal": "Answer outside requests.",
                    "end": {"kind": "freely"},
                    "participants": [
                        {"party": "seat", "seat": "billing", "entry": "present", "woken_by_all": True},
                        {"party": "owner_agents", "entry": "present", "woken_by_all": True},
                        {"party": "outside", "entry": "present", "woken_by_all": True},
                    ],
                },
            ],
        },
    }
    made = owner("POST", "/api/v3/ui/structures", plant_fair)
    structure = made["id"]
    crew_view = check("validate and install Plant Fair in block mode", lambda: (
        owner("POST", f"/api/v3/ui/structures/{structure}/versions/1/validate", {"validated_version": 0}),
        owner("POST", f"/api/v3/ui/structures/{structure}/crews", {"name": "North Stall", "version": 1, "mode": "observe"}))[1])
    crew = crew_view["crews"][0]["id"] if crew_view and crew_view.get("crews") else 2
    check("switch North Stall to block", lambda: owner(
        "POST", f"/api/v3/ui/crews/{crew}/mode", {"mode": "block", "reason": "trial"}) and f"crew {crew} block")

    desk = launch("e2e-desk", model="e2e-large")
    billing = launch("e2e-billing", model="e2e-small")
    for seat_key, sess in (("desk", desk), ("billing", billing)):
        check(f"owner places {seat_key}", lambda s=seat_key, x=sess: owner(
            "POST", f"/api/v3/ui/crews/{crew}/seats/{s}/sessions", {"session_id": x["sid"]}) and f"placed #{x['code']}")

    pf_owner_tid = find_thread_id("PF Owner")
    pf_daily_tid = find_thread_id("PF Daily")
    pf_helpers_tid = find_thread_id("PF Helpers")
    billing_owner_tid = owner("POST", "/api/v3/ui/threads", {
        "subject": "Billing asks owner check", "participants": ["#" + billing["code"]],
    })["id"]

    def billing_ask_refused():
        got = run_in(witness, billing, "billing-ask", [
            f"printf 'Standalone question from billing?' | odea ask {billing_owner_tid} --to admin@odea --confirm",
        ])
        codes = re.findall(r"^run rc=(\d+)$", got, re.M)
        assert codes == ["1"], f"expected refusal rc=1, got {codes}: {got[:300]}"
        assert "structure_refuses" in got or "seat" in got.lower() or "question" in got.lower(), f"unexpected refusal: {got[:400]}"
        return got.splitlines()[-2][:200] if len(got.splitlines()) >= 2 else "refused"

    check("#3516 billing (questions_owner=false) refused on odea ask", billing_ask_refused)

    def desk_ask_allowed():
        got = run_in(witness, desk, "desk-ask", [
            f"printf 'Standalone question from desk?' | odea ask {pf_owner_tid} --to admin@odea --confirm",
        ])
        codes = re.findall(r"^run rc=(\d+)$", got, re.M)
        assert codes == ["0"], f"expected rc=0, got {codes}: {got[:300]}"
        return "desk ask succeeded"

    check("#3516 desk (questions_owner=true) allowed on odea ask", desk_ask_allowed)

    acct_flag = f"--account {vibe_account} " if vibe_account else ""

    def level_refused():
        cmd = (f"printf 'Too high' | odea spawn {pf_helpers_tid} --seat helper --machine bench-host "
               f"--tool vibe --because 'bench trial' {acct_flag}--level advanced --folder {REPO} --role over-level")
        got = run_in(witness, desk, "spawn-over-level", [cmd])
        codes = re.findall(r"^run rc=(\d+)$", got, re.M)
        assert codes == ["1"], f"expected refusal rc=1, got {codes}: {got[:300]}"
        assert "choice_reason_required" not in got, f"wrong refusal: {got[:400]}"
        assert not sessions_of("over-level"), "over-level session was launched!"
        return got.splitlines()[-2][:200] if len(got.splitlines()) >= 2 else "409 level refusal"

    check("#1860 p1 / #3516 launch above highest level refused", level_refused)

    helper_holder: dict = {}

    def spawn_helper_and_check_sheet():
        since = mark()
        cmd = (f"printf 'Help the stall.' | odea spawn {pf_helpers_tid} --seat helper --machine bench-host "
               f"--tool vibe --because 'bench trial' {acct_flag}--level standard --folder {REPO} --role e2e-helper")
        got = run_in(witness, desk, "spawn-helper", [cmd])
        codes = re.findall(r"^run rc=(\d+)$", got, re.M)
        assert codes == ["0"], f"expected rc=0, got {codes}: {got[:300]}"
        def arrived():
            found = sessions_of("e2e-helper")
            return len(found) == 1 and f"turn end sid={found[0][0]}\n" in turns(since) and found[0]
        sid, code = await_("e2e-helper first turn", arrived, 180)
        helper_holder.update({"sid": sid, "code": code, "role": "e2e-helper"})
        log_slice = turns(since)
        assert "Plant Fair" in log_slice and "Helper" in log_slice and "Help North Stall." in log_slice, (
            f"welcome sheet missing structure/seat/brief: {log_slice[:800]}")
        view = owner("GET", f"/api/v3/ui/structures/{structure}")
        seated = view["crews"][0].get("seated") or {}
        assert any(s.get("session_id") == sid for s in (seated.get("helper") or [])), f"not seated: {seated}"
        return f"spawned sid={sid} #{code}, seated on helper, brief filled"

    check("#3615 B1/B2 desk spawns helper into seat at standard level", spawn_helper_and_check_sheet)

    def limit_refused():
        cmd = (f"printf 'Extra billing' | odea spawn {pf_daily_tid} --seat billing --machine bench-host "
               f"--tool vibe --because 'bench trial' {acct_flag}--level standard --folder {REPO} --role extra-billing")
        got = run_in(witness, desk, "spawn-over-limit", [cmd])
        codes = re.findall(r"^run rc=(\d+)$", got, re.M)
        assert codes == ["1"], f"expected refusal rc=1, got {codes}: {got[:300]}"
        assert "choice_reason_required" not in got, f"wrong refusal: {got[:400]}"
        assert not sessions_of("extra-billing"), "extra-billing session was launched!"
        return got.splitlines()[-2][:200] if len(got.splitlines()) >= 2 else "409 held_by limit refusal"

    check("#1860 p1 / #3516 launch over held_by=1 refused", limit_refused)

    ctx["phase"] = "C. #397 fixed seat address (open vs closed)"
    outside_tid_box: dict = {}

    def open_seat_address():
        opened = as_session(witness, "/api/v3/threads", {
            "subject": "Outside plant order", "participants": [f"crew:{crew}/billing"],
        })
        outside_tid_box["id"] = opened["id"]
        parts = [p.get("session_id") for p in (opened.get("participants") or [])]
        assert billing["sid"] in parts, f"billing {billing['sid']} not in participants {parts}"
        return f"thread #{opened['id']} reached billing sid={billing['sid']}"

    check("#397 outside agent opens thread at open seat address", open_seat_address)

    def closed_seat_refused():
        status, got = call("POST", "/api/v3/threads", session=witness, ok=False, body={
            "subject": "Closed seat attempt", "participants": [f"crew:{crew}/helper"],
        })
        assert status in (403, 404, 409, 422), f"expected refusal, got {status} {str(got)[:250]}"
        return f"HTTP {status}: {str(got)[:200]}"

    check("#397 outside agent refused on closed seat address", closed_seat_refused)

    def pulse_lists_open_seat():
        got = run_in(witness, guide_runner, "pulse-open-seat", ["odea pulse"])
        assert f"crew:{crew}/billing" in got, f"crew:{crew}/billing missing from odea pulse: {got[:400]}"
        return f"crew:{crew}/billing listed in odea pulse"

    check("#397 odea pulse lists open seat address", pulse_lists_open_seat)

    ctx["phase"] = "D. #1858 reminder after 1m then escalation to desk"
    if outside_tid_box.get("id"):
        outside_tid = outside_tid_box["id"]
        since_d = mark()
        req_msg = as_session(witness, f"/api/v3/threads/{outside_tid}/requests", {
            "content": "Unanswered order for #1858 escalation trial",
            "recipients": ["#" + billing["code"]],
        })
        req_id = (req_msg.get("message") or req_msg)["id"]
        print(f"posted unanswered request #{req_id} in thread #{outside_tid} to billing #{billing['code']}", flush=True)

        def reminded():
            val = sql(f"SELECT reminded_at FROM seat_waits WHERE crew_id = {crew} AND reminded_at IS NOT NULL LIMIT 1")
            return val or None

        check("#1858 reminder sent after answer_within (1m)", lambda: f"reminded_at={await_('reminder', reminded, 150)}")

        def escalated():
            reqs = call("GET", f"/api/v3/threads/{outside_tid}/requests", session=witness)
            for item in reqs.get("items") or []:
                if item["id"] == req_id:
                    for st in (item.get("request") or {}).get("statuses") or []:
                        if st.get("session_id") == desk["sid"]:
                            return st
            return None

        check("#1858 request escalates to seat above (desk) entering thread", lambda: (
            f"escalated to desk sid={escalated()['session_id']}" if await_("escalation to desk", escalated, 180) else ""))
        check("#1858 desk received a turn for the escalated request", lambda: (
            await_("desk wake turn", lambda: re.search(rf"--- turn start sid={desk['sid']} .*?thread {outside_tid}", turns(since_d), re.S), 60)
            and f"desk sid={desk['sid']} woken on thread #{outside_tid}"))

    ctx["phase"] = "E. #1852 owner frees a seat"
    if helper_holder.get("sid"):
        def free_helper():
            view = owner("DELETE", f"/api/v3/ui/crews/{crew}/seats/helper/sessions/{helper_holder['sid']}")
            seated = view["crews"][0].get("seated") or {}
            assert not any(s.get("session_id") == helper_holder["sid"] for s in (seated.get("helper") or [])), seated
            return f"freed sid={helper_holder['sid']} from helper"

        check("#1852 owner frees helper seat", free_helper)
        check("#1852 freed session still alive and answers", lambda: (
            f"answered by sid={ask_write(helper_holder['code'], 'still-alive')}"))

        def respawn_into_freed():
            since = mark()
            cmd = (f"printf 'Replacement helper.' | odea spawn {pf_helpers_tid} --seat helper --machine bench-host "
                   f"--tool vibe --because 'bench trial' {acct_flag}--level standard --folder {REPO} --role e2e-helper-2")
            got = run_in(witness, desk, "respawn-helper", [cmd])
            codes = re.findall(r"^run rc=(\d+)$", got, re.M)
            assert codes == ["0"], f"expected rc=0, got {codes}: {got[:300]}"
            def arrived():
                found = sessions_of("e2e-helper-2")
                return len(found) == 1 and f"turn end sid={found[0][0]}\n" in turns(since) and found[0]
            sid, code = await_("e2e-helper-2 first turn", arrived, 180)
            return f"replacement sid={sid} #{code} took freed seat"

        check("#1852 freed seat accepts a new spawn", respawn_into_freed)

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
            print("\n".join(path.read_text().splitlines()[-500:]) if path.exists() else "")
            print("::endgroup::")
        server_log("end")
        if any(row[2] == "FAILS" for row in rows):
            sys.exit(1)
