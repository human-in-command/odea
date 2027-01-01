
from pathlib import Path

TOOL = "claude-code"
ACCOUNT = "Essai Team"


def seed(api):
    base = api.base
    machine = {"X-Odea-Token": base["token"]}
    api.call("PUT", "/api/v3/connector/tool-accounts", {"tool_accounts": [
        {"provider": "anthropic", "label": ACCOUNT, "type": "subscription", "identifier": f"essai:{ACCOUNT}",
         "state": "confirmed", "tools": [TOOL], "reliability": "official",
         "quotas": [{"scope": "", "window": "5h", "utilization": 35.0}]}]}, machine)
    repos = [{"name": Path(path).name, "path": path} for path in base["repos"]]
    api.call("PUT", "/api/v3/connector/installations", {
        "roots": [base["root"]],
        "installations": [{"tool": TOOL, "version": "1.0", "repositories": repos,
                           "accounts": [{"provider": "anthropic", "account_key": f"essai:{ACCOUNT}",
                                         "account_label": ACCOUNT, "account_type": "subscription"}]}],
    }, machine)

    def declared():
        for item in api.call("GET", "/api/v3/machines", headers=api.owner)["machines"]:
            if item["machine"] == base["machine"] and any(i.get("tool") == TOOL for i in item.get("installations", [])):
                return item
        return None

    machine_id = api.wait("the declared tool", declared)["id"]
    choices = [("tool", TOOL), ("root", base["root"]), *[("repository", repo) for repo in base["repos"]]]
    for kind, key in choices:
        api.call("POST", "/api/v3/ui/machines/choices",
                 {"machine_id": machine_id, "kind": kind, "key": key, "state": "confirmed"}, api.owner)
    return {"machine_id": machine_id, "tool": TOOL}
