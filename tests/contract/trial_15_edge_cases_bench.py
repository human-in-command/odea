"""Throwaway E2E trial for Structures 1.5 targeted edge cases (#3833, #3839, v1->v2 evolution, linked_at). Never merged."""

from __future__ import annotations

from datetime import datetime, timezone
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

WORK = Path(tempfile.mkdtemp(prefix="bench-15-edge-"))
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


def thread_wakeup_by_number(tid, number):
    items = call("GET", f"/api/v3/threads/{tid}/wakeups?all=true").get("items") or []
    for item in items:
        if item.get("number") == number:
            return item
    raise AssertionError(f"wakeup #{number} not found in thread {tid}: {items}")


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


def wait_sessions_terminated(sids, label):
    sid_list = ",".join(str(x) for x in sids)
    def all_done():
        ended = int(sql(f"SELECT count(*) FROM sessions WHERE id IN ({sid_list}) AND ended_at IS NOT NULL"))
        term_acts = int(sql(f"SELECT count(*) FROM actions WHERE target_session_id IN ({sid_list}) AND type = 'odea/session.terminate' AND state = 'done'"))
        if ended == len(sids) and term_acts == len(sids):
            return ended, term_acts
        return None
    return await_(f"connector to terminate {label} ({sids})", all_done, 90)


def harbor_plan(version_variant="v1", rules_doc_id=None):
    owner_participants = [
        {"party": "owner", "entry": "present", "woken_by_all": True},
        {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
    ]
    if version_variant == "v1":
        owner_participants.append({"party": "seat", "seat": "watch", "entry": "present", "woken_by_all": True})
    ops_participants = [
        {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
        {"party": "seat", "seat": "watch", "entry": "present", "woken_by_all": True},
        {"party": "seat", "seat": "dock", "entry": "present", "woken_by_all": True},
    ]
    threads = [
        {
            "key": "owner", "name": "HW Owner", "goal": "Report to owner.", "end": {"kind": "never"},
            "participants": owner_participants,
            "wakeups": [{"every": "1h", "seats": ["lead"], "text": "Hourly owner check"}],
        },
        {
            "key": "ops", "name": "HW Ops", "goal": "Coordinate shift operations.", "end": {"kind": "never"},
            "participants": ops_participants,
            "wakeups": [{"every": "1h", "seats": ["watch"], "text": "Hourly ops pulse"}],
        },
    ]
    if version_variant in ("v1", "v2"):
        archive_log = {
            "key": "archive-log", "name": "HW Log", "goal": "Shared harbor log.", "end": {"kind": "never"},
            "participants": [
                {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                {"party": "seat", "seat": "watch", "entry": "present", "woken_by_all": True},
            ],
        }
        if version_variant == "v2":
            archive_log["wakeups"] = [{"every": "1h", "seats": ["watch"], "text": "Hourly archive check"}]
            if rules_doc_id is not None:
                archive_log["documents"] = ["harbor-rules"]
        threads.append(archive_log)
        threads.append({
            "key": "closed-log", "name": "HW Closed Log", "goal": "Archived pre-existing log.", "end": {"kind": "never"},
            "participants": [
                {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                {"party": "seat", "seat": "watch", "entry": "present", "woken_by_all": True},
            ],
        })
        threads.append({
            "key": "shift-notes", "name": "HW Shift", "goal": "Crew shift handoff notes.", "end": {"kind": "never"},
            "participants": [
                {"party": "seat", "seat": "lead", "entry": "present", "woken_by_all": True},
                {"party": "seat", "seat": "watch", "entry": "present", "woken_by_all": True},
            ],
        })
    payload = {
        "name": "Harbor Watch",
        "purpose": f"Operate harbor watch ({version_variant}).",
        "plan": {
            "seats": [
                {
                    "key": "lead", "name": "Harbor lead", "brief": f"Lead {{name}} ({version_variant}).",
                    "levels": {"highest": "advanced"}, "held_by": 1,
                    "questions_owner": True, "answer_within": "2h", "sessions_end": "when_stopped",
                },
                {
                    "key": "watch", "name": "Watch", "above": "lead", "brief": f"Keep watch {{name}} ({version_variant}).",
                    "levels": {"highest": "standard"}, "held_by": 2,
                    "questions_owner": False, "answer_within": "2h", "sessions_end": "when_stopped",
                },
                {
                    "key": "dock", "name": "Dock", "above": "watch", "brief": f"Manage dock {{name}} ({version_variant}).",
                    "levels": {"highest": "standard"}, "held_by": 1,
                    "questions_owner": False, "answer_within": "2h", "sessions_end": "when_stopped",
                },
            ],
            "threads": threads,
        },
    }
    if version_variant == "v2" and rules_doc_id is not None:
        payload["documents"] = {"harbor-rules": rules_doc_id}
    return payload


def main():
    ctx["phase"] = "0. Setup 1.5 edge-cases trial instance"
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
    hw = owner("POST", "/api/v3/ui/structures", harbor_plan("v1"))
    hw_id = hw["id"]
    owner("POST", f"/api/v3/ui/structures/{hw_id}/versions/1/validate", {"validated_version": 0})

    outsider = launch("e2e-outsider", model="e2e-small")
    manual_watch = launch("manual-watch", model="e2e-small")

    since = mark()
    inst = owner("POST", f"/api/v3/ui/structures/{hw_id}/crews", {
        "name": "North Harbor", "version": 1, "mode": "observe", "repository_id": demo_repo_id,
    })
    crew1 = inst["crews"][0]["id"]

    def crew1_arrived():
        _, c = get_crew(hw_id, crew1)
        l, w, d = seated_ids(c, "lead"), seated_ids(c, "watch"), seated_ids(c, "dock")
        if len(l) == 1 and len(w) == 1 and len(d) == 1:
            if all(f"turn end sid={sid}\n" in turns(since) for sid in (l[0], w[0], d[0])):
                return l[0], w[0], d[0]
        return None

    l_sid, w_sid, d_sid = await_("North Harbor 3 sessions to arrive", crew1_arrived, 150)
    lead = ctrl_agent_for(l_sid, "lead")
    watch = ctrl_agent_for(w_sid, "watch")
    dock = ctrl_agent_for(d_sid, "dock")
    st1 = crew_standing_threads(crew1)

    ctx["phase"] = "Case 1. odea whoami seat & audience sealing"

    def case1_whoami_seat():
        lead_txt = odea_cli(lead, "whoami")
        lead_json = odea_cli(lead, "whoami", as_json=True)
        watch_json = odea_cli(watch, "whoami", as_json=True)
        out_txt = odea_cli(outsider, "whoami")
        out_json = odea_cli(outsider, "whoami", as_json=True)

        ls = lead_json.get("seat") or {}
        assert ls.get("crew_id") == crew1 and ls.get("crew_name") == "North Harbor", lead_json
        assert ls.get("structure_id") == hw_id and ls.get("structure_name") == "Harbor Watch", lead_json
        assert ls.get("key") == "lead" and ls.get("name") == "Harbor lead", lead_json
        assert f'seat: Harbor lead (lead) · crew #{crew1} "North Harbor" · structure #{hw_id} "Harbor Watch"' in lead_txt, lead_txt

        ws = watch_json.get("seat") or {}
        assert ws.get("key") == "watch" and ws.get("name") == "Watch" and ws.get("crew_id") == crew1, watch_json

        assert "seat" not in out_json or out_json["seat"] is None, out_json
        assert "\nseat:" not in out_txt, out_txt

        owner("POST", f"/api/v3/ui/crews/{crew1}/seats/watch/sessions", {"session_id": manual_watch["sid"]})
        man_seated = odea_cli(manual_watch, "whoami", as_json=True)
        assert (man_seated.get("seat") or {}).get("key") == "watch", man_seated

        owner("DELETE", f"/api/v3/ui/crews/{crew1}/seats/watch/sessions/{manual_watch['sid']}")
        man_freed = odea_cli(manual_watch, "whoami", as_json=True)
        assert "seat" not in man_freed or man_freed["seat"] is None, man_freed
        return f"lead/watch show full seat JSON+text, outsider omits seat, manual session shows seat while held & omits after free"

    check("odea whoami shows held seat & crew in structure, omits outside structure & after freeing", case1_whoami_seat)

    ctx["phase"] = "Case 2. odea crew pause/resume CLI & TellSession wakeup"

    def case2a_cli_pause_resume_authority():
        rc_obs, out_obs = odea_cli(lead, "crew", "pause", str(crew1), ok=False)
        assert rc_obs != 0 and "structure_refuses" in out_obs, f"expected observe pause refusal, got rc={rc_obs} {out_obs}"

        owner("POST", f"/api/v3/ui/crews/{crew1}/mode", {"mode": "block", "reason": "Enable pause and guardrails"})

        rc_sub, out_sub = odea_cli(watch, "crew", "pause", str(crew1), ok=False)
        assert rc_sub != 0 and "access_denied" in out_sub, f"expected subordinate pause refusal, got rc={rc_sub} {out_sub}"

        odea_cli(lead, "crew", "pause", str(crew1))
        _, c_paused = get_crew(hw_id, crew1)
        assert c_paused.get("paused") is True and c_paused.get("paused_by_seat") == "lead", c_paused

        rc_sub_res, out_sub_res = odea_cli(watch, "crew", "resume", str(crew1), ok=False)
        assert rc_sub_res != 0 and "access_denied" in out_sub_res, f"expected subordinate resume refusal, got rc={rc_sub_res} {out_sub_res}"

        since_self = mark()
        odea_cli(lead, "crew", "resume", str(crew1))
        _, c_resumed = get_crew(hw_id, crew1)
        assert not c_resumed.get("paused"), c_resumed
        time.sleep(2)
        assert 'Crew "North Harbor" has resumed.' not in turns(since_self), "lead should not self-wake on its own resume"
        return "observe pause->409, subordinate pause/resume->403, top seat pause+resume OK with 0 self-wake"

    check("odea crew pause/resume enforces block mode & top-seat authority", case2a_cli_pause_resume_authority)

    def case2b_tell_session_on_resume_and_never_on_dissolve():
        owner("POST", f"/api/v3/ui/crews/{crew1}/pause", {})
        _, c_owner_p = get_crew(hw_id, crew1)
        assert c_owner_p.get("paused") is True and not c_owner_p.get("paused_by_seat"), c_owner_p

        rc_lead_res, out_lead_res = odea_cli(lead, "crew", "resume", str(crew1), ok=False)
        assert rc_lead_res != 0 and "access_denied" in out_lead_res, f"expected owner-pause resume refusal for lead, got rc={rc_lead_res} {out_lead_res}"

        since_owner_res = mark()
        owner("POST", f"/api/v3/ui/crews/{crew1}/resume", {})
        want_line = 'Crew "North Harbor" has resumed. Continue any work held by the pause; if nothing was waiting, stay quiet.'
        await_("TellSession resume signal delivered to top seat", lambda: want_line in turns(since_owner_res), 45)
        log_slice = turns(since_owner_res)
        assert log_slice.count(want_line) == 1, f"expected 1 resume signal (top seat only), got {log_slice.count(want_line)}"
        assert f"--- turn start sid={l_sid} " in log_slice and f"--- turn start sid={w_sid} " not in log_slice, "resume signal should target only top seat"

        since_idem = mark()
        owner("POST", f"/api/v3/ui/crews/{crew1}/resume", {})
        time.sleep(2)
        assert want_line not in turns(since_idem), "idempotent resume while active must not emit TellSession"

        owner("POST", f"/api/v3/ui/crews/{crew1}/pause", {})
        since_mode = mark()
        owner("POST", f"/api/v3/ui/crews/{crew1}/mode", {"mode": "observe", "reason": "Unpause via observe"})
        await_("TellSession resume signal on block->observe", lambda: want_line in turns(since_mode), 45)
        owner("POST", f"/api/v3/ui/crews/{crew1}/mode", {"mode": "block", "reason": "Back to block"})

        since_dis_crew = mark()
        inst_p = owner("POST", f"/api/v3/ui/structures/{hw_id}/crews", {
            "name": "Paused Dissolve", "version": 1, "mode": "block", "repository_id": demo_repo_id,
        })
        crew_p = next(c["id"] for c in inst_p["crews"] if c["name"] == "Paused Dissolve")
        def crew_p_arrived():
            _, c = get_crew(hw_id, crew_p)
            l, w, d = seated_ids(c, "lead"), seated_ids(c, "watch"), seated_ids(c, "dock")
            if len(l) == 1 and len(w) == 1 and len(d) == 1 and all(f"turn end sid={sid}\n" in turns(since_dis_crew) for sid in (l[0], w[0], d[0])):
                return l[0], w[0], d[0]
            return None
        lp, wp, dp = await_("Paused Dissolve crew to arrive", crew_p_arrived, 150)
        owner("POST", f"/api/v3/ui/crews/{crew_p}/pause", {})
        since_dis = mark()
        owner("POST", f"/api/v3/ui/crews/{crew_p}/remove", {"reason": "Dissolve while paused", "apply_now": True})
        wait_sessions_terminated([lp, wp, dp], "Paused Dissolve sessions")
        assert 'Crew "Paused Dissolve" has resumed.' not in turns(since_dis), "dissolution of paused crew must NEVER send resume TellSession"
        return "owner resume & block->observe both woke top seat once; idempotent resume=0; paused crew dissolution=0 resume signal"

    check("TellSession wakes top seat on owner resume & mode switch, never on idempotent resume or dissolution", case2b_tell_session_on_resume_and_never_on_dissolve)

    ctx["phase"] = "Case 3. odea pause-wake / resume-wake & missed-wakeup report"

    def case3_pause_resume_wake():
        ops_tid = st1["ops"]
        rc_self, out_self = odea_cli(watch, "pause-wake", str(ops_tid), "1", ok=False)
        assert rc_self != 0 and "access_denied" in out_self, f"expected watch self-pause refusal, got rc={rc_self} {out_self}"

        p_out = odea_cli(lead, "pause-wake", str(ops_tid), "1")
        assert f"ok wake-up 1 of thread {ops_tid} paused" in p_out, p_out
        wk1 = thread_wakeup_by_number(ops_tid, 1)
        assert wk1.get("state") == "active" and wk1.get("paused") is True, wk1

        r_out = odea_cli(lead, "resume-wake", str(ops_tid), "1")
        assert f"ok wake-up 1 of thread {ops_tid} resumed" in r_out, r_out
        wk1_res = thread_wakeup_by_number(ops_tid, 1)
        assert wk1_res.get("state") == "active" and not wk1_res.get("paused"), wk1_res

        owner("POST", f"/api/v3/threads/{ops_tid}/wakeups/1/pause", {})
        rc_own, out_own = odea_cli(lead, "resume-wake", str(ops_tid), "1", ok=False)
        assert rc_own != 0 and "access_denied" in out_own, f"expected owner-paused wake refusal, got rc={rc_own} {out_own}"
        owner("POST", f"/api/v3/threads/{ops_tid}/wakeups/1/resume", {})

        odea_cli(lead, "wake", str(ops_tid), "--in", "2h", "--seat", "watch", "Overdue paused check")
        wk2_num = int(sql(f"SELECT number FROM wakeups WHERE thread_id = {ops_tid} ORDER BY id DESC LIMIT 1"))
        odea_cli(lead, "pause-wake", str(ops_tid), str(wk2_num))
        sql(f"UPDATE wakeups SET first_fire_at = now() - interval '10 minutes', next_fire_at = now() - interval '5 minutes', ends_at = now() - interval '5 minutes' WHERE thread_id = {ops_tid} AND number = {wk2_num}")

        res_over = odea_cli(lead, "resume-wake", str(ops_tid), str(wk2_num))
        m = re.search(r"missed report message #(\d+)", res_over)
        assert m is not None, f"expected missed report message id in resume-wake output, got: {res_over}"
        report_mid = int(m.group(1))
        page = call("GET", f"/api/v3/threads/{ops_tid}/messages?limit=20")
        msgs = page.get("messages") or page.get("items") or []
        found = next((msg for msg in msgs if msg.get("id") == report_mid), None)
        assert found is not None and "Overdue paused check" in (found.get("content") or ""), f"missed report #{report_mid} missing or wrong: {found}"
        return f"watch self-pause->403, lead pause/resume OK, owner-pause lock->403, overdue resume-wake emitted missed report #{report_mid}"

    check("odea pause-wake & resume-wake enforce authority and emit missed-wakeup report when overdue", case3_pause_resume_wake)

    ctx["phase"] = "Case 4. 409 guard order & zero double-count in observe"

    def case4a_block_structure_before_confirm():
        ops_tid = st1["ops"]
        own_tid = st1["owner"]

        req_res = odea_cli(lead, "request", str(ops_tid), "--to", f"crew:{crew1}/watch", stdin="Check pier 4 bolts", as_json=True)
        req_mid = req_res["message"]["id"]

        rc_cl, out_cl = odea_cli(watch, "close", str(ops_tid), "Closing ops prematurely", ok=False)
        assert rc_cl != 0 and "structure_refuses" in out_cl and "pending_requests" not in out_cl and "confirmation_required" not in out_cl, f"close expected structure_refuses first, got rc={rc_cl} {out_cl}"
        assert sql(f"SELECT state FROM threads WHERE id = {ops_tid}") == "open"
        req_open = int(sql(f"SELECT count(*) FROM request_statuses WHERE message_id = {req_mid} AND done_at IS NULL"))
        assert req_open >= 1, f"open request #{req_mid} mutated by refused close: open={req_open}"

        rc_lv, out_lv = odea_cli(watch, "leave", str(ops_tid), "Leaving ops prematurely", ok=False)
        assert rc_lv != 0 and "structure_refuses" in out_lv and "pending_requests" not in out_lv and "confirmation_required" not in out_lv, f"leave expected structure_refuses first, got rc={rc_lv} {out_lv}"
        req_open2 = int(sql(f"SELECT count(*) FROM request_statuses WHERE message_id = {req_mid} AND done_at IS NULL"))
        assert req_open2 >= 1, f"open request #{req_mid} mutated by refused leave: open={req_open2}"
        still_in = int(sql(f"SELECT count(*) FROM thread_participants WHERE thread_id = {ops_tid} AND session_id = {w_sid}"))
        assert still_in == 1, f"watch left thread {ops_tid} despite refusal!"

        ask_lead = odea_cli(
            lead, "ask", str(own_tid),
            "--option", "Open pier 2 now", "--option", "Wait for high tide", "--recommend", "1", "--confirm",
            stdin="Should we open pier 2 immediately or wait for high tide? Option 1 clears the queue now; option 2 gives extra hull clearance.",
            as_json=True,
        )
        lead_q_mid = ask_lead["message"]["id"]

        rc_ask, out_ask = odea_cli(watch, "ask", str(own_tid), stdin="See above", ok=False)
        assert rc_ask != 0 and "structure_refuses" in out_ask, f"ask expected structure_refuses before question_already_open/self_contained, got rc={rc_ask} {out_ask}"
        assert "question_already_open" not in out_ask and "self_contained" not in out_ask, out_ask
        q_open = int(sql(f"SELECT count(*) FROM request_statuses WHERE message_id = {lead_q_mid} AND done_at IS NULL"))
        assert q_open >= 1, f"lead question #{lead_q_mid} mutated by refused ask: open={q_open}"

        odea_cli(watch, "status", str(req_mid), "done", "--result", "Bolts checked")
        return f"close, leave & ask all returned structure_refuses BEFORE --confirm/question_already_open; req #{req_mid} & question #{lead_q_mid} untouched"

    check("block mode returns structure_refuses before --confirm on close, leave & ask without closing open requests", case4a_block_structure_before_confirm)

    def case4b_observe_zero_double_count():
        since_obs = mark()
        inst_o = owner("POST", f"/api/v3/ui/structures/{hw_id}/crews", {
            "name": "Observe Harbor", "version": 1, "mode": "observe", "repository_id": demo_repo_id,
        })
        crew_o = next(c["id"] for c in inst_o["crews"] if c["name"] == "Observe Harbor")
        def crew_o_arrived():
            _, c = get_crew(hw_id, crew_o)
            l, w, d = seated_ids(c, "lead"), seated_ids(c, "watch"), seated_ids(c, "dock")
            if len(l) == 1 and len(w) == 1 and len(d) == 1 and all(f"turn end sid={sid}\n" in turns(since_obs) for sid in (l[0], w[0], d[0])):
                return l[0], w[0], d[0]
            return None
        lo, wo, do = await_("Observe Harbor sessions to arrive", crew_o_arrived, 150)
        lead_o = ctrl_agent_for(lo, "obs-lead")
        st_o = crew_standing_threads(crew_o)
        obs_ops = st_o["ops"]

        req_o = odea_cli(lead_o, "request", str(obs_ops), "--to", f"crew:{crew_o}/watch", stdin="Check lighthouse lamp", as_json=True)
        req_o_mid = req_o["message"]["id"]

        before = int(sql(f"SELECT count(*) FROM structure_observations WHERE crew_id = {crew_o} AND thread_id = {obs_ops}"))
        rc1, out1 = odea_cli(lead_o, "close", str(obs_ops), "Close without confirm", ok=False)
        assert rc1 != 0 and "pending_requests" in out1, f"expected pending_requests in observe mode, got rc={rc1} {out1}"
        after_409 = int(sql(f"SELECT count(*) FROM structure_observations WHERE crew_id = {crew_o} AND thread_id = {obs_ops}"))
        assert after_409 == before, f"premature observation recorded on 409! before={before} after_409={after_409}"
        assert int(sql(f"SELECT count(*) FROM request_statuses WHERE message_id = {req_o_mid} AND done_at IS NULL")) >= 1

        odea_cli(lead_o, "close", str(obs_ops), "Close with confirm", "--confirm")
        after_ok = int(sql(f"SELECT count(*) FROM structure_observations WHERE crew_id = {crew_o} AND thread_id = {obs_ops}"))
        assert after_ok == before + 1, f"expected exactly +1 observation after confirmed close (no double-count), before={before} after={after_ok}"

        owner("POST", f"/api/v3/ui/crews/{crew_o}/remove", {"reason": "Cleanup Observe Harbor", "apply_now": True})
        wait_sessions_terminated([lo, wo, do], "Observe Harbor sessions")
        return f"observe close without --confirm -> 409 + 0 observation ({before}->{after_409}); with --confirm -> +1 exact ({after_ok})"

    check("observe mode records 0 observation on 409 confirmation_required and +1 exact after --confirm", case4b_observe_zero_double_count)

    ctx["phase"] = "Case 5. v1->v2->v3 evolution (ready/ApplyWaiting/CancelWaiting) & linked_at"

    def case5_evolution_and_linked_at():
        rules_doc_id = odea_cli(
            lead, "doc", "new", str(st1["owner"]), "Harbor Rules", "--ready",
            stdin="# Harbor Rules\n\nFollow harbor protocol.\n", as_json=True,
        )["id"]
        ext_tid = owner("POST", "/api/v3/threads", {
            "subject": "Pre-existing Harbor Log",
            "participants": ["#" + outsider["code"], "#" + watch["code"]],
        })["id"]
        closed_ext_tid = owner("POST", "/api/v3/threads", {
            "subject": "Pre-existing Closed Log",
            "participants": ["#" + outsider["code"], "#" + watch["code"]],
        })["id"]
        shift_tid = st1["shift-notes"]

        pre_req = odea_cli(outsider, "request", str(ext_tid), "--to", "#" + watch["code"], stdin="Pre-link legacy task", as_json=True)
        pre_req_mid = pre_req["message"]["id"]
        time.sleep(2)

        link_thread_to_crew(crew1, "archive-log", ext_tid)
        link_thread_to_crew(crew1, "closed-log", closed_ext_tid)
        link_check = sql(f"SELECT CASE WHEN ct.linked_at IS NOT NULL AND m.created_at < ct.linked_at THEN 'OK' ELSE 'BAD' END FROM crew_threads ct JOIN messages m ON m.id = {pre_req_mid} WHERE ct.crew_id = {crew1} AND ct.thread_id = {ext_tid}")
        assert link_check == "OK", f"linked_at boundary failed: {link_check}"

        v2_draft = harbor_plan("v2", rules_doc_id=rules_doc_id)
        v2_draft["base_version"] = 1
        v2_draft["apply_now"] = False
        owner("POST", f"/api/v3/ui/structures/{hw_id}/versions", v2_draft)
        owner("POST", f"/api/v3/ui/structures/{hw_id}/versions/2/validate", {
            "validated_version": 1, "apply_now": False, "reason": "Upgrade Harbor Watch to v2",
        })
        _, c_wait2 = get_crew(hw_id, crew1)
        assert c_wait2["version"] == 1 and (c_wait2.get("waiting_change") or {}).get("version") == 2, c_wait2

        st_cw, got_cw = call("DELETE", f"/api/v3/ui/crews/{crew1}/waiting", ok=False)
        assert st_cw == 409 and got_cw.get("error") == "structure_refuses", f"expected 409 cancelling waiting_evolution, got {st_cw} {got_cw}"

        ready_pre = odea_cli(watch, "crew", "ready", str(crew1))
        assert "ready" in ready_pre.lower() or "ok" in ready_pre.lower(), ready_pre

        owner("POST", f"/api/v3/ui/crews/{crew1}/apply", {})
        _, c_v2 = get_crew(hw_id, crew1)
        assert c_v2["version"] == 2 and c_v2.get("waiting_change") is None, c_v2

        pins_before = int(sql(f"SELECT count(*) FROM crew_thread_pins WHERE thread_id = {ext_tid}"))
        assert pins_before == 1, f"expected 1 plan pin on archive-log in v2, got {pins_before}"
        v2_wakeups = call("GET", f"/api/v3/threads/{ext_tid}/wakeups?all=true").get("items") or []
        plan_wk = next((w for w in v2_wakeups if "Hourly archive check" in (w.get("body") or "")), None)
        assert plan_wk is not None and plan_wk.get("state") == "active", f"plan wakeup missing on archive-log: {v2_wakeups}"
        plan_wk_num = plan_wk["number"]

        odea_cli(lead, "wake", str(ext_tid), "--in", "3h", "--seat", "watch", "Manual archive reminder")
        man_wk_num = int(sql(f"SELECT number FROM wakeups WHERE thread_id = {ext_tid} ORDER BY id DESC LIMIT 1"))
        assert man_wk_num != plan_wk_num, f"manual wakeup collided with plan wakeup: {man_wk_num}"

        owner("POST", f"/api/v3/threads/{closed_ext_tid}/close", {"conclusion": "Owner closes linked thread before v3", "confirm": True})
        assert sql(f"SELECT state FROM threads WHERE id = {closed_ext_tid}") == "closed"

        post_req = odea_cli(lead, "request", str(ext_tid), "--to", f"crew:{crew1}/watch", stdin="Post-link harbor audit", as_json=True)
        post_req_mid = post_req["message"]["id"]
        shift_req = odea_cli(lead, "request", str(shift_tid), "--to", f"crew:{crew1}/watch", stdin="Closing shift checklist", as_json=True)
        shift_req_mid = shift_req["message"]["id"]

        v3_draft = harbor_plan("v3")
        v3_draft["base_version"] = 2
        v3_draft["apply_now"] = False
        owner("POST", f"/api/v3/ui/structures/{hw_id}/versions", v3_draft)
        odea_cli(
            lead, "structure", "validate", str(hw_id), "--version", "3",
            "--reason", "Propose v3 dropping archive-log, closed-log, and shift-notes",
        )

        for_you = call("GET", "/api/v3/ui/for-you?context=all")
        req_card = next((
            item for item in (for_you.get("structure_requests") or [])
            if item.get("structure_id") == hw_id and item.get("gesture") == "validate"
        ), None)
        assert req_card is not None, f"missing validate structure request card in For You: {for_you.get('structure_requests')}"
        assert req_card.get("staying_threads") == ["HW Log"], f"expected staying_threads=['HW Log'], got {req_card.get('staying_threads')}"

        since_wait3 = mark()
        owner("POST", f"/api/v3/ui/structure-requests/{req_card['id']}/accept", {
            "apply_now": False, "reason": "Accept v3 dropping archive-log, closed-log, and shift-notes",
        })
        _, c_wait3 = get_crew(hw_id, crew1)
        assert c_wait3["version"] == 2 and (c_wait3.get("waiting_change") or {}).get("version") == 3, c_wait3

        want_stays = 'the thread "HW Log" leaves the plan and stays open'
        want_closes = 'the thread "HW Shift" closes'
        want_closed_leaves = 'the thread "HW Closed Log" leaves the plan'
        await_("v3 waiting text delivered to seats", lambda: (
            want_stays in turns(since_wait3) and want_closes in turns(since_wait3) and want_closed_leaves in turns(since_wait3)
        ), 45)
        wait3_log = turns(since_wait3)
        assert 'the thread "HW Log" closes' not in wait3_log, "linked thread must not be announced as closing"
        assert 'the thread "HW Closed Log" leaves the plan and stays open' not in wait3_log, "already-closed linked thread must not be announced as staying open"
        assert 'the thread "HW Closed Log" closes' not in wait3_log, "already-closed linked thread must not be announced as closing"

        rc_post, out_post = odea_cli(watch, "crew", "ready", str(crew1), ok=False)
        assert rc_post != 0 and "confirmation_required" in out_post, f"expected open request on closing crew thread to block ready, got rc={rc_post} {out_post}"
        assert f"#{shift_req_mid}" in out_post, f"ready should cite closing crew thread request #{shift_req_mid}: {out_post}"
        assert f"#{post_req_mid}" not in out_post and f"#{pre_req_mid}" not in out_post, f"ready must not cite staying-open linked thread requests (#{pre_req_mid}, #{post_req_mid}): {out_post}"

        odea_cli(lead, "crew", "ready", str(crew1))
        odea_cli(watch, "crew", "ready", str(crew1), "--confirm")

        _, c_v3 = get_crew(hw_id, crew1)
        assert c_v3["version"] == 3 and c_v3.get("waiting_change") is None, c_v3
        assert int(sql(f"SELECT count(*) FROM crew_threads WHERE thread_id = {ext_tid} AND left_plan_at IS NOT NULL")) == 1
        assert int(sql(f"SELECT count(*) FROM crew_threads WHERE thread_id = {closed_ext_tid} AND left_plan_at IS NOT NULL")) == 1
        assert int(sql(f"SELECT count(*) FROM crew_threads WHERE thread_id = {shift_tid} AND left_plan_at IS NOT NULL")) == 1
        assert int(sql(f"SELECT count(*) FROM thread_participants WHERE thread_id = {ext_tid} AND session_id = {outsider['sid']}")) == 1

        assert sql(f"SELECT state FROM threads WHERE id = {ext_tid}") == "open", "linked thread dropped from plan must stay open"
        assert sql(f"SELECT state FROM threads WHERE id = {closed_ext_tid}") == "closed", "already-closed linked thread must stay closed"
        assert sql(f"SELECT state FROM threads WHERE id = {shift_tid}") == "closed", "crew-created thread dropped from plan must close"

        pins_after = int(sql(f"SELECT count(*) FROM crew_thread_pins WHERE thread_id = {ext_tid}"))
        assert pins_after == 0, f"expected plan pins removed after detach, got {pins_after}"
        plan_wk_after = thread_wakeup_by_number(ext_tid, plan_wk_num)
        man_wk_after = thread_wakeup_by_number(ext_tid, man_wk_num)
        assert plan_wk_after.get("state") == "stopped", f"expected plan wakeup stopped after detach: {plan_wk_after}"
        assert man_wk_after.get("state") == "active", f"expected manual wakeup to survive detach: {man_wk_after}"

        owner("POST", f"/api/v3/threads/{shift_tid}/reopen", {"reason": "Reopen dropped crew thread for ordinary use"})
        assert sql(f"SELECT state FROM threads WHERE id = {shift_tid}") == "open"

        now_iso = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        odea_cli(watch, "mandate", str(ext_tid), "Watch manages detached linked thread", "--human", now_iso)
        odea_cli(watch, "mandate", str(shift_tid), "Watch manages reopened dropped crew thread", "--human", now_iso)

        rc_ren1, out_ren1 = odea_cli(watch, "rename", str(ext_tid), "Detached Linked Block", ok=False)
        assert rc_ren1 != 0 and "structure_agreement_needed" in out_ren1 and "The plan says nothing of this thread" in out_ren1, f"expected ordinary-thread agreement on detached linked rename, got rc={rc_ren1} {out_ren1}"
        assert "structure_refuses" not in out_ren1 and "fixed once it is open" not in out_ren1, out_ren1
        m_ag1 = re.search(r"Agreement (\d+)", out_ren1)
        assert m_ag1 is not None, out_ren1
        owner("POST", f"/api/v3/agreements/{m_ag1.group(1)}/answer", {"answer": "yes"})
        assert call("GET", f"/api/v3/threads/{ext_tid}")["subject"] == "Detached Linked Block"
        odea_cli(watch, "close", str(ext_tid), "Close detached linked in block", "--confirm")
        assert sql(f"SELECT state FROM threads WHERE id = {ext_tid}") == "closed"

        rc_ren2, out_ren2 = odea_cli(watch, "rename", str(shift_tid), "Detached Crew Block", ok=False)
        assert rc_ren2 != 0 and "structure_agreement_needed" in out_ren2 and "The plan says nothing of this thread" in out_ren2, f"expected ordinary-thread agreement on detached crew rename, got rc={rc_ren2} {out_ren2}"
        assert "structure_refuses" not in out_ren2 and "fixed once it is open" not in out_ren2, out_ren2
        m_ag2 = re.search(r"Agreement (\d+)", out_ren2)
        assert m_ag2 is not None, out_ren2
        owner("POST", f"/api/v3/agreements/{m_ag2.group(1)}/answer", {"answer": "yes"})
        assert call("GET", f"/api/v3/threads/{shift_tid}")["subject"] == "Detached Crew Block"
        odea_cli(watch, "close", str(shift_tid), "Close reopened crew thread in block", "--confirm")
        assert sql(f"SELECT state FROM threads WHERE id = {shift_tid}") == "closed"

        owner("POST", f"/api/v3/threads/{ext_tid}/reopen", {"reason": "Reopen linked thread for observe check"})
        owner("POST", f"/api/v3/threads/{shift_tid}/reopen", {"reason": "Reopen crew thread for observe check"})
        owner("POST", f"/api/v3/ui/crews/{crew1}/mode", {"mode": "observe", "reason": "Verify 0 false gap on detached threads"})

        obs_before = int(sql(f"SELECT count(*) FROM structure_observations WHERE crew_id = {crew1} AND thread_id IN ({ext_tid}, {shift_tid}) AND verdict <> 'yes'"))
        odea_cli(watch, "close", str(ext_tid), "Close detached linked in observe", "--confirm")
        assert sql(f"SELECT state FROM threads WHERE id = {ext_tid}") == "closed"

        owner("POST", f"/api/v3/threads/{ext_tid}/reopen", {"reason": "Reopen linked thread for seat leave and outsider check"})
        odea_cli(lead, "leave", str(ext_tid), "Lead leaves detached linked thread", "--confirm")
        odea_cli(watch, "leave", str(ext_tid), "Watch leaves detached linked thread", "--confirm")

        odea_cli(outsider, "mandate", str(ext_tid), "Outsider manages detached linked thread", "--human", now_iso)
        ren_ext_obs = odea_cli(outsider, "rename", str(ext_tid), "Detached Linked Observe", as_json=True)
        assert ren_ext_obs.get("subject") == "Detached Linked Observe", ren_ext_obs
        odea_cli(outsider, "close", str(ext_tid), "Outsider closes detached linked in observe", "--confirm")
        assert sql(f"SELECT state FROM threads WHERE id = {ext_tid}") == "closed"

        owner("POST", f"/api/v3/admin/threads/{shift_tid}/rename", {"subject": "Detached Crew Observe"})
        assert call("GET", f"/api/v3/threads/{shift_tid}")["subject"] == "Detached Crew Observe"
        odea_cli(watch, "close", str(shift_tid), "Close reopened crew thread in observe", "--confirm")
        assert sql(f"SELECT state FROM threads WHERE id = {shift_tid}") == "closed"

        obs_after = int(sql(f"SELECT count(*) FROM structure_observations WHERE crew_id = {crew1} AND thread_id IN ({ext_tid}, {shift_tid}) AND verdict <> 'yes'"))
        assert obs_after == obs_before, f"false gap recorded on detached threads: before={obs_before} after={obs_after} rows={sql(f'SELECT thread_id, gesture, verdict, reason FROM structure_observations WHERE crew_id = {crew1} AND thread_id IN ({ext_tid}, {shift_tid}) AND verdict <> \'yes\'')}"

        owner("POST", f"/api/v3/ui/crews/{crew1}/mode", {"mode": "block", "reason": "Verify outsider direct rename/close in block once seats left"})
        owner("POST", f"/api/v3/threads/{ext_tid}/reopen", {"reason": "Reopen linked thread for outsider block check"})
        ren_out_blk = odea_cli(outsider, "rename", str(ext_tid), "Detached Linked Outsider Block", as_json=True)
        assert ren_out_blk.get("subject") == "Detached Linked Outsider Block", ren_out_blk
        odea_cli(outsider, "close", str(ext_tid), "Outsider closes detached linked in block", "--confirm")
        assert sql(f"SELECT state FROM threads WHERE id = {ext_tid}") == "closed"

        owner("POST", f"/api/v3/ui/crews/{crew1}/mode", {"mode": "observe", "reason": "Verify seated observe rename has zero forbidden observation"})
        owner("POST", f"/api/v3/threads/{shift_tid}/reopen", {"reason": "Reopen crew thread for seated observe rename check"})
        ren_shift_obs = odea_cli(watch, "rename", str(shift_tid), "Detached Crew Seated Observe", as_json=True)
        assert ren_shift_obs.get("subject") == "Detached Crew Seated Observe", ren_shift_obs
        forb_obs = int(sql(f"SELECT count(*) FROM structure_observations WHERE crew_id = {crew1} AND thread_id IN ({ext_tid}, {shift_tid}) AND reason = 'forbidden'"))
        assert forb_obs == 0, f"unexpected forbidden observation on detached threads: {forb_obs}"

        owner("POST", f"/api/v3/ui/crews/{crew1}/remove", {"reason": "Test waiting_remove cancel", "apply_now": False})
        _, c_wrem = get_crew(hw_id, crew1)
        assert (c_wrem.get("waiting_change") or {}).get("gesture") == "remove", c_wrem
        owner("DELETE", f"/api/v3/ui/crews/{crew1}/waiting")
        _, c_after_cw = get_crew(hw_id, crew1)
        assert c_after_cw.get("waiting_change") is None, c_after_cw

        return "v1->v2->v3: change card staying_threads=['HW Log']; wait text open/closed/crew exact; ready cites only closing crew req; detached linked stays open (plan wakeup stopped, manual wakeup active, plan pin removed); close+rename OK in block & observe (0 false gap) for linked & reopened crew threads; CancelWaiting OK"

    check("v1->v2 ApplyWaiting, v2->v3 auto-apply via ready, CancelWaiting, and linked_at pre/post request boundary", case5_evolution_and_linked_at)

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
