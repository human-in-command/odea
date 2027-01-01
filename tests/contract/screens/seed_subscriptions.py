MACHINE = "bench-billing"
NAMES = ("Essai Team", "Essai Solo", "Essai Spare")


def seed(api):
    enrolled = api.call("POST", "/api/v3/enroll", {"machine": MACHINE, "account": "admin"})
    api.call("POST", f"/api/v3/admin/enrollments/{enrolled['user_code']}/approve", {}, api.owner)
    token = api.call("POST", "/api/v3/enroll/token", {"device_code": enrolled["device_code"]})["token"]
    machine = {"X-Odea-Token": token}
    api.call("PUT", "/api/v3/connector/tool-accounts", {"tool_accounts": [
        {"provider": "anthropic", "label": label, "type": "subscription", "identifier": f"essai:{label}",
         "state": "confirmed", "tools": ["claude-code"], "reliability": "official",
         "quotas": [{"scope": "", "window": "5h", "utilization": used}]}
        for label, used in zip(NAMES, (35.0, 80.0, 5.0))]}, machine)
    asker = api.call("POST", "/api/v3/sessions", {
        "agent_type": "claude-code", "adapter": "claude-code", "name": "demo-settings", "repo": "demo-shop",
        "role": "Planner", "session_key": "bench-demo-settings"}, machine)
    headers = {**machine, "X-Odea-Session": str(asker["session_id"])}
    thread = api.call("POST", "/api/v3/threads", {
        "subject": "Subscription settings", "goal": "Try the setting card",
        "participants": ["admin@odea"]}, headers)["id"]
    return {"headers": headers, "thread": thread}
