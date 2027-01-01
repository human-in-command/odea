from datetime import datetime, timedelta, timezone
from pathlib import Path

TOOL = "claude-code"
ACCOUNT = "Essai Team"
PROJECTS = ["boutique", "facturation", "catalogue", "vitrine", "relances", "portail"]
FLEET = [("atelier", 3, 3), ("chantier", 30, 6), ("calcul", 70, 11), ("reserve", 0, 3)]
WORKING = {"atelier": 2, "chantier": 7, "calcul": 12, "reserve": 0}
ROLES = ["Development", "Review", "Catalogue pictures", "Tests", "Documentation"]


def seed(api):
    base = api.base
    names = PROJECTS + [f"projet-{n}" for n in range(1, 6)]
    for name, sessions, projects in FLEET:
        token = base["token"] if name == base["machine"] else enroll(api, name)
        root = base["root"] if name == base["machine"] else f"/home/bench/{name}"
        repos = [str(Path(root) / project) for project in names[:projects]]
        folders = [root, f"/home/bench/{name}-annexe"] if name == "calcul" else [root]
        declare(api, token, folders, repos)
        machine_id = api.wait(f"{name} to declare", lambda: declared(api, name))["id"]
        trusted = [] if name == "chantier" else [("trusted_root", root)]
        choices = [("tool", TOOL), *[("root", folder) for folder in folders], *trusted,
                   *[("repository", repo) for repo in repos]]
        for kind, key in choices[:-1] if name == "chantier" else choices:
            api.call("POST", "/api/v3/ui/machines/choices",
                     {"machine_id": machine_id, "kind": kind, "key": key, "state": "confirmed"}, api.owner)
        opened = [open_session(api, token, f"{name}-{at}", names[(at * at) % projects], ROLES[at % len(ROLES)])
                  for at in range(sessions)]
        if WORKING[name]:
            at_work(api, token, opened[:WORKING[name]])
    api.call("POST", "/api/v3/enroll", {"machine": "bureau", "account": "admin"})
    return {}


def enroll(api, name):
    asked = api.call("POST", "/api/v3/enroll", {"machine": name, "account": "admin"})
    api.call("POST", f"/api/v3/admin/enrollments/{asked['user_code']}/approve", {}, api.owner)
    return api.call("POST", "/api/v3/enroll/token", {"device_code": asked["device_code"]})["token"]


def declare(api, token, folders, repos):
    machine = {"X-Odea-Token": token}
    api.call("PUT", "/api/v3/connector/tool-accounts", {"tool_accounts": [
        {"provider": "anthropic", "label": ACCOUNT, "type": "subscription", "identifier": f"essai:{ACCOUNT}",
         "state": "confirmed", "tools": [TOOL], "reliability": "official",
         "quotas": [{"scope": "", "window": "5h", "utilization": 35.0}]}]}, machine)
    api.call("PUT", "/api/v3/connector/installations", {
        "roots": folders,
        "system": {"os": "linux", "version": "Debian 12", "arch": "amd64"},
        "connector": {"version": "1.4.2", "fingerprint": ""},
        "inventory": {"tools": [], "roots": [{"path": folder, "state": "detected"} for folder in folders],
                      "tool_accounts": []},
        "installations": [{"tool": TOOL, "version": "1.0", "available_version": "1.1",
                           "repositories": [{"name": Path(repo).name, "path": repo} for repo in repos],
                           "accounts": [{"provider": "anthropic", "account_key": f"essai:{ACCOUNT}",
                                         "account_label": ACCOUNT, "account_type": "subscription"}]}],
    }, machine)


def declared(api, name):
    for item in api.call("GET", "/api/v3/machines", headers=api.owner)["machines"]:
        if item["machine"] == name and any(i.get("tool") == TOOL for i in item.get("installations", [])):
            return item
    return None


def open_session(api, token, name, repo, role):
    return api.call("POST", "/api/v3/sessions", {
        "agent_type": TOOL, "adapter": TOOL, "name": name, "repo": repo, "role": role,
        "session_key": f"bench-{name}",
    }, {"X-Odea-Token": token})["session_id"]


def at_work(api, token, session_ids):
    since = (datetime.now(timezone.utc) - timedelta(minutes=7)).isoformat()
    api.call("PUT", "/api/v3/connector/activity", {"sessions": [
        {"session_id": session_id, "activity": {"state": "working", "since": since}}
        for session_id in session_ids]}, {"X-Odea-Token": token})
