"""Sessions the connector really runs: two repositories, two handoffs (same tool,
then another one), one session put to sleep and one declared by nothing."""

import json
import os
import re
import traceback

ROLE_BRIEF = "Wait for the instructions written in your threads."


def seed(api):
    base = api.base
    machine = base["machine"]
    out = {"machine": machine, "problems": []}

    def machine_row():
        for row in api.call("GET", "/api/v3/machines", headers=api.owner)["machines"]:
            if row["machine"] == machine:
                return row

    def both_tools():
        row = machine_row()
        tools = {i["tool"] for i in (row or {}).get("installations", []) if not i.get("credential_missing")}
        return row if {"vibe", "grok"} <= tools else None

    machine_id = api.wait("both tools", both_tools)["id"]
    choices = [("tool", "vibe"), ("tool", "grok"), ("root", base["root"]),
               *[("repository", repo) for repo in base["repos"]]]
    for kind, key in choices:
        api.call("POST", "/api/v3/ui/machines/choices",
                 {"machine_id": machine_id, "kind": kind, "key": key, "state": "confirmed"}, api.owner)

    def applied():
        with open(os.environ["SCREENS_CONNECTOR_LOG"], errors="replace") as log:
            return re.search(r"owner choices applied .*: 2 tool\(s\), 1 root\(s\), .*2 project\(s\)", log.read())

    try:
        api.wait("the choices on the machine", applied)
    except RuntimeError as err:
        out["problems"].append(str(err))

    def live(role):
        return [s for s in machine_row()["sessions"] if s.get("role") == role]

    def settled(role, not_id=None):
        found = live(role)
        if len(found) != 1 or found[0]["session_id"] == not_id:
            return None
        sid = found[0]["session_id"]
        return found[0] if f"turn end sid={sid}\n" in api.turns() else None

    def launch(key, role, subject, repo):
        reply = api.call("POST", "/api/v3/ui/sessions/launch", {
            "new_thread": {"subject": subject}, "machine": machine, "tool": "vibe", "model": "e2e-model",
            "folder": base["repos"][repo], "role": role, "brief": ROLE_BRIEF,
        }, api.owner)
        row = api.wait(f"first turn of {role}", lambda: settled(role))
        out[key] = {"sid": row["session_id"], "code": row.get("code"), "thread": reply["thread_id"],
                    "role": role, "subject": subject}

    def handoff(key, tool, model):
        entry = out[key]
        before = entry["sid"]
        api.call("POST", f"/api/v3/ui/sessions/{before}/handoffs",
                 {"reason": "Fresh context before the next step", "tool": tool, "model": model}, api.owner)
        row = api.wait(f"successor of {before}", lambda: settled(entry["role"], before), 120)
        entry.update(before=before, before_code=entry["code"], sid=row["session_id"], code=row.get("code"))

    def sleep(key):
        sid = int(out[key]["sid"])
        api.call("PUT", "/api/v3/ui/settings/auto-handoff", {
            "warm_hibernate_enabled": True, "warm_hibernate_idle_minutes": 10,
            "warm_hibernate_context_min": 10000,
        }, api.owner)
        api.sql(f"""
            UPDATE sessions SET started_at = now() - interval '3 hours' WHERE id = {sid};
            UPDATE messages SET created_at = created_at - interval '2 hours' WHERE author_session = {sid};
            UPDATE activity_minutes SET minute = minute - interval '2 hours' WHERE session_id = {sid};
            INSERT INTO session_metrics (session_id, context_used, context_max, nature, metric_state, measured_at)
            VALUES ({sid}, 120000, 200000, 'fill', 'ok', now())
            ON CONFLICT (session_id) DO UPDATE
            SET context_used = 120000, context_max = 200000, nature = 'fill', metric_state = 'ok', measured_at = now();
        """)
        api.wait("the session to sleep", lambda: api.sql(
            f"SELECT 1 FROM handoffs WHERE session_id = {sid} AND state = 'hibernated'"), 120)

    steps = [
        ("launch same-tool", lambda: launch("same", "Builder", "Checkout page rework", 0)),
        ("launch other-tool", lambda: launch("other", "Reviewer", "Review of the release notes", 1)),
        ("launch sleeper", lambda: launch("asleep", "Writer", "Help pages in two languages", 1)),
        ("handoff same tool", lambda: handoff("same", "vibe", "e2e-model")),
        ("handoff other tool", lambda: handoff("other", "grok", "grok-e2e")),
        ("declare idle session", lambda: out.update(
            declared=api.session("claude-code", "demo-tester", "demo-shop", "Tester")[1])),
        ("sleep", lambda: sleep("asleep")),
    ]
    for label, step in steps:
        try:
            step()
            print(f"  sessions: {label}: ok")
        except Exception:
            out["problems"].append(label)
            print(f"  sessions: {label}: FAILED\n{traceback.format_exc()}")
    print("  sessions: " + json.dumps(out))
    return out
