def seed(api):
    session = api.session("claude-code", "essai-erin", "atlas", "Planner")
    machine = {name: value for name, value in session.items() if name != "X-Odea-Session"}
    accounts = [{"provider": "anthropic", "label": label, "type": "subscription", "identifier": f"essai:{label}",
                 "state": "confirmed", "tools": ["claude-code"], "reliability": "official",
                 "quotas": [{"scope": "", "window": "5h", "utilization": used}]}
                for label, used in (("Essai Team", 35.0), ("Essai Solo", 80.0), ("Essai Spare", 5.0))]
    api.call("PUT", "/api/v3/connector/tool-accounts", {"tool_accounts": accounts}, machine)
    panel = api.call("GET", "/api/v3/ui/quotas", None, api.owner)
    thread = api.call("POST", "/api/v3/threads",
                      {"subject": "Subscription settings", "goal": "Settings", "participants": ["admin@odea"]}, session)
    return {"session": session, "thread": thread["id"], "panel": panel}
