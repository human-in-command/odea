"""Throwaway E2E trial for #3784 (automatic crew fill, partial/async launch_failed, empty crew + double-click). Never merged."""

from __future__ import annotations

import concurrent.futures
import json
import os
import re
import shlex
import subprocess
import sys
import tempfile
import time
import traceback
import urllib.error
import urllib.request
from pathlib import Path

VERSION = os.environ.get("ODEA_TRIAL_VERSION", "1.5.0-rc.7.trial")
REPOSITORY = "ghcr.io/human-in-command/odea"
BASE = "http://127.0.0.1:7820"
ROOT = Path(__file__).resolve().parents[2]
FAKES = ROOT / "tests/contract/fake-tool/bench"
ADMIN = {"login": "admin", "personal_code": "bench-admin-pass-2026"}

WORK = Path(tempfile.mkdtemp(prefix="bench-3784-"))
HOME = WORK / "home"
REPO = HOME / "work/demo"
REPO_CLI = HOME / "work/demo-cli"
ODEA = HOME / ".odea"
STATE = HOME / "fake-agent"
TURNS = STATE / "turns.log"
CONNECTOR_LOG = WORK / "connector.log"
VIBE_WRAP = ODEA / "bin/vibe-wrap"
VIBE_WRAP_OFF = ODEA / "bin/vibe-wrap.off"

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
    print(f"CLI(sid={agent['sid']}) {' '.join(map(str, args))} -> rc={rc} {combined.strip()[:450]}", flush=True)
    if ok and rc != 0:
        raise AssertionError(f"odea {' '.join(map(str, args))} -> rc={rc}: {combined[:450]}")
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
            raise AssertionError(f"still waiting for {what} ({str(got)[:250]})")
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
    try:
        await_("/readyz", probe, 180)
    except Exception:
        print("::group::docker compose ps + odea logs on startup failure")
        print(sh("docker", "compose", "ps", "-a", check=False))
        print(sh("docker", "compose", "logs", "--no-color", "--tail", "120", "odea", check=False))
        print("::endgroup::")
        raise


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


def first_turn_block(sid):
    text = turns()
    marker = f"--- turn start sid={sid} tool=vibe resumed=0\n"
    idx = text.find(marker)
    assert idx >= 0, f"first turn block not found for sid={sid}"
    end = text.find(f"turn end sid={sid}\n", idx)
    assert end >= 0, f"first turn end not found for sid={sid}"
    return text[idx:end]


def machine_view():
    for machine in call("GET", "/api/v3/machines")["machines"]:
        if machine["machine"] == ctx["machine"]:
            return machine
    raise AssertionError("machine not listed")


def sessions_of(role):
    return [(s["session_id"], s["code"]) for s in machine_view()["sessions"] if s.get("role") == role]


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
    for folder in (REPO, REPO_CLI, ODEA / "bin", STATE, HOME / ".vibe"):
        folder.mkdir(parents=True, exist_ok=True)
    for repo_dir in (REPO, REPO_CLI):
        sh("git", "init", "--quiet", str(repo_dir))
        sh("git", "-C", str(repo_dir), "-c", "user.name=e2e", "-c", "user.email=e2e@example.com",
           "commit", "--quiet", "--allow-empty", "-m", "init")
    (HOME / ".vibe/.env").write_text("MISTRAL_API_KEY=placeholder\n")
    VIBE_WRAP.write_text("#!/usr/bin/env bash\nexec " + shlex.quote(str(FAKES / "vibe")) + ' "$@"\n')
    VIBE_WRAP.chmod(0o755)
    ctx["machine"] = "bench-host"
    granted = call("POST", "/api/v3/enroll", {"machine": ctx["machine"], "account": "admin"}, anonymous=True)
    call("POST", f"/api/v3/admin/enrollments/{granted['user_code']}/approve", {})
    ctx["token"] = call("POST", "/api/v3/enroll/token", {"device_code": granted["device_code"]}, anonymous=True)["token"]
    (ODEA / "token").write_text(ctx["token"] + "\n")
    manifest = call("GET", "/api/v3/onboarding/agora/versions", anonymous=True)
    (ODEA / "config.json").write_text(json.dumps({
        "url": BASE, "token_file": str(ODEA / "token"), "publication_key": manifest["public_key"],
        "discovery": {"roots": [str(REPO.parent)]},
        "tools": {"vibe": {"binary": str(VIBE_WRAP), "models": ["e2e-small", "e2e-large"]}},
    }))


def choose():
    def declared():
        return any(i["tool"] == "vibe" and i.get("credential_missing") is not True for i in machine_view()["installations"])
    await_("the fake tool to be declared", declared)
    machine = machine_view()["id"]
    for kind, key in (("tool", "vibe"), ("root", str(REPO.parent)), ("repository", str(REPO)), ("repository", str(REPO_CLI))):
        call("POST", "/api/v3/ui/machines/choices", {"machine_id": machine, "kind": kind, "key": key, "state": "confirmed"})
    await_("the connector to apply the choices", lambda: re.search(
        r"owner choices applied .*: 1 tool\(s\), 1 root\(s\), .*2 project\(s\) enabled", CONNECTOR_LOG.read_text()))


def owner(method, path, body=None):
    status, got = call(method, path, body, ok=False)
    print(f"{method} {path} -> {status} {json.dumps(got, ensure_ascii=False, default=str)[:550]}", flush=True)
    assert status < 300, f"{method} {path} -> {status} {str(got)[:300]}"
    return got


def set_levels(standard="e2e-small", advanced="e2e-large", expert="e2e-large"):
    owner("PUT", "/api/v3/ui/model-selection/levels", {"choices": [
        {"tool": "vibe", "provider": "", "rank": 10, "model_id": ""},
        {"tool": "vibe", "provider": "", "rank": 20, "model_id": standard},
        {"tool": "vibe", "provider": "", "rank": 30, "model_id": advanced},
        {"tool": "vibe", "provider": "", "rank": 40, "model_id": expert},
    ]})


def get_crew(structure_id, crew_id):
    view = call("GET", f"/api/v3/ui/structures/{structure_id}")
    crew = next(c for c in view["crews"] if c["id"] == crew_id)
    return view, crew


def seated_ids(crew, seat_key):
    return [s["id"] for s in ((crew.get("seated") or {}).get(seat_key) or [])]


def attention_seats(view, crew_id, kind="seat_empty"):
    return sorted(a["seat"] for a in (view.get("attention") or []) if a.get("crew_id") == crew_id and a.get("kind") == kind)


def crew_standing_threads(crew_id):
    rows_sql = sql(f"SELECT plan_key, thread_id FROM crew_threads WHERE crew_id = {crew_id} AND plan_object = 'thread' ORDER BY plan_key")
    out = {}
    for line in rows_sql.splitlines():
        if "|" in line:
            k, v = line.split("|", 1)
            out[k] = int(v)
    return out


def thread_session_ids(thread_id):
    raw = sql(f"SELECT session_id FROM thread_participants WHERE thread_id = {thread_id} AND session_id IS NOT NULL ORDER BY session_id")
    return [int(x) for x in raw.splitlines() if x.strip()]


def plant_fair_plan(name="Plant Fair", include_auditor=False):
    seats = [
        {
            "key": "desk", "name": "Front desk", "brief": "Coordinate {name}.",
            "levels": {"highest": "advanced"}, "held_by": 1,
            "questions_owner": True, "answer_within": "2h", "sessions_end": "when_stopped",
        },
        {
            "key": "orders", "name": "Orders", "above": "desk", "brief": "Handle orders for {name}.",
            "levels": {"highest": "standard"}, "held_by": 2, "reinforce_at": 1,
            "questions_owner": False, "answer_within": "2h", "sessions_end": "when_delivered",
        },
        {
            "key": "packing", "name": "Packing", "above": "orders", "brief": "Pack orders for {name}.",
            "levels": {"lowest": "expert", "highest": "expert"}, "held_by": 1,
            "questions_owner": False, "answer_within": "2h", "sessions_end": "when_stopped",
        },
    ]
    threads = [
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
        },
    ]
    if include_auditor:
        seats.append({
            "key": "auditor", "name": "Auditor", "above": "desk", "brief": "Audit {name}.",
            "levels": {"lowest": "max", "highest": "max"}, "held_by": 1,
            "questions_owner": False, "answer_within": "2h", "sessions_end": "when_stopped",
        })
        threads[2]["participants"].append({"party": "seat", "seat": "auditor", "entry": "present", "woken_by_all": True})
    return {"name": name, "purpose": "Coordinate a neighborhood plant fair.", "plan": {"seats": seats, "threads": threads}}


def draft_plan_two_seats():
    return {
        "name": "Garden Draft",
        "purpose": "Simple two-seat draft for agent install test.",
        "plan": {
            "seats": [
                {
                    "key": "lead", "name": "Garden lead", "brief": "Lead {name}.",
                    "levels": {"highest": "advanced"}, "held_by": 1,
                    "questions_owner": True, "answer_within": "2h", "sessions_end": "when_stopped",
                },
                {
                    "key": "helper", "name": "Garden helper", "above": "lead", "brief": "Help {name}.",
                    "levels": {"highest": "standard"}, "held_by": 1,
                    "questions_owner": False, "answer_within": "2h", "sessions_end": "when_delivered",
                },
            ],
            "threads": [
                {
                    "key": "owner", "name": "Garden Owner", "goal": "Report.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "owner", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                    ],
                },
                {
                    "key": "work", "name": "Garden Work", "goal": "Coordinate.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "helper", "entry": "present", "woken_by_all": True},
                    ],
                },
            ],
        },
    }


def main():
    ctx["phase"] = "0. Setup #3784 trial instance"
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
    set_levels("e2e-small", "e2e-large", "e2e-large")

    demo_repo_id = owner("POST", "/api/v3/ui/projects", {
        "display_name": "demo", "remote": "git@example.test:bench/demo.git", "role": "Bench demo repository",
    })["id"]
    owner("POST", "/api/v3/ui/projects", {
        "display_name": "demo-cli", "remote": "git@example.test:bench/demo-cli.git", "role": "Bench CLI repository",
    })

    pf = owner("POST", "/api/v3/ui/structures", plant_fair_plan("Plant Fair", include_auditor=False))
    pf_id = pf["id"]
    owner("POST", f"/api/v3/ui/structures/{pf_id}/versions/1/validate", {"validated_version": 0})

    ctx["phase"] = "Case 1. Complete auto-fill in observe mode (with project)"
    c1_state: dict = {}

    def case1_install_and_arrive():
        since = mark()
        inst = owner("POST", f"/api/v3/ui/structures/{pf_id}/crews", {
            "name": "North Stall", "version": 1, "mode": "observe", "repository_id": demo_repo_id,
        })
        crew1 = inst["crews"][0]["id"]
        c1_state["crew"] = crew1
        fill = inst.get("fill")
        assert fill and fill["crew_id"] == crew1, f"missing fill in install response: {fill}"
        seats = fill["seats"]
        keys = [s["seat"] for s in seats]
        assert keys == ["desk", "orders", "packing"], f"expected topological order [desk, orders, packing], got {keys}"
        assert all(s["status"] == "launched" and s.get("action_id", 0) > 0 for s in seats), seats
        aids = [s["action_id"] for s in seats]
        assert aids[0] < aids[1] < aids[2], f"expected strictly increasing action_ids desk<orders<packing, got {aids}"

        def all_arrived():
            view, c = get_crew(pf_id, crew1)
            d = seated_ids(c, "desk")
            o = seated_ids(c, "orders")
            p = seated_ids(c, "packing")
            if len(d) == 1 and len(o) == 1 and len(p) == 1:
                if all(f"turn end sid={sid}\n" in turns(since) for sid in (d[0], o[0], p[0])):
                    return view, c, d[0], o[0], p[0]
            return None

        view, crew_obj, d_sid, o_sid, p_sid = await_("all 3 North Stall sessions to arrive and finish turn 1", all_arrived, 150)
        c1_state.update({"desk": d_sid, "orders": o_sid, "packing": p_sid})
        assert (crew_obj.get("empty_seats") or 0) == 0, f"expected empty_seats=0, got {crew_obj}"
        assert attention_seats(view, crew1) == [], f"unexpected seat_empty alerts: {view.get('attention')}"

        origins = sql(f"SELECT plan_object || '|' || plan_key || '|' || plan_constraint || '|' || COALESCE(calling_request_id::text, 'NULL') FROM crew_launches WHERE crew_id = {crew1} ORDER BY action_id")
        lines = [ln for ln in origins.splitlines() if ln.strip()]
        assert lines == [
            "seat|desk|held_by|NULL",
            "seat|orders|held_by|NULL",
            "seat|packing|held_by|NULL",
        ], f"unexpected crew_launches origins: {lines}"
        return f"crew={crew1} top-down actions={aids} sids={[d_sid, o_sid, p_sid]} origins=held_by/NULL"

    check("Install validated structure in observe launches 1/seat top-down with held_by origin", case1_install_and_arrive)

    def case1_threads_silent_and_sheets():
        crew1 = c1_state["crew"]
        d_sid, o_sid, p_sid = c1_state["desk"], c1_state["orders"], c1_state["packing"]
        st = crew_standing_threads(crew1)
        c1_state["threads"] = st
        assert set(st.keys()) == {"owner", "orders-day", "morning"}, st
        assert d_sid in thread_session_ids(st["owner"]), thread_session_ids(st["owner"])
        orders_day_parts = thread_session_ids(st["orders-day"])
        assert {d_sid, o_sid, p_sid}.issubset(set(orders_day_parts)), orders_day_parts
        morning_parts = thread_session_ids(st["morning"])
        assert {d_sid, o_sid}.issubset(set(morning_parts)), morning_parts

        posted = int(sql(f"SELECT count(*) FROM messages WHERE author_session IN ({d_sid}, {o_sid}, {p_sid}) AND kind IN ('message', 'request')"))
        assert posted == 0, f"expected 0 messages posted on silent first turn, got {posted}"

        all_turns = turns()
        assert "your role could not be set" not in all_turns.lower(), "role failure found in turns.log"

        d_block = first_turn_block(d_sid)
        o_block = first_turn_block(o_sid)
        p_block = first_turn_block(p_sid)
        for label, blk in (("desk", d_block), ("orders", o_block), ("packing", p_block)):
            assert "goes through Odea" not in blk, f"{label} welcome still mentions 'goes through Odea'"
            assert "say so in one line in your threads" not in blk, f"{label} welcome still asks to post"
            assert "do not post in any thread to announce your arrival" in blk, f"{label} missing silent brief"

        assert 'Under you: "Orders" (--seat orders).' in d_block, f"desk missing Under you line"
        assert "then stay listening until you are stopped." in d_block, f"desk missing when_stopped finishing line"
        assert 'Under you: "Packing" (--seat packing).' in o_block, f"orders missing Under you line"
        assert "once your work is delivered, your session ends." in o_block, f"orders missing when_delivered finishing line"
        assert 'Above you: "Front desk"' in o_block and "turn to Bench Admin" not in o_block, f"orders Above you wrong"
        assert 'Above you: "Orders"' in p_block and "turn to Bench Admin" not in p_block, f"packing Above you wrong"

        sessions_by_id = {s["session_id"]: s for s in machine_view()["sessions"]}
        assert sessions_by_id[d_sid].get("role") == "Front desk", sessions_by_id[d_sid]
        assert sessions_by_id[o_sid].get("role") == "Orders", sessions_by_id[o_sid]
        assert sessions_by_id[p_sid].get("role") == "Packing", sessions_by_id[p_sid]
        return "all 3 seated in standing threads, 0 msgs on turn 1, roles+Under you+Above you+Finishing verified"

    check("Standing threads, silent first turn, roles, Under you/Above you & no 'goes through Odea'", case1_threads_silent_and_sheets, needs="desk" in c1_state)

    def case1_reinforcement_observe_option_a():
        crew1 = c1_state["crew"]
        d_sid = c1_state["desk"]
        d_code = next(s["code"] for s in machine_view()["sessions"] if s["session_id"] == d_sid)
        ctrl_tid = owner("POST", "/api/v3/threads", {"subject": "ctrl-c1-desk", "participants": ["#" + d_code]})["id"]
        desk_agent = {"sid": d_sid, "code": d_code, "thread": ctrl_tid}
        orders_tid = c1_state["threads"]["orders-day"]
        odea_cli(desk_agent, "request", str(orders_tid), "--to", f"crew:{crew1}/orders", stdin="Observe req 1", as_json=True)
        odea_cli(desk_agent, "request", str(orders_tid), "--to", f"crew:{crew1}/orders", stdin="Observe req 2", as_json=True)
        time.sleep(8)
        _, crew_obj = get_crew(pf_id, crew1)
        assert len(seated_ids(crew_obj, "orders")) == 1, f"reinforcement must not auto-launch in observe: {crew_obj}"
        return "2 open requests in observe kept orders at 1 holder (Option A)"

    check("Observe mode keeps reinforcement observe-only (Option A)", case1_reinforcement_observe_option_a, needs="threads" in c1_state)

    ctx["phase"] = "Case 2. Partial failure, pause, mandatory async launch_failed & retry"
    c2_state: dict = {}

    pfp = owner("POST", "/api/v3/ui/structures", plant_fair_plan("Plant Fair Partial", include_auditor=True))
    pfp_id = pfp["id"]
    owner("POST", f"/api/v3/ui/structures/{pfp_id}/versions/1/validate", {"validated_version": 0})

    def case2_sync_partial_and_pause():
        set_levels("e2e-small", "e2e-large", "")
        since = mark()
        inst = owner("POST", f"/api/v3/ui/structures/{pfp_id}/crews", {
            "name": "South Stall", "version": 1, "mode": "observe", "repository_id": demo_repo_id,
        })
        crew2 = inst["crews"][0]["id"]
        c2_state["crew"] = crew2
        by_seat = {s["seat"]: s for s in (inst.get("fill") or {}).get("seats") or []}
        assert by_seat["desk"]["status"] == "launched", by_seat
        assert by_seat["orders"]["status"] == "launched", by_seat
        assert by_seat["packing"]["status"] == "failed" and by_seat["packing"]["reason"] == "no_agent", by_seat
        assert by_seat["auditor"]["status"] == "failed" and by_seat["auditor"]["reason"] == "level_max", by_seat

        def two_arrived():
            view, c = get_crew(pfp_id, crew2)
            d, o = seated_ids(c, "desk"), seated_ids(c, "orders")
            if len(d) == 1 and len(o) == 1 and all(f"turn end sid={sid}\n" in turns(since) for sid in (d[0], o[0])):
                return view, c, d[0], o[0]
            return None

        view, crew_obj, d_sid, o_sid = await_("South Stall desk+orders to arrive", two_arrived, 150)
        c2_state.update({"desk": d_sid, "orders": o_sid})
        assert crew_obj.get("empty_seats") == 2, f"expected empty_seats=2, got {crew_obj}"
        assert attention_seats(view, crew2) == ["auditor", "packing"], f"expected seat_empty for [auditor, packing], got {view.get('attention')}"
        posted = int(sql(f"SELECT count(*) FROM messages WHERE author_session IN ({d_sid}, {o_sid}) AND kind IN ('message', 'request')"))
        assert posted == 0, f"expected 0 msgs from South Stall desk+orders, got {posted}"

        owner("POST", f"/api/v3/ui/crews/{crew2}/mode", {"mode": "block", "reason": "Switch to block to verify pause blocks fill"})
        owner("POST", f"/api/v3/ui/crews/{crew2}/pause", {})
        st, got = call("POST", f"/api/v3/ui/crews/{crew2}/fill", {}, ok=False)
        assert st == 409 and got.get("error") == "structure_refuses", f"expected 409 structure_refuses on paused fill, got {st} {got}"
        owner("POST", f"/api/v3/ui/crews/{crew2}/resume", {})
        return f"crew={crew2}: desk+orders arrived (0 msgs), packing=no_agent, auditor=level_max, empty_seats=2, paused fill=409"

    check("Partial sync failure holds install, reports closed reasons + Attention, pause blocks fill (409)", case2_sync_partial_and_pause)

    def case2_async_launch_failed_and_retry():
        crew2 = c2_state["crew"]
        set_levels("e2e-small", "e2e-large", "e2e-large")
        try:
            VIBE_WRAP.rename(VIBE_WRAP_OFF)
            res = owner("POST", f"/api/v3/ui/crews/{crew2}/fill", {})
            by_seat = {s["seat"]: s for s in (res.get("fill") or {}).get("seats") or []}
            assert set(by_seat.keys()) == {"packing", "auditor"}, f"expected only empty seats tried, got {by_seat}"
            assert by_seat["packing"]["status"] == "launched" and by_seat["packing"]["action_id"] > 0, by_seat
            assert by_seat["auditor"]["status"] == "failed" and by_seat["auditor"]["reason"] == "level_max", by_seat
            failed_aid = by_seat["packing"]["action_id"]

            def freed():
                act_state = sql(f"SELECT state FROM actions WHERE id = {failed_aid}")
                hold = sql(f"SELECT COALESCE(end_reason, '') || '|' || CASE WHEN ended_at IS NOT NULL THEN 'ended' ELSE 'open' END FROM seat_holds WHERE crew_id = {crew2} AND seat_key = 'packing' AND action_id = {failed_aid}")
                view, c = get_crew(pfp_id, crew2)
                holders = c.get("holders") or {}
                if act_state in ("rejected", "failed") and hold == "launch_failed|ended" and holders.get("packing", 0) == 0:
                    if "packing" in attention_seats(view, crew2):
                        return act_state, c.get("empty_seats"), attention_seats(view, crew2)
                return None

            act_state, empty_cnt, att = await_("connector async rejection -> seat_hold launch_failed + Attention", freed, 90)
        finally:
            if VIBE_WRAP_OFF.exists() and not VIBE_WRAP.exists():
                VIBE_WRAP_OFF.rename(VIBE_WRAP)

        await_("vibe available after restore", lambda: any(
            i["tool"] == "vibe" and i.get("credential_missing") is not True for i in machine_view()["installations"]), 60)
        since = mark()
        retry = owner("POST", f"/api/v3/ui/crews/{crew2}/fill", {})
        by_seat2 = {s["seat"]: s for s in (retry.get("fill") or {}).get("seats") or []}
        assert set(by_seat2.keys()) == {"packing", "auditor"}, by_seat2
        assert by_seat2["packing"]["status"] == "launched" and by_seat2["packing"]["action_id"] != failed_aid, by_seat2
        assert by_seat2["auditor"]["status"] == "failed" and by_seat2["auditor"]["reason"] == "level_max", by_seat2

        def packing_arrived():
            view, c = get_crew(pfp_id, crew2)
            p = seated_ids(c, "packing")
            if len(p) == 1 and f"turn end sid={p[0]}\n" in turns(since):
                return view, c, p[0]
            return None

        view_after, crew_after, p_sid = await_("retried packing to arrive", packing_arrived, 120)
        assert seated_ids(crew_after, "desk") == [c2_state["desk"]], crew_after
        assert seated_ids(crew_after, "orders") == [c2_state["orders"]], crew_after
        assert crew_after.get("empty_seats") == 1, crew_after
        assert attention_seats(view_after, crew2) == ["auditor"], view_after.get("attention")
        st2 = crew_standing_threads(crew2)
        assert p_sid in thread_session_ids(st2["orders-day"]), thread_session_ids(st2["orders-day"])
        posted = int(sql(f"SELECT count(*) FROM messages WHERE author_session = {p_sid} AND kind IN ('message', 'request')"))
        assert posted == 0, f"expected 0 msgs from retried packing, got {posted}"
        return f"async action #{failed_aid}->{act_state}, freed launch_failed (empty={empty_cnt}, att={att}), retry fill->packing sid={p_sid} arrived, 0 dup"

    check("Mandatory async launch_failed frees seat_hold immediately + Attention + fill button retry succeeds", case2_async_launch_failed_and_retry, needs="crew" in c2_state)

    outsider = launch("e2e-outsider", model="e2e-small")

    def case2_cli_validated_install_summary():
        since = mark()
        out = odea_cli(outsider, "crew", "install", str(pfp_id), "--version", "1", "--name", "CLI Partial", "--project", "demo-cli")
        assert "Seats started:" in out and "desk" in out and "orders" in out and "packing" in out, out
        assert "Seats left empty:" in out and "auditor" in out and "max" in out.lower(), out
        view_cli = call("GET", f"/api/v3/ui/structures/{pfp_id}")
        cli_crew = next(c["id"] for c in view_cli["crews"] if c["name"] == "CLI Partial")

        def cli_arrived():
            _, c = get_crew(pfp_id, cli_crew)
            d, o, p = seated_ids(c, "desk"), seated_ids(c, "orders"), seated_ids(c, "packing")
            if len(d) == 1 and len(o) == 1 and len(p) == 1:
                if all(f"turn end sid={sid}\n" in turns(since) for sid in (d[0], o[0], p[0])):
                    return d[0], o[0], p[0]
            return None

        sids = await_("CLI Partial 3 sessions to arrive on demo-cli", cli_arrived, 150)
        return f"odea crew install --project demo-cli reported started+empty and arrived sids={list(sids)}"

    check("Agent odea crew install --project on validated structure reports started/empty and arrives", case2_cli_validated_install_summary)

    ctx["phase"] = "Case 3. Already-installed empty crew (prod #1) & idempotent double-click"

    def case3a_agent_draft_stays_empty():
        created = odea_cli(outsider, "structure", "new", stdin=json.dumps(draft_plan_two_seats()), as_json=True)
        draft_id = created["id"]
        out = odea_cli(outsider, "crew", "install", str(draft_id), "--version", "1", "--name", "Draft Stall")
        assert "No agent was started: this draft crew stays empty until the owner fills it." in out, out
        view = owner("GET", f"/api/v3/ui/structures/{draft_id}")
        crew_obj = view["crews"][0]
        assert crew_obj.get("empty_seats") == 2, crew_obj
        holds = int(sql(f"SELECT count(*) FROM seat_holds WHERE crew_id = {crew_obj['id']}"))
        assert holds == 0, f"expected 0 seat_holds on agent draft install, got {holds}"
        assert attention_seats(view, crew_obj["id"]) == ["helper", "lead"], view.get("attention")
        return f"draft #{draft_id} crew #{crew_obj['id']} installed empty (0 holds, empty_seats=2, Attention=[helper, lead])"

    check("Agent draft install stays empty (0 sessions) with explicit text + Attention", case3a_agent_draft_stays_empty)

    def case3b_empty_prod_crew_double_click_fill():
        set_levels("", "", "")
        inst = owner("POST", f"/api/v3/ui/structures/{pf_id}/crews", {
            "name": "Empty Prod Stall", "version": 1, "mode": "observe", "repository_id": demo_repo_id,
        })
        empty_crew = next(c["id"] for c in inst["crews"] if c["name"] == "Empty Prod Stall")
        threads_before = crew_standing_threads(empty_crew)
        view0, crew0 = get_crew(pf_id, empty_crew)
        assert crew0.get("empty_seats") == 3, crew0
        assert int(sql(f"SELECT count(*) FROM seat_holds WHERE crew_id = {empty_crew} AND ended_at IS NULL")) == 0
        assert attention_seats(view0, empty_crew) == ["desk", "orders", "packing"], view0.get("attention")

        set_levels("e2e-small", "e2e-large", "e2e-large")
        since = mark()

        def do_fill():
            return call("POST", f"/api/v3/ui/crews/{empty_crew}/fill", {}, ok=False)

        with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
            f1 = pool.submit(do_fill)
            f2 = pool.submit(do_fill)
            r1, r2 = f1.result(), f2.result()
        r3 = do_fill()

        for idx, (st, body) in enumerate((r1, r2, r3), start=1):
            assert st == 200, f"fill #{idx} returned {st} {body}"

        launched = []
        for _, body in (r1, r2, r3):
            for s in ((body.get("fill") or {}).get("seats") or []):
                if s["status"] == "launched":
                    launched.append((s["seat"], s["action_id"]))
        assert len(launched) == 3, f"expected exactly 3 total launches across concurrent double-click + 3rd click, got {launched}"
        assert {k for k, _ in launched} == {"desk", "orders", "packing"}, launched

        open_holds = int(sql(f"SELECT count(*) FROM seat_holds WHERE crew_id = {empty_crew} AND ended_at IS NULL"))
        assert open_holds == 3, f"expected exactly 3 open seat_holds (0 duplicates), got {open_holds}"
        assert crew_standing_threads(empty_crew) == threads_before, "standing threads changed on fill!"

        def all_three():
            view, c = get_crew(pf_id, empty_crew)
            d, o, p = seated_ids(c, "desk"), seated_ids(c, "orders"), seated_ids(c, "packing")
            if len(d) == 1 and len(o) == 1 and len(p) == 1:
                if all(f"turn end sid={sid}\n" in turns(since) for sid in (d[0], o[0], p[0])):
                    return view, c, d[0], o[0], p[0]
            return None

        view_end, crew_end, d_sid, o_sid, p_sid = await_("Empty Prod Stall all 3 sessions to arrive", all_three, 150)
        assert (crew_end.get("empty_seats") or 0) == 0, crew_end
        assert attention_seats(view_end, empty_crew) == [], view_end.get("attention")
        posted = int(sql(f"SELECT count(*) FROM messages WHERE author_session IN ({d_sid}, {o_sid}, {p_sid}) AND kind IN ('message', 'request')"))
        assert posted == 0, f"expected 0 msgs from filled Empty Prod Stall, got {posted}"

        noop = owner("POST", f"/api/v3/ui/crews/{empty_crew}/fill", {})
        assert (noop.get("fill") or {}).get("seats") == [], f"expected empty seats list on full crew fill, got {noop.get('fill')}"
        return f"crew #{empty_crew} 100% empty alerted [desk,orders,packing], concurrent 2x+3rd fill -> exactly 3 launches (0 dup), arrived silent, full fill=no-op"

    check("100% empty crew alerted in Attention, concurrent double-click fill launches 1/seat (0 dup) without reinstall", case3b_empty_prod_crew_double_click_fill)

    ctx["phase"] = "Case 4. Crew without repository_id reports no_project with 0 actions"

    def case4_no_project_ui_and_cli():
        actions_before = int(sql("SELECT count(*) FROM actions WHERE type = 'odea/host.session.spawn'"))
        conn_before = CONNECTOR_LOG.read_text() if CONNECTOR_LOG.exists() else ""

        inst = owner("POST", f"/api/v3/ui/structures/{pf_id}/crews", {"name": "No Project Stall", "version": 1, "mode": "observe"})
        no_proj_crew = next(c["id"] for c in inst["crews"] if c["name"] == "No Project Stall")
        seats1 = (inst.get("fill") or {}).get("seats") or []
        assert [(s["seat"], s["status"], s.get("reason")) for s in seats1] == [
            ("desk", "failed", "no_project"),
            ("orders", "failed", "no_project"),
            ("packing", "failed", "no_project"),
        ], f"unexpected install fill for no-project crew: {seats1}"

        fill_again = owner("POST", f"/api/v3/ui/crews/{no_proj_crew}/fill", {})
        seats2 = (fill_again.get("fill") or {}).get("seats") or []
        assert [(s["seat"], s["status"], s.get("reason")) for s in seats2] == [
            ("desk", "failed", "no_project"),
            ("orders", "failed", "no_project"),
            ("packing", "failed", "no_project"),
        ], f"unexpected retry fill for no-project crew: {seats2}"

        view_np, crew_np = get_crew(pf_id, no_proj_crew)
        assert crew_np.get("empty_seats") == 3, crew_np
        assert attention_seats(view_np, no_proj_crew) == ["desk", "orders", "packing"], view_np.get("attention")
        assert int(sql(f"SELECT count(*) FROM seat_holds WHERE crew_id = {no_proj_crew}")) == 0

        cli_out = odea_cli(outsider, "crew", "install", str(pf_id), "--version", "1", "--name", "CLI No Project")
        assert "Seats started:" not in cli_out, cli_out
        assert "Seats left empty:" in cli_out and "no project chosen for this crew" in cli_out, cli_out
        for seat_key in ("desk", "orders", "packing"):
            assert seat_key in cli_out, cli_out

        time.sleep(2)
        actions_after = int(sql("SELECT count(*) FROM actions WHERE type = 'odea/host.session.spawn'"))
        assert actions_after == actions_before, f"expected 0 new actions for no_project crews, got {actions_after - actions_before}"
        conn_delta = (CONNECTOR_LOG.read_text() if CONNECTOR_LOG.exists() else "")[len(conn_before):]
        assert "rejected" not in conn_delta, f"unexpected connector rejection during no_project case: {conn_delta}"
        return f"UI crew #{no_proj_crew} + CLI crew: all seats failed/no_project, 0 actions queued, 0 connector rejections"

    check("Crew without repository_id (UI install, fill, and agent CLI) returns no_project with 0 actions and 0 connector rejections", case4_no_project_ui_and_cli)

    server_log("end of the trial")


def report():
    table = "| Phase | Point | Result | Detail |\n|---|---|---|---|\n" + "".join(
        "| " + " | ".join(c.replace("|", "/").replace("\n", " ") for c in row) + " |\n" for row in rows)
    print("BENCH TABLE\n" + table, flush=True)


if __name__ == "__main__":
    failed = False
    try:
        main()
    except Exception:
        failed = True
        traceback.print_exc()
    finally:
        stop_daemon()
        report()
        for label, path in (("connector", CONNECTOR_LOG), ("tool turns", TURNS)):
            print(f"::group::{label}")
            print(path.read_text()[-60000:] if path.exists() else "(missing)")
            print("::endgroup::")
        server_log("end")
        sh("docker", "compose", "down", "-v", check=False)
    sys.exit(1 if failed or any(r[2] == "FAILS" for r in rows) else 0)
