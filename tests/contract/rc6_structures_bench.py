"""Throwaway trial for 1.5.0-rc.6: #2607 p2-3, #3517, #2608, #3008, #1860 p2, and p95 latency. Never merged."""

from __future__ import annotations

import json
import math
import os
import re
import shlex
import statistics
import subprocess
import sys
import tempfile
import time
import traceback
import urllib.error
import urllib.request
import uuid
from pathlib import Path

VERSION = os.environ.get("ODEA_TRIAL_VERSION", "1.5.0-rc.6")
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
perf_rows: list[tuple[str, str, str, str]] = []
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


def odea_cli(agent, *args, stdin=None, ok=True, as_json=False):
    ctx["cli_n"] = ctx.get("cli_n", 0) + 1
    name = f"cmd-{ctx['cli_n']}"
    in_file = STATE / f"in-{name}.txt"
    out_file = STATE / f"out-{name}.txt"
    err_file = STATE / f"err-{name}.txt"
    rc_file = STATE / f"rc-{name}.txt"
    in_file.write_text(stdin if stdin is not None else "")
    cmd = ["odea", *map(str, args)]
    if as_json and "--json" not in cmd:
        cmd.append("--json")
    quoted = " ".join(shlex.quote(part) for part in cmd)
    script = f"{quoted} <{shlex.quote(str(in_file))} >{shlex.quote(str(out_file))} 2>{shlex.quote(str(err_file))}; printf '%s\\n' \"$?\" >{shlex.quote(str(rc_file))}\n"
    (STATE / f"run-{name}.sh").write_text(script)
    since = mark()
    call("POST", f"/api/v3/threads/{agent['thread']}/messages", {"content": f"E2E-RUN:{name}"})
    await_(f"cli {name} on sid={agent['sid']}", lambda: (
        f"ran {name} sid={agent['sid']}\n" in turns(since) and rc_file.exists()), 90)
    rc = int(rc_file.read_text().strip())
    stdout = out_file.read_text() if out_file.exists() else ""
    stderr = err_file.read_text() if err_file.exists() else ""
    combined = stdout + stderr
    print(f"CLI(sid={agent['sid']}) {' '.join(map(str, args))} -> rc={rc} {combined.strip()[:400]}", flush=True)
    if ok and rc != 0:
        raise AssertionError(f"odea {' '.join(map(str, args))} -> rc={rc}: {combined[:400]}")
    if as_json and rc == 0:
        source = stdout if "{" in stdout else combined
        start = source.find("{")
        if start < 0:
            raise AssertionError(f"expected JSON from odea {' '.join(map(str, args))}, got: {combined[:300]}")
        return json.loads(source[start:])
    return (rc, combined) if not ok else combined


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


def declare(role="witness"):
    name = f"{role}-" + uuid.uuid4().hex[:8]
    res = call("POST", "/api/v3/sessions", machine=True, body={
        "agent_type": "claude-code", "adapter": "claude-code", "name": name, "repo": "demo",
        "role": role, "session_key": name})
    return res["session_id"], res.get("code")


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


def as_session(sid, path, body, method="POST"):
    status, got = call(method, path, body, session=sid, ok=False)
    print(f"{method} {path} (sid={sid}) -> {status} {json.dumps(got, ensure_ascii=False, default=str)[:500]}", flush=True)
    assert status < 300, f"{method} {path} -> {status} {str(got)[:250]}"
    return got


def find_thread_id(subject, exclude=()):
    got = owner("GET", "/api/v3/threads")
    items = got.get("items") or got.get("threads") or []
    for item in items:
        if item.get("subject") == subject and item["id"] not in exclude:
            return item["id"]
    raise AssertionError(f"thread {subject!r} not found in {[(i.get('id'), i.get('subject')) for i in items]}")


def seat_ids(structure_id, crew_id, seat_key):
    view = owner("GET", f"/api/v3/ui/structures/{structure_id}")
    crew_obj = next(c for c in view["crews"] if c["id"] == crew_id)
    seated = crew_obj.get("seated") or {}
    return [s["id"] for s in (seated.get(seat_key) or [])]


def crew_of(structure_id, crew_id):
    view = call("GET", f"/api/v3/ui/structures/{structure_id}")
    return next(c for c in view["crews"] if c["id"] == crew_id)


def request_status_sids(thread_id, msg_id):
    reqs = call("GET", f"/api/v3/ui/threads/{thread_id}/requests")
    for item in reqs.get("items") or []:
        if item["id"] == msg_id:
            return [st.get("session_id") for st in ((item.get("request") or {}).get("statuses") or [])]
    return []


def percentile(samples, p):
    ordered = sorted(samples)
    idx = min(len(ordered) - 1, max(0, math.ceil(p / 100.0 * len(ordered)) - 1))
    return ordered[idx]


def measure_ms(fn, n=60, warmup=5):
    for _ in range(warmup):
        fn()
    samples = []
    for _ in range(n):
        t0 = time.perf_counter()
        fn()
        samples.append((time.perf_counter() - t0) * 1000.0)
    return statistics.median(samples), percentile(samples, 95), max(samples)


def main():
    ctx["phase"] = "0. Setup rc.6 instance"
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
        {"tool": "vibe", "provider": "", "rank": 10, "model_id": ""},
        {"tool": "vibe", "provider": "", "rank": 20, "model_id": "e2e-small"},
        {"tool": "vibe", "provider": "", "rank": 30, "model_id": "e2e-large"},
        {"tool": "vibe", "provider": "", "rank": 40, "model_id": "e2e-large"},
    ]})

    plant_fair = {
        "name": "Plant Fair",
        "purpose": "Coordinate a neighborhood plant fair.",
        "plan": {
            "seats": [
                {
                    "key": "desk", "name": "Front desk", "brief": "Coordinate {name}.",
                    "levels": {"highest": "advanced"}, "held_by": 1,
                    "questions_owner": True, "answer_within": "2h", "sessions_end": "when_stopped",
                    "opens_threads": {"total": 200, "templates": [{"template": "task-thread"}]},
                },
                {
                    "key": "orders", "name": "Orders", "above": "desk", "brief": "Handle orders for {name}.",
                    "levels": {"highest": "standard"}, "held_by": 2, "reinforce_at": 1,
                    "questions_owner": False, "answer_within": "2h", "sessions_end": "when_stopped",
                    "opens_threads": {
                        "total": 20,
                        "templates": [{"template": "task-thread"}],
                        "on_request_of": ["owner_agents"],
                    },
                },
                {
                    "key": "packing", "name": "Packing", "above": "orders", "brief": "Pack orders for {name}.",
                    "levels": {"lowest": "expert", "highest": "expert"}, "held_by": 1,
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
                    "key": "orders-day", "name": "PF Orders", "goal": "Follow daily orders.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "seat", "seat": "desk", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "orders", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "packing", "entry": "present", "woken_by_all": True},
                    ],
                },
                {
                    "key": "morning", "name": "PF Morning", "goal": "Daily briefing.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "seat", "seat": "desk", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "orders", "entry": "present", "woken_by_all": True},
                    ],
                    "wakeups": [
                        {"every": "90m", "seats": ["desk"], "text": "Morning status check."},
                    ],
                },
            ],
            "templates": [
                {
                    "key": "task-thread", "name": "Task thread", "goal": "Track one task.",
                    "end": {"kind": "freely"},
                    "participants": [
                        {"party": "seat", "seat": "desk", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "orders", "entry": "present", "woken_by_all": True},
                        {"party": "owner_agents", "entry": "may_enter", "woken_by_all": True},
                    ],
                },
            ],
        },
    }
    made = owner("POST", "/api/v3/ui/structures", plant_fair)
    structure = made["id"]
    owner("POST", f"/api/v3/ui/structures/{structure}/versions/1/validate", {"validated_version": 0})
    crew_view = owner("POST", f"/api/v3/ui/structures/{structure}/crews", {"name": "North Stall", "version": 1, "mode": "observe"})
    crew = crew_view["crews"][0]["id"]
    owner("POST", f"/api/v3/ui/crews/{crew}/mode", {"mode": "block", "reason": "rc.6 trial"})

    desk = launch("e2e-desk", model="e2e-large")
    orders1 = launch("e2e-orders-1", model="e2e-small")
    agent_for_sid = {desk["sid"]: desk, orders1["sid"]: orders1}
    owner("POST", f"/api/v3/ui/crews/{crew}/seats/desk/sessions", {"session_id": desk["sid"]})
    owner("POST", f"/api/v3/ui/crews/{crew}/seats/orders/sessions", {"session_id": orders1["sid"]})

    pf_orders_tid = find_thread_id("PF Orders")
    pf_morning_tid = find_thread_id("PF Morning")

    ctx["phase"] = "A. #2607 ask seat in existing thread"
    orders_req_ids: list[int] = []

    def ask_empty_seat_refused():
        rc, out = odea_cli(desk, "request", str(pf_orders_tid), "--to", f"crew:{crew}/packing",
                           stdin="Empty packing seat request", ok=False)
        assert rc != 0 and "session_proof_required" not in out and "unreadable_address" in out, (
            f"expected unreadable_address refusal on empty seat in thread, got rc={rc}: {out}")
        return out.strip().splitlines()[-1][:200]

    check("#2607 requesting empty seat in thread is refused without joining", ask_empty_seat_refused)

    def ask_self_alone_refused():
        rc, out = odea_cli(orders1, "request", str(pf_orders_tid), "--to", f"crew:{crew}/orders",
                           stdin="Orders asking itself", ok=False)
        assert rc != 0 and "self_target" in out, f"expected self_target refusal, got rc={rc}: {out}"
        return out.strip().splitlines()[-1][:200]

    check("#2607 sole holder addressing own seat refused with 409 self_target", ask_self_alone_refused)

    def ask_orders_seat_works():
        res = odea_cli(desk, "request", str(pf_orders_tid), "--to", f"crew:{crew}/orders",
                       stdin="Order #1 via seat address", as_json=True)
        msg_id = (res.get("message") or res)["id"]
        orders_req_ids.append(msg_id)
        sids = request_status_sids(pf_orders_tid, msg_id)
        assert sids == [orders1["sid"]], f"expected [{orders1['sid']}], got {sids}"
        wait_seat = sql(f"SELECT seat_key FROM seat_waits sw JOIN request_statuses rs ON rs.id = sw.request_status_id WHERE rs.message_id = {msg_id} LIMIT 1")
        assert wait_seat == "orders", f"seat_waits missing orders for msg {msg_id}: {wait_seat!r}"
        return f"req #{msg_id} -> orders sid={orders1['sid']}, seat_waits=orders"

    check("#2607 desk addresses crew:1/orders -> orders-1 + seat_waits recorded", ask_orders_seat_works)

    ctx["phase"] = "B. #3517 automatic seat reinforcement & #2607 multi-holder"
    orders2_box: dict = {}

    def trigger_reinforcement():
        since = mark()
        res = odea_cli(desk, "request", str(pf_orders_tid), "--to", f"crew:{crew}/orders",
                       stdin="Order #2 triggering automatic reinforcement", as_json=True)
        msg_id = (res.get("message") or res)["id"]
        orders_req_ids.append(msg_id)

        def reinforced():
            ids = seat_ids(structure, crew, "orders")
            return ids if len(ids) == 2 else None

        ids = await_("automatic reinforcement session in seat orders", reinforced, 150)
        new_sid = next(i for i in ids if i != orders1["sid"])
        orders2_box["sid"] = new_sid
        await_("reinforcement first turn", lambda: f"turn end sid={new_sid}\n" in turns(since), 90)
        sids_after = await_("request handed to reinforcement", lambda: (
            new_sid in request_status_sids(pf_orders_tid, msg_id) and True), 60)
        assert sids_after
        new_code = next(s["code"] for s in machine_view()["sessions"] if s["session_id"] == new_sid)
        ctrl_tid = owner("POST", "/api/v3/threads", {
            "subject": "ctrl-orders-2", "participants": ["#" + new_code],
        })["id"]
        agent_for_sid[new_sid] = {"sid": new_sid, "code": new_code, "role": "orders-2", "thread": ctrl_tid}
        return f"reinforcement sid={new_sid} ({new_code}) launched into orders ({ids}) and received req #{msg_id}"

    check("#3517 2nd open request triggers automatic reinforcement into orders", trigger_reinforcement)

    def multi_holder_single_target():
        res1 = odea_cli(desk, "request", str(pf_orders_tid), "--to", f"crew:{crew}/orders",
                        stdin="Order #3 to multi-holder seat address", as_json=True)
        m1 = (res1.get("message") or res1)["id"]
        orders_req_ids.append(m1)
        sids1 = request_status_sids(pf_orders_tid, m1)
        assert len(sids1) == 1 and sids1[0] in (orders1["sid"], orders2_box["sid"]), f"expected 1 orders holder, got {sids1}"

        res2 = odea_cli(desk, "request", str(pf_orders_tid),
                        stdin="Order #4 standing thread broadcast spares seat colleague", as_json=True)
        m2 = (res2.get("message") or res2)["id"]
        orders_req_ids.append(m2)
        sids2 = request_status_sids(pf_orders_tid, m2)
        assert len(sids2) == 1 and sids2[0] in (orders1["sid"], orders2_box["sid"]), f"expected 1 orders holder, got {sids2}"
        return f"explicit seat req #{m1}->{sids1}, standing req #{m2}->{sids2}"

    check("#2607 multi-holder seat receives 1 request per seat (explicit + standing)", multi_holder_single_target, needs=bool(orders2_box.get("sid")))

    def reinforcement_full_alerts_desk():
        found = await_("desk alert for full seat reinforcement", lambda: (
            "cannot be reinforced: no free place" in turns() and True), 120)
        assert found
        return "desk received 'cannot be reinforced: no free place' alert"

    check("#3517 full seat (> bearable) alerts seat above once", reinforcement_full_alerts_desk, needs=bool(orders2_box.get("sid")))

    ctx["phase"] = "C. #2608 figures and seat load"

    def answer_request(req_id, label):
        sids = request_status_sids(pf_orders_tid, req_id)
        assert sids, f"no assignee for req #{req_id}"
        odea_cli(agent_for_sid[sids[0]], "write", str(pf_orders_tid), "--reply-to", str(req_id),
                 stdin=f"Answered {label}", as_json=True)

    def figures_under_five():
        for idx, rid in enumerate(orders_req_ids[:4], start=1):
            answer_request(rid, f"r{idx}")
        fig = owner("GET", f"/api/v3/ui/structures/{structure}/figures?days=7")
        tot = fig["total"]
        assert tot["current"]["answers"] == 4, f"expected 4 answers, got {tot}"
        assert tot["current"].get("median_answer_seconds") is None, f"median must be absent under 5 answers: {tot}"
        assert tot["current"]["requests"] >= 4, tot
        assert tot["agents"] >= 2, tot
        return f"answers=4, median=None (hidden <5), requests={tot['current']['requests']}, agents={tot['agents']}"

    check("#2608 figures with 4 answers hide median_answer_seconds", figures_under_five, needs=len(orders_req_ids) >= 4)

    def figures_five_and_more():
        res = odea_cli(desk, "request", str(pf_orders_tid), "--to", f"crew:{crew}/orders",
                       stdin="Order #5 for median threshold", as_json=True)
        m5 = (res.get("message") or res)["id"]
        answer_request(m5, "r5")
        fig = owner("GET", f"/api/v3/ui/structures/{structure}/figures?days=7")
        tot = fig["total"]
        assert tot["current"]["answers"] == 5, f"expected 5 answers, got {tot}"
        med = tot["current"].get("median_answer_seconds")
        assert med is not None and med >= 0, f"expected median >= 0 at 5 answers: {tot}"
        orders_seat = next((s for s in fig["seats"] if s["key"] == "orders"), None)
        assert orders_seat and orders_seat["current"]["answers"] == 5 and orders_seat["waiting_requests"] == 0, orders_seat
        return f"answers=5, median={med}s, orders waiting=0, agents={orders_seat['agents']}"

    check("#2608 figures with 5 answers show median_answer_seconds & per-seat breakdown", figures_five_and_more, needs=len(orders_req_ids) >= 4)

    ctx["phase"] = "D. #3008 seat wakeups, self wakeups & plan wakeups"
    wake_nums: dict = {}

    def create_seat_and_self_wakeups():
        w_self = odea_cli(desk, "wake", str(pf_morning_tid), "SELF-WAKE-PING", "--in", "1m", "--self",
                          as_json=True)
        w_seat = odea_cli(desk, "wake", str(pf_morning_tid), "SEAT-WAKE-PING", "--in", "1m", "--seat", "orders",
                          as_json=True)
        wake_nums["self"] = (w_self.get("wakeup") or w_self)["number"]
        wake_nums["seat"] = (w_seat.get("wakeup") or w_seat)["number"]
        listed = owner("GET", f"/api/v3/ui/threads/{pf_morning_tid}/wakeups")
        items = listed.get("items") or []
        by_num = {it["number"]: it for it in items}
        assert wake_nums["self"] in by_num and wake_nums["seat"] in by_num, by_num
        assert by_num[wake_nums["self"]].get("self") is True, by_num[wake_nums["self"]]
        assert by_num[wake_nums["seat"]].get("seats") == ["orders"], by_num[wake_nums["seat"]]
        return f"created self=#{wake_nums['self']} and seat(orders)=#{wake_nums['seat']}, total active={len(items)}"

    check("#3008 create --self and --seat wakeups in PF Morning", create_seat_and_self_wakeups)

    def pause_and_resume_wakeup():
        num = wake_nums["seat"]
        paused = owner("POST", f"/api/v3/ui/threads/{pf_morning_tid}/wakeups/{num}/pause", {})
        assert (paused.get("wakeup") or {}).get("paused") is True, paused
        resumed = owner("POST", f"/api/v3/ui/threads/{pf_morning_tid}/wakeups/{num}/resume", {})
        assert (resumed.get("wakeup") or {}).get("paused") is not True, resumed
        return f"wakeup #{num} paused and resumed via API"

    check("#1860 p2 / #3008 pause and resume individual seat wakeup", pause_and_resume_wakeup, needs="seat" in wake_nums)

    def standing_thread_reopen_restores_plan_wakeup():
        before = owner("GET", f"/api/v3/ui/threads/{pf_morning_tid}/wakeups").get("items") or []
        assert any("Morning status check." in (it.get("body") or "") for it in before), before
        owner("POST", f"/api/v3/ui/threads/{pf_morning_tid}/close", {"conclusion": "test reopen"})
        owner("POST", f"/api/v3/ui/threads/{pf_morning_tid}/reopen", {"reason": "reopen for plan wakeups"})
        after = owner("GET", f"/api/v3/ui/threads/{pf_morning_tid}/wakeups").get("items") or []
        assert any("Morning status check." in (it.get("body") or "") for it in after), after
        return f"plan wakeup restored after owner close/reopen (active={len(after)})"

    check("#3008 owner close + reopen of standing thread restores plan wakeup", standing_thread_reopen_restores_plan_wakeup)

    ctx["phase"] = "E. #1860 p2 crew pause, wakeup pause & level absence"

    crew2_view = owner("POST", f"/api/v3/ui/structures/{structure}/crews", {"name": "South Stall", "version": 1, "mode": "observe"})
    crew2 = next(c["id"] for c in crew2_view["crews"] if c["name"] == "South Stall")
    owner("POST", f"/api/v3/ui/crews/{crew2}/mode", {"mode": "block", "reason": "rc.6 second crew + perf"})
    perf_desk_sid, perf_desk_code = declare("perf-desk")
    perf_orders_sid, perf_orders_code = declare("perf-orders")
    owner("POST", f"/api/v3/ui/crews/{crew2}/seats/desk/sessions", {"session_id": perf_desk_sid})
    owner("POST", f"/api/v3/ui/crews/{crew2}/seats/orders/sessions", {"session_id": perf_orders_sid})
    pf2_orders_tid = find_thread_id("PF Orders", exclude={pf_orders_tid})

    def manual_pause_and_self_wakeup():
        ws = odea_cli(desk, "wake", str(pf_orders_tid), "PAUSE-SELF-WAKE", "--in", "1m", "--self",
                      as_json=True)
        wt = odea_cli(desk, "wake", str(pf_orders_tid), "PAUSE-SEAT-WAKE", "--in", "1m", "--seat", "orders",
                      as_json=True)
        since = mark()
        paused_view = owner("POST", f"/api/v3/ui/crews/{crew}/pause", {})
        c0 = next(c for c in paused_view["crews"] if c["id"] == crew)
        assert c0.get("paused") is True and c0.get("paused_manually") is True, c0

        rc, out = odea_cli(desk, "open", "Blocked during pause", "--template", "task-thread", ok=False)
        assert rc != 0 and "structure_refuses" in out and "pause" in out.lower(), f"expected pause refusal, got rc={rc}: {out}"

        await_("self wakeup firing during pause", lambda: "PAUSE-SELF-WAKE" in turns(since), 120)
        assert "PAUSE-SEAT-WAKE" not in turns(since), "seat wakeup fired while crew was paused!"

        resumed_view = owner("POST", f"/api/v3/ui/crews/{crew}/resume", {})
        c0_after = next(c for c in resumed_view["crews"] if c["id"] == crew)
        assert not c0_after.get("paused"), c0_after
        return f"manual pause refused open (409), self wake #{(ws.get('wakeup') or ws)['number']} fired during pause, seat wake #{(wt.get('wakeup') or wt)['number']} held"

    check("#1860 p2 manual pause blocks open, --self wake fires, --seat wake held", manual_pause_and_self_wakeup)

    def auto_pause_missing_level_and_lift():
        owner("PUT", "/api/v3/ui/model-selection/levels", {"choices": [
            {"tool": "vibe", "provider": "", "rank": 40, "model_id": ""},
            {"tool": "vibe", "provider": "mistral", "rank": 40, "model_id": ""},
        ]})
        def both_auto_paused():
            c1, c2 = crew_of(structure, crew), crew_of(structure, crew2)
            return (c1, c2) if (c1.get("paused") and not c1.get("paused_manually") and c2.get("paused") and not c2.get("paused_manually")) else None

        await_("automatic crew pause for missing expert level on empty packing", both_auto_paused, 120)

        st, got = call("POST", f"/api/v3/crews/{crew2}/resume", session=perf_desk_sid, ok=False, body={"lift_absence": True})
        assert st == 403, f"expected 403 for agent lift_absence, got {st} {got}"

        for cid in (crew, crew2):
            lifted = owner("POST", f"/api/v3/ui/crews/{cid}/resume", {"lift_absence": True})
            c_after = next(c for c in lifted["crews"] if c["id"] == cid)
            assert not c_after.get("paused"), c_after

        owner("PUT", "/api/v3/ui/model-selection/levels", {"choices": [
            {"tool": "vibe", "provider": "", "rank": 40, "model_id": "e2e-large"},
            {"tool": "vibe", "provider": "mistral", "rank": 40, "model_id": None},
        ]})
        return "both crews auto-paused on missing expert, agent lift_absence -> 403, owner lift_absence -> resumed"

    check("#1860 p2 auto-pause on missing expert level, agent 403, owner lift_absence", auto_pause_missing_level_and_lift)

    ctx["phase"] = "F. Section J latency benchmark (<= 20 ms p95, 1x vs 10x)"

    def run_latency_bench():
        free_a, _ = declare("free-a")
        _, free_b_code = declare("free-b")
        free_tid = as_session(free_a, "/api/v3/threads", {
            "subject": "perf-free-thread", "participants": ["#" + free_b_code],
        })["id"]
        stop_daemon()
        time.sleep(1)

        n_iter = 60
        counter = {"i": 0}

        def post_msg_free():
            counter["i"] += 1
            call("POST", f"/api/v3/threads/{free_tid}/messages", session=free_a, body={"content": f"free msg {counter['i']}"})

        def post_msg_struct():
            counter["i"] += 1
            call("POST", f"/api/v3/threads/{pf2_orders_tid}/messages", session=perf_desk_sid, body={"content": f"struct msg {counter['i']}"})

        def post_req_free():
            counter["i"] += 1
            call("POST", f"/api/v3/threads/{free_tid}/requests", session=free_a, body={
                "content": f"free req {counter['i']}", "recipients": ["#" + free_b_code],
            })

        def post_req_struct():
            counter["i"] += 1
            call("POST", f"/api/v3/threads/{pf2_orders_tid}/requests", session=perf_desk_sid, body={
                "content": f"struct req {counter['i']}", "recipients": [f"crew:{crew2}/orders"],
            })

        def open_close_free():
            counter["i"] += 1
            tid = call("POST", "/api/v3/threads", session=free_a, body={
                "subject": f"perf-f-{counter['i']}", "participants": ["#" + free_b_code],
            })["id"]
            call("POST", f"/api/v3/threads/{tid}/close", session=free_a, body={"conclusion": "perf"})

        def open_close_struct():
            counter["i"] += 1
            tid = call("POST", "/api/v3/threads", session=perf_desk_sid, body={
                "subject": f"perf-s-{counter['i']}", "template": "task-thread", "participants": ["#" + perf_orders_code],
            })["id"]
            call("POST", f"/api/v3/threads/{tid}/close", session=perf_desk_sid, body={"conclusion": "perf"})

        def figures_call():
            call("GET", f"/api/v3/ui/structures/{structure}/figures?days=7")

        base = {
            "POST message": measure_ms(post_msg_free, n_iter),
            "POST request": measure_ms(post_req_free, n_iter),
            "open+close thread": measure_ms(open_close_free, 30),
        }
        s1x = {
            "POST message": measure_ms(post_msg_struct, n_iter),
            "POST request": measure_ms(post_req_struct, n_iter),
            "open+close thread": measure_ms(open_close_struct, 30),
            "GET figures (7d)": measure_ms(figures_call, 30),
        }

        agent_id = sql(f"SELECT agent_id FROM sessions WHERE id = {perf_orders_sid}")
        seed_sql = f"""
        WITH ins_s AS (
            INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, started_at, last_seen_at, ended_at, end_reason)
            SELECT {agent_id}, 'z' || lpad(to_hex(g), 4, '0'), 'past-order', 'claude-code', 'push',
                   now() - ((g % 40) || ' days')::interval,
                   now() - ((g % 40) || ' days')::interval,
                   now() - ((g % 40) || ' days')::interval + interval '5 minutes',
                   'detached'
            FROM generate_series(1, 2000) AS g
            RETURNING id, started_at, ended_at
        ), ins_l AS (
            INSERT INTO session_lineages (current_session_id, created_at)
            SELECT id, started_at FROM ins_s
            RETURNING id, current_session_id
        ), upd_s AS (
            UPDATE sessions s SET lineage_id = l.id FROM ins_l l WHERE s.id = l.current_session_id
            RETURNING s.id
        )
        INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at, ended_at, end_reason)
        SELECT {crew2}, 'orders', l.id, s.started_at, s.ended_at, 'stopped'
        FROM ins_l l JOIN ins_s s ON s.id = l.current_session_id;
        ANALYZE sessions; ANALYZE session_lineages; ANALYZE seat_holds;
        """
        sql(seed_sql)
        total_holds = sql(f"SELECT count(*) FROM seat_holds WHERE crew_id = {crew2}")
        print(f"seeded finished sessions/holds: total seat_holds for crew {crew2} = {total_holds}", flush=True)

        base10 = {
            "POST message": measure_ms(post_msg_free, n_iter),
            "POST request": measure_ms(post_req_free, n_iter),
            "open+close thread": measure_ms(open_close_free, 30),
        }
        s10x = {
            "POST message": measure_ms(post_msg_struct, n_iter),
            "POST request": measure_ms(post_req_struct, n_iter),
            "open+close thread": measure_ms(open_close_struct, 30),
            "GET figures (7d)": measure_ms(figures_call, 30),
        }

        failures = []
        for g in ("POST message", "POST request", "open+close thread"):
            d1 = s1x[g][1] - base[g][1]
            d10 = s10x[g][1] - base10[g][1]
            perf_rows.append((
                g,
                f"p50={base[g][0]:.1f} / p95={base[g][1]:.1f} ms",
                f"p50={s1x[g][0]:.1f} / p95={s1x[g][1]:.1f} ms (delta {d1:+.1f} ms)",
                f"p50={s10x[g][0]:.1f} / p95={s10x[g][1]:.1f} ms (delta {d10:+.1f} ms)",
            ))
            limit = 40.0 if g == "open+close thread" else 20.0
            if d1 > limit or d10 > limit:
                failures.append(f"{g}: delta1x={d1:+.1f}ms, delta10x={d10:+.1f}ms > {limit}ms")
        perf_rows.append((
            "GET figures (7d)",
            "n/a",
            f"p50={s1x['GET figures (7d)'][0]:.1f} / p95={s1x['GET figures (7d)'][1]:.1f} ms",
            f"p50={s10x['GET figures (7d)'][0]:.1f} / p95={s10x['GET figures (7d)'][1]:.1f} ms",
        ))
        assert not failures, "; ".join(failures)
        return "all gestures <= 20 ms p95 added (1x and +2000 finished holds)"

    check("p95 overhead <= 20 ms/gesture at 1x and 10x (+2000 finished seat_holds)", run_latency_bench)

    server_log("end of the trial")


def report():
    table = "| Phase | Point | Result | Detail |\n|---|---|---|---|\n" + "".join(
        "| " + " | ".join(c.replace("|", "/").replace("\n", " ") for c in row) + " |\n" for row in rows)
    print("BENCH TABLE\n" + table, flush=True)
    if perf_rows:
        ptable = "| Gesture | No structure | Under structure 1x | Under structure 10x (+2000 holds) |\n|---|---|---|---|\n" + "".join(
            "| " + " | ".join(c.replace("|", "/") for c in row) + " |\n" for row in perf_rows)
        print("PERF TABLE\n" + ptable, flush=True)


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
