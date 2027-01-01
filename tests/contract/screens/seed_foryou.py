def seed(api):
    out = {}
    for name, roles in (("checkout", ("normal", "background")), ("migration", ("blocking",)),
                        ("release", ("timed", "urgent"))):
        headers, _ = api.session("codex", f"demo-{name}", "demo-shop", "Planner")
        for role in roles:
            out[role] = {"headers": headers}
    return out
