def seed(api):
    out = {}
    for name, roles in (("checkout", ("normal", "background")), ("migration", ("blocking",)),
                        ("release", ("timed", "urgent"))):
        headers, _ = api.session("codex", f"demo-{name}", "demo-shop", "Planner")
        thread = api.call("POST", "/api/v3/threads", {
            "subject": f"Demo {name}", "goal": "Try For you", "participants": ["admin@odea"]}, headers)["id"]
        for role in roles:
            out[role] = {"headers": headers, "thread": thread}
    return out
