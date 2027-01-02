"""Throwaway E2E trial for #3788 (clean crew dissolution, factual removal preview, cancel waiting, 1-crew archive bridge). Never merged."""

from __future__ import annotations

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

WORK = Path(tempfile.mkdtemp(prefix="bench-3788-"))
HOME = WORK / "home"
REPO = HOME / "work/demo"
ODEA = HOME / ".odea"
STATE = HOME / "fake-agent"
TURNS = STATE / "turns.log"
CONNECTOR_LOG = WORK / "connector.log"
VIBE_WRAP = ODEA / "bin/vibe-wrap"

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


def machine_view():
    for machine in call("GET", "/api/v3/machines")["machines"]:
        if machine["machine"] == ctx["machine"]:
            return machine
    raise AssertionError("machine not listed")


def session_code(sid):
    for s in machine_view()["sessions"]:
        if s["session_id"] == sid:
            return s["code"]
    raise AssertionError(f"session {sid} not found on machine")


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


def ctrl_agent_for(sid, label):
    code = session_code(sid)
    tid = owner("POST", "/api/v3/threads", {"subject": f"ctrl-{label}", "participants": ["#" + code]})["id"]
    return {"sid": sid, "code": code, "thread": tid}


def setup_machine():
    for folder in (REPO, ODEA / "bin", STATE, HOME / ".vibe"):
        folder.mkdir(parents=True, exist_ok=True)
    sh("git", "init", "--quiet", str(REPO))
    sh("git", "-C", str(REPO), "-c", "user.name=e2e", "-c", "user.email=e2e@example.com",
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
    for kind, key in (("tool", "vibe"), ("root", str(REPO.parent)), ("repository", str(REPO))):
        call("POST", "/api/v3/ui/machines/choices", {"machine_id": machine, "kind": kind, "key": key, "state": "confirmed"})
    await_("the connector to apply the choices", lambda: re.search(
        r"owner choices applied .*: 1 tool\(s\), 1 root\(s\), .*1 project\(s\) enabled", CONNECTOR_LOG.read_text()))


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


def crew_standing_threads(crew_id):
    rows_sql = sql(f"SELECT plan_key, thread_id FROM crew_threads WHERE crew_id = {crew_id} AND plan_object = 'thread' AND left_plan_at IS NULL ORDER BY plan_key")
    out = {}
    for line in rows_sql.splitlines():
        if "|" in line:
            k, v = line.split("|", 1)
            out[k] = int(v)
    return out


def thread_wakeup_by_id(tid, wid):
    items = call("GET", f"/api/v3/threads/{tid}/wakeups?all=true").get("items") or []
    for item in items:
        if item.get("id") == wid:
            return item
    raise AssertionError(f"wakeup {wid} not found in thread {tid}: {items}")


def crew_plan_wakeups(crew_id):
    rows_sql = sql(f"SELECT w.id, w.thread_id FROM wakeups w JOIN crew_wakeups cw ON cw.wakeup_id = w.id WHERE cw.crew_id = {crew_id} ORDER BY w.id")
    by_tid = {}
    out = []
    for line in rows_sql.splitlines():
        if "|" in line:
            wid_s, tid_s = line.split("|", 1)
            wid, tid = int(wid_s), int(tid_s)
            if tid not in by_tid:
                by_tid[tid] = {it["id"]: it for it in (call("GET", f"/api/v3/threads/{tid}/wakeups?all=true").get("items") or [])}
            assert wid in by_tid[tid], f"plan wakeup {wid} missing from GET /threads/{tid}/wakeups?all=true"
            out.append(by_tid[tid][wid])
    return out


def link_thread_to_crew(crew_id, thread_key, thread_id):
    card = owner("GET", f"/api/v3/ui/crews/{crew_id}/threads/{thread_key}/link?thread_id={thread_id}")
    readers = [{"party": r["party"], **({"seat": r["seat"]} if r.get("seat") else {})} for r in (card.get("readers") or [])]
    participants = [p["id"] for p in (card.get("participants") or [])]
    return owner("POST", f"/api/v3/ui/crews/{crew_id}/threads/{thread_key}/link", {
        "thread_id": card["thread_id"],
        "structure_id": card["structure_id"],
        "version": card["version"],
        "readers": readers,
        "participants": participants,
        "lost_invitations": card["lost_invitations"],
    })


def create_ready_handbook_doc():
    tid = owner("POST", "/api/v3/threads", {"subject": "Harbor Reference Docs"})["id"]
    deck = owner("POST", f"/api/v3/threads/{tid}/decks", {
        "title": "Harbor Handbook", "audience": "agents", "state": "draft",
    })
    did = deck["id"]
    owner("POST", f"/api/v3/threads/{tid}/decks/{did}/blocks", {
        "type": "text", "content": "Keep harbor docks clear and log all shifts.",
    })
    if deck.get("state") != "ready":
        owner("POST", f"/api/v3/threads/{tid}/decks/{did}/ready", {})
    return did


def harbor_watch_plan(doc_id):
    return {
        "name": "Harbor Watch",
        "purpose": "Operate harbor watch shifts and incident tracking.",
        "documents": {"handbook": doc_id},
        "plan": {
            "seats": [
                {
                    "key": "lead", "name": "Harbor lead", "brief": "Lead {name}.",
                    "levels": {"highest": "advanced"}, "held_by": 1,
                    "opens_threads": {"total": 3, "templates": [{"template": "incident", "at_most": 3}]},
                    "questions_owner": True, "answer_within": "2h", "sessions_end": "when_stopped",
                },
                {
                    "key": "watch", "name": "Watch", "above": "lead", "brief": "Keep watch for {name}.",
                    "levels": {"highest": "standard"}, "held_by": 2,
                    "questions_owner": False, "answer_within": "2h", "sessions_end": "when_stopped",
                },
                {
                    "key": "dock", "name": "Dock", "above": "watch", "brief": "Manage dock for {name}.",
                    "levels": {"highest": "standard"}, "held_by": 1,
                    "questions_owner": False, "answer_within": "2h", "sessions_end": "when_stopped",
                },
            ],
            "threads": [
                {
                    "key": "owner", "name": "HW Owner", "goal": "Report to owner.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "owner", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                    ],
                    "wakeups": [{"every": "1h", "seats": ["lead"], "text": "Hourly owner check"}],
                },
                {
                    "key": "ops", "name": "HW Ops", "goal": "Coordinate shift operations.", "end": {"kind": "never"},
                    "documents": ["handbook"],
                    "participants": [
                        {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "watch", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "dock", "entry": "present", "woken_by_all": True},
                    ],
                    "wakeups": [{"every": "1h", "seats": ["watch"], "text": "Hourly ops pulse"}],
                },
                {
                    "key": "archive-log", "name": "HW Log", "goal": "Shared harbor log.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "watch", "entry": "present", "woken_by_all": True},
                    ],
                },
            ],
            "templates": [
                {
                    "key": "incident", "name": "HW Incident", "goal": "Track a harbor incident.", "end": {"kind": "freely"},
                    "participants": [
                        {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "watch", "entry": "present", "woken_by_all": True},
                    ],
                },
            ],
        },
    }


def bridge_plan():
    return {
        "name": "Bridge Harbor",
        "purpose": "Two-seat structure for 1-crew archive bridge test.",
        "plan": {
            "seats": [
                {
                    "key": "lead", "name": "Bridge lead", "brief": "Lead {name}.",
                    "levels": {"highest": "advanced"}, "held_by": 1,
                    "questions_owner": True, "answer_within": "2h", "sessions_end": "when_stopped",
                },
                {
                    "key": "helper", "name": "Bridge helper", "above": "lead", "brief": "Help {name}.",
                    "levels": {"highest": "standard"}, "held_by": 1,
                    "questions_owner": False, "answer_within": "2h", "sessions_end": "when_stopped",
                },
            ],
            "threads": [
                {
                    "key": "owner", "name": "Bridge Owner", "goal": "Report.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "owner", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                    ],
                },
                {
                    "key": "ops", "name": "Bridge Ops", "goal": "Operate.", "end": {"kind": "never"},
                    "participants": [
                        {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                        {"party": "seat", "seat": "helper", "entry": "present", "woken_by_all": True},
                    ],
                },
            ],
        },
    }


def wait_sessions_terminated(sids, label):
    sid_list = ",".join(str(x) for x in sids)
    def all_done():
        ended = int(sql(f"SELECT count(*) FROM sessions WHERE id IN ({sid_list}) AND ended_at IS NOT NULL"))
        term_acts = int(sql(f"SELECT count(*) FROM actions WHERE target_session_id IN ({sid_list}) AND type = 'odea/session.terminate' AND state = 'done'"))
        if ended == len(sids) and term_acts == len(sids):
            return ended, term_acts
        return None
    return await_(f"connector to terminate {label} ({sids})", all_done, 90)


def main():
    ctx["phase"] = "0. Setup #3788 trial instance"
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
    handbook_doc_id = create_ready_handbook_doc()
    hw = owner("POST", "/api/v3/ui/structures", harbor_watch_plan(handbook_doc_id))
    hw_id = hw["id"]
    owner("POST", f"/api/v3/ui/structures/{hw_id}/versions/1/validate", {"validated_version": 0})

    outsider = launch("e2e-outsider", model="e2e-small")
    manual_watch = launch("manual-watch", model="e2e-small")

    ctx["phase"] = "Case 1. Factual removal-preview & For You card"
    c1: dict = {}

    def case1a_factual_preview():
        since = mark()
        inst = owner("POST", f"/api/v3/ui/structures/{hw_id}/crews", {
            "name": "North Harbor", "version": 1, "mode": "block", "repository_id": demo_repo_id,
        })
        crew1 = inst["crews"][0]["id"]
        c1["crew"] = crew1

        def all_arrived():
            _, c = get_crew(hw_id, crew1)
            l, w, d = seated_ids(c, "lead"), seated_ids(c, "watch"), seated_ids(c, "dock")
            if len(l) == 1 and len(w) == 1 and len(d) == 1:
                if all(f"turn end sid={sid}\n" in turns(since) for sid in (l[0], w[0], d[0])):
                    return l[0], w[0], d[0]
            return None

        l_sid, w_sid, d_sid = await_("North Harbor 3 sessions to arrive", all_arrived, 150)
        c1.update({"lead": l_sid, "watch": w_sid, "dock": d_sid})

        owner("POST", f"/api/v3/ui/crews/{crew1}/seats/watch/sessions", {"session_id": manual_watch["sid"]})

        ext_tid = owner("POST", "/api/v3/threads", {
            "subject": "External Log", "participants": ["#" + outsider["code"]],
        })["id"]
        c1["linked_tid"] = ext_tid
        link_thread_to_crew(crew1, "archive-log", ext_tid)

        st = crew_standing_threads(crew1)
        c1["standing"] = st
        assert st["archive-log"] == ext_tid, st
        assert int(sql(f"SELECT count(*) FROM crew_thread_pins WHERE thread_id = {st['ops']}")) == 1

        lead_agent = ctrl_agent_for(l_sid, "c1-lead")
        c1["lead_agent"] = lead_agent
        opened = odea_cli(lead_agent, "open", "Dock leak", "--template", "incident", stdin="Minor leak on pier 2.", as_json=True)
        tpl_tid = (opened.get("thread") or opened.get("fil") or opened)["id"]
        c1["template_tid"] = tpl_tid

        odea_cli(lead_agent, "request", str(st["ops"]), "--to", f"crew:{crew1}/watch", stdin="Inspect pier 2 valve", as_json=True)
        odea_cli(lead_agent, "request", str(st["ops"]), "--to", f"crew:{crew1}/watch", stdin="Check pump pressure", as_json=True)

        preview = owner("GET", f"/api/v3/ui/crews/{crew1}/removal-preview")
        c1["preview"] = preview
        stopping_ids = sorted(s["session_id"] for s in preview["stopping_sessions"])
        freed_ids = sorted(s["session_id"] for s in preview["freed_sessions"])
        assert stopping_ids == sorted([l_sid, w_sid, d_sid]), f"unexpected stopping_sessions: {preview['stopping_sessions']}"
        assert freed_ids == [manual_watch["sid"]], f"unexpected freed_sessions: {preview['freed_sessions']}"
        assert all(s["state"] == "active" and not s.get("machine_offline") for s in preview["stopping_sessions"]), preview["stopping_sessions"]
        assert all(s.get("seat_name") for s in preview["stopping_sessions"] + preview["freed_sessions"]), preview

        closing_ids = sorted(t["thread_id"] for t in preview["closing_threads"])
        detached_ids = sorted(t["thread_id"] for t in preview["detached_threads"])
        assert closing_ids == sorted([st["owner"], st["ops"], tpl_tid]), f"unexpected closing_threads: {preview['closing_threads']}"
        assert detached_ids == [ext_tid], f"unexpected detached_threads: {preview['detached_threads']}"
        assert preview["detached_threads"][0]["has_external_participants"] is True, preview["detached_threads"]
        assert preview["open_requests"] >= 2, preview
        assert preview["scheduled_wakeups"] >= 2, preview
        assert preview["waiting_removal"] is False, preview
        return f"crew={crew1} stopping={stopping_ids} freed={freed_ids} closing={closing_ids} detached={detached_ids}(ext=True) reqs={preview['open_requests']} wakeups={preview['scheduled_wakeups']}"

    check("GET /removal-preview classifies stopping vs freed sessions, closing vs detached threads, pins & wakeups", case1a_factual_preview)

    def case1b_for_you_remove_card():
        crew1 = c1["crew"]
        odea_cli(c1["lead_agent"], "crew", "remove", str(crew1), "--reason", "End of watch season")
        fy = owner("GET", "/api/v3/ui/for-you?context=all")
        cards = [r for r in (fy.get("structure_requests") or []) if r.get("gesture") == "remove" and r.get("structure_id") == hw_id]
        assert len(cards) == 1, f"expected 1 remove structure_request in For You, got {fy.get('structure_requests')}"
        card = cards[0]
        c1["remove_card_id"] = card["id"]
        rp = card.get("removal_preview")
        assert rp is not None and rp["crew_id"] == crew1, f"missing removal_preview on For You card: {card}"
        assert len(rp["stopping_sessions"]) == 3 and len(rp["freed_sessions"]) == 1, rp
        assert len(rp["closing_threads"]) == 3 and len(rp["detached_threads"]) == 1, rp
        assert rp["open_requests"] == c1["preview"]["open_requests"], rp
        return f"For You remove card #{card['id']} carries full removal_preview (3 stopping, 1 freed, 3 closing, 1 detached)"

    check("Agent odea crew remove attaches factual removal_preview to For You structure request card", case1b_for_you_remove_card, needs="lead_agent" in c1)

    ctx["phase"] = "Case 2. Waiting dissolution, FillCrew 409, ready work-left & DELETE /waiting"

    def case2a_waiting_remove_guards():
        crew1 = c1["crew"]
        owner("POST", f"/api/v3/ui/structure-requests/{c1['remove_card_id']}/accept", {
            "reason": "Finish open requests before stopping", "apply_now": False,
        })
        prev = owner("GET", f"/api/v3/ui/crews/{crew1}/removal-preview")
        assert prev["waiting_removal"] is True, f"expected waiting_removal=True, got {prev}"

        st_fill, got_fill = call("POST", f"/api/v3/ui/crews/{crew1}/fill", {}, ok=False)
        assert st_fill == 409 and got_fill.get("error") == "structure_refuses", f"expected 409 structure_refuses on fill while waiting_remove, got {st_fill} {got_fill}"

        watch_agent = ctrl_agent_for(c1["watch"], "c1-watch")
        c1["watch_agent"] = watch_agent
        rc_ready, out_ready = odea_cli(watch_agent, "crew", "ready", str(crew1), ok=False)
        assert rc_ready != 0 and ("--confirm" in out_ready or "open" in out_ready.lower() or "request" in out_ready.lower()), f"expected ready refusal with open work, got rc={rc_ready} {out_ready}"
        return f"waiting_removal=True, fill->409 structure_refuses, watch ready refused (rc={rc_ready}, open work reported)"

    check("Accept remove with apply_now=false sets waiting_removal, blocks FillCrew (409) & enforces ready work-left", case2a_waiting_remove_guards, needs="remove_card_id" in c1)

    def case2b_cancel_waiting():
        crew1 = c1["crew"]
        since = mark()
        owner("DELETE", f"/api/v3/ui/crews/{crew1}/waiting")
        prev = owner("GET", f"/api/v3/ui/crews/{crew1}/removal-preview")
        assert prev["waiting_removal"] is False, f"expected waiting_removal=False after DELETE /waiting, got {prev}"
        marks = int(sql(f"SELECT count(*) FROM structure_change_seats WHERE crew_id = {crew1}"))
        assert marks == 0, f"expected 0 structure_change_seats after cancel, got {marks}"

        st2, got2 = call("DELETE", f"/api/v3/ui/crews/{crew1}/waiting", ok=False)
        assert st2 == 409 and got2.get("error") == "structure_refuses", f"expected 409 on 2nd DELETE /waiting, got {st2} {got2}"

        await_("cancelled removal notice delivered to lead", lambda: "cancel" in turns(since).lower() or "stay" in turns(since).lower(), 30)
        return "DELETE /waiting cleared waiting_removal + notified seats, 2nd DELETE -> 409 structure_refuses"

    check("DELETE /waiting cancels waiting_remove cleanly & returns 409 when called outside waiting_remove", case2b_cancel_waiting, needs="watch_agent" in c1)

    ctx["phase"] = "Case 3. Active crew clean dissolution on real connector"

    def case3_dissolve_active_crew():
        crew1 = c1["crew"]
        st = c1["standing"]
        tpl_tid = c1["template_tid"]
        ext_tid = c1["linked_tid"]
        launched_sids = [c1["lead"], c1["watch"], c1["dock"]]

        owner("POST", f"/api/v3/ui/crews/{crew1}/remove", {"reason": "Dissolve North Harbor", "apply_now": True})
        ended_cnt, term_cnt = wait_sessions_terminated(launched_sids, "North Harbor launched sessions")

        term_reasons = sql(f"SELECT count(*) FROM actions WHERE target_session_id IN ({','.join(map(str, launched_sids))}) AND type = 'odea/session.terminate' AND state = 'done'")
        assert int(term_reasons) == 3, term_reasons

        manual_terms = int(sql(f"SELECT count(*) FROM actions WHERE target_session_id = {manual_watch['sid']} AND type = 'odea/session.terminate'"))
        assert manual_terms == 0, f"manual session received {manual_terms} terminate actions!"
        manual_hold = sql(f"SELECT h.end_reason || '|' || COALESCE(h.stops_since::text, 'NULL') FROM seat_holds h JOIN sessions s ON s.lineage_id = h.lineage_id WHERE h.crew_id = {crew1} AND s.id = {manual_watch['sid']} AND h.ended_at IS NOT NULL")
        assert manual_hold == "freed_by_owner|NULL", f"unexpected manual seat_hold: {manual_hold}"
        whoami_manual = odea_cli(manual_watch, "whoami")
        assert manual_watch["code"] in whoami_manual, whoami_manual

        for label, tid in (("owner", st["owner"]), ("ops", st["ops"]), ("template", tpl_tid)):
            t_state = sql(f"SELECT state FROM threads WHERE id = {tid}")
            assert t_state == "closed", f"{label} thread {tid} state={t_state}, want closed"
            page = call("GET", f"/api/v3/threads/{tid}/messages?limit=20")
            msgs = page.get("messages") or page.get("items") or []
            has_line = any(m.get("content") == "Thread closed: its crew was dissolved." for m in msgs)
            assert has_line, f"{label} thread {tid} missing dissolution closing line: {[m.get('content') for m in msgs]}"

        pins_left = int(sql(f"SELECT count(*) FROM crew_thread_pins WHERE thread_id IN ({st['owner']}, {st['ops']}, {tpl_tid})"))
        assert pins_left == 0, f"expected 0 crew_thread_pins left, got {pins_left}"

        ext_state = sql(f"SELECT state FROM threads WHERE id = {ext_tid}")
        assert ext_state == "open", f"linked thread {ext_tid} state={ext_state}, want open"
        ext_left = int(sql(f"SELECT count(*) FROM crew_threads WHERE thread_id = {ext_tid} AND left_plan_at IS NOT NULL"))
        assert ext_left == 1, f"linked thread {ext_tid} missing left_plan_at"

        plan_wks = crew_plan_wakeups(crew1)
        wk_bad = [w for w in plan_wks if not (w.get("state") == "stopped" and w.get("end_reason") == "crew_removed")]
        wk_tot = len(plan_wks)
        assert wk_tot >= 2 and not wk_bad, f"plan wakeups total={wk_tot} bad={wk_bad}"

        st_prev, _ = call("GET", f"/api/v3/ui/crews/{crew1}/removal-preview", ok=False)
        assert st_prev in (404, 409), f"expected 404/409 preview on dissolved crew, got {st_prev}"
        return f"3 launched terminated ({ended_cnt}/{term_cnt}), manual freed & alive, 3 threads closed + 0 pins, linked open+detached, {wk_tot} plan wakeups stopped/crew_removed"

    check("Dissolve active crew terminates launched via connector, frees manual alive, closes/unpins crew threads, detaches linked & stops wakeups", case3_dissolve_active_crew, needs="standing" in c1)

    ctx["phase"] = "Case 4. Paused crew dissolution & surviving linked-thread wakeup"

    def case4_paused_crew_dissolution():
        since = mark()
        inst = owner("POST", f"/api/v3/ui/structures/{hw_id}/crews", {
            "name": "Paused Harbor", "version": 1, "mode": "block", "repository_id": demo_repo_id,
        })
        crew2 = next(c["id"] for c in inst["crews"] if c["name"] == "Paused Harbor")

        def all_arrived():
            _, c = get_crew(hw_id, crew2)
            l, w, d = seated_ids(c, "lead"), seated_ids(c, "watch"), seated_ids(c, "dock")
            if len(l) == 1 and len(w) == 1 and len(d) == 1:
                if all(f"turn end sid={sid}\n" in turns(since) for sid in (l[0], w[0], d[0])):
                    return l[0], w[0], d[0]
            return None

        l2, w2, d2 = await_("Paused Harbor 3 sessions to arrive", all_arrived, 150)
        surv_tid = owner("POST", "/api/v3/threads", {
            "subject": "Surviving Harbor Thread", "participants": ["#" + outsider["code"]],
        })["id"]
        odea_cli(outsider, "wake", str(surv_tid), "--in", "2h", "Surviving linked reminder")
        surv_wk_id = int(sql(f"SELECT id FROM wakeups WHERE thread_id = {surv_tid} ORDER BY id DESC LIMIT 1"))

        link_thread_to_crew(crew2, "archive-log", surv_tid)
        st2 = crew_standing_threads(crew2)
        lead2_agent = ctrl_agent_for(l2, "c2-lead")
        odea_cli(lead2_agent, "wake", str(st2["ops"]), "--in", "2h", "Ad-hoc standing reminder")
        adhoc_wk_id = int(sql(f"SELECT id FROM wakeups WHERE thread_id = {st2['ops']} AND id NOT IN (SELECT wakeup_id FROM crew_wakeups) ORDER BY id DESC LIMIT 1"))

        owner("POST", f"/api/v3/ui/crews/{crew2}/pause", {})
        owner("POST", f"/api/v3/ui/crews/{crew2}/remove", {"reason": "Dissolve paused harbor", "apply_now": True})

        wait_sessions_terminated([l2, w2, d2], "Paused Harbor sessions")

        plan_wks = crew_plan_wakeups(crew2)
        plan_bad = [w for w in plan_wks if not (w.get("state") == "stopped" and w.get("end_reason") == "crew_removed")]
        assert len(plan_wks) >= 2 and not plan_bad, f"paused crew plan wakeups total={len(plan_wks)} bad={plan_bad}"
        adhoc_wk = thread_wakeup_by_id(st2["ops"], adhoc_wk_id)
        assert adhoc_wk.get("state") == "stopped" and adhoc_wk.get("end_reason") == "thread_closed", f"ad-hoc wakeup on closed standing thread = {adhoc_wk}"
        surv_wk = thread_wakeup_by_id(surv_tid, surv_wk_id)
        assert surv_wk.get("state") == "active" and surv_wk.get("end_reason") is None, f"surviving linked thread wakeup = {surv_wk}"
        assert sql(f"SELECT state FROM threads WHERE id = {surv_tid}") == "open"
        assert int(sql(f"SELECT count(*) FROM crew_threads WHERE thread_id = {surv_tid} AND left_plan_at IS NOT NULL")) == 1
        assert sql(f"SELECT state FROM threads WHERE id = {st2['ops']}") == "closed"
        return f"crew={crew2}: plan wakeups stopped/crew_removed, standing ad-hoc stopped/thread_closed, linked wakeup still active & thread open, 3 sessions terminated"

    check("Paused crew dissolution stops plan/closed wakeups before resuming and keeps linked thread + its wakeup alive", case4_paused_crew_dissolution)

    ctx["phase"] = "Case 5. Unclaimed launch cancellation before connector arrival"

    def case5_unclaimed_launch_cancelled():
        stop_daemon()
        try:
            inst = owner("POST", f"/api/v3/ui/structures/{hw_id}/crews", {
                "name": "Unclaimed Harbor", "version": 1, "mode": "observe", "repository_id": demo_repo_id,
            })
            crew3 = next(c["id"] for c in inst["crews"] if c["name"] == "Unclaimed Harbor")
            aids = [s["action_id"] for s in (inst.get("fill") or {}).get("seats") or []]
            assert len(aids) == 3 and all(a > 0 for a in aids), inst.get("fill")

            prev = owner("GET", f"/api/v3/ui/crews/{crew3}/removal-preview")
            launching = [s for s in prev["stopping_sessions"] if s["state"] == "launching" and s.get("action_id", 0) > 0]
            assert len(launching) == 3, f"expected 3 launching sessions in preview, got {prev['stopping_sessions']}"

            owner("POST", f"/api/v3/ui/crews/{crew3}/remove", {"reason": "Cancel before arrival", "apply_now": True})

            aid_list = ",".join(map(str, aids))
            cancelled_acts = int(sql(f"SELECT count(*) FROM actions WHERE id IN ({aid_list}) AND state = 'cancelled'"))
            stopped_holds = int(sql(f"SELECT count(*) FROM seat_holds WHERE action_id IN ({aid_list}) AND ended_at IS NOT NULL AND end_reason = 'stopped'"))
            assert cancelled_acts == 3, f"expected 3 cancelled spawn actions, got {cancelled_acts}"
            assert stopped_holds == 3, f"expected 3 seat_holds ended with stopped, got {stopped_holds}"
        finally:
            start_daemon(updates=False)
            await_("connector back online", lambda: any(
                i["tool"] == "vibe" and i.get("credential_missing") is not True for i in machine_view()["installations"]), 60)

        time.sleep(3)
        late_holds = int(sql(f"SELECT count(*) FROM seat_holds WHERE crew_id = {crew3} AND lineage_id IS NOT NULL"))
        assert late_holds == 0, f"expected 0 sessions attached to cancelled crew {crew3}, got {late_holds}"
        return f"crew={crew3} preview saw 3 launching, dissolved -> 3 holds stopped + 3 actions cancelled, 0 late spawns after connector restart"

    check("Unclaimed spawns preview as launching, end seat_holds=stopped + cancel actions, and never spawn after restart", case5_unclaimed_launch_cancelled)

    ctx["phase"] = "Case 6. Single-crew archive bridge vs multi-crew refusal"

    def case6_single_crew_archive_bridge():
        br = owner("POST", "/api/v3/ui/structures", bridge_plan())
        br_id = br["id"]
        owner("POST", f"/api/v3/ui/structures/{br_id}/versions/1/validate", {"validated_version": 0})

        since = mark()
        inst = owner("POST", f"/api/v3/ui/structures/{br_id}/crews", {
            "name": "Solo Crew", "version": 1, "mode": "observe", "repository_id": demo_repo_id,
        })
        solo_crew = inst["crews"][0]["id"]

        def two_arrived():
            _, c = get_crew(br_id, solo_crew)
            l, h = seated_ids(c, "lead"), seated_ids(c, "helper")
            if len(l) == 1 and len(h) == 1 and all(f"turn end sid={sid}\n" in turns(since) for sid in (l[0], h[0])):
                return l[0], h[0]
            return None

        s_lead, s_helper = await_("Solo Crew 2 sessions to arrive", two_arrived, 150)
        st_solo = crew_standing_threads(solo_crew)

        st_no, got_no = call("POST", f"/api/v3/ui/structures/{br_id}/archive", {
            "reason": "Without dissolve flag", "dissolve_only_crew": False,
        }, ok=False)
        assert st_no == 409 and got_no.get("error") == "structure_followed", f"expected 409 without dissolve_only_crew, got {st_no} {got_no}"

        archived = owner("POST", f"/api/v3/ui/structures/{br_id}/archive", {
            "reason": "Retire structure with solo crew", "dissolve_only_crew": True,
        })
        assert archived.get("archived_at") is not None and len(archived.get("crews") or []) == 0, archived
        wait_sessions_terminated([s_lead, s_helper], "Solo Crew sessions")
        for tid in st_solo.values():
            assert sql(f"SELECT state FROM threads WHERE id = {tid}") == "closed"

        owner("POST", f"/api/v3/ui/structures/{br_id}/restore", {"reason": "Test 2-crew refusal"})
        owner("POST", f"/api/v3/ui/structures/{br_id}/crews", {"name": "Duo A", "version": 1, "mode": "observe"})
        owner("POST", f"/api/v3/ui/structures/{br_id}/crews", {"name": "Duo B", "version": 1, "mode": "observe"})
        st_duo, got_duo = call("POST", f"/api/v3/ui/structures/{br_id}/archive", {
            "reason": "Try archiving with 2 crews", "dissolve_only_crew": True,
        }, ok=False)
        assert st_duo == 409 and got_duo.get("error") == "structure_followed", f"expected 409 with 2 crews, got {st_duo} {got_duo}"
        return f"archive without flag->409, archive dissolve_only_crew=True dissolved crew #{solo_crew} + terminated 2 sessions + archived, 2 crews->409 structure_followed"

    check("Archive refuses without flag (409), atomically dissolves 1 crew + terminates sessions with flag, and refuses 2 crews (409)", case6_single_crew_archive_bridge)

    server_log("end of the trial")


def report():
    print("\nBENCH TABLE")
    print("| Phase | Point | Result | Detail |")
    print("|---|---|---|---|")
    for row in rows:
        print("| " + " | ".join(cell.replace("|", "/").replace("\n", " ") for cell in row) + " |")
    for title, path in (("connector", CONNECTOR_LOG), ("tool turns", TURNS)):
        print(f"\n::group::{title}")
        print(path.read_text()[-60000:] if path.exists() else "(absent)")
        print("::endgroup::")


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
        server_log("end")
        sh("docker", "compose", "down", "-v", check=False)
    sys.exit(1 if failed or any(r[2] == "FAILS" for r in rows) else 0)
