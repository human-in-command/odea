#!/usr/bin/env python3
"""Administrator account, one enrolled machine and the connector configuration."""

import json
import os
import subprocess
from pathlib import Path

from api import ADMIN_PASSWORD, Api

MACHINE = "bench-laptop"


def main():
    state = Path(os.environ["SCREENS_STATE"])
    home = state / "home"
    root = home / "work"
    fakes = Path(__file__).resolve().parent / "fake-tool"
    repos = [root / "demo-shop", root / "demo-docs"]
    for folder in [*repos, home / "bin", home / ".odea", home / "fake-agent", home / ".vibe", home / ".grok"]:
        folder.mkdir(parents=True, exist_ok=True)
    (home / "bin" / "odea").symlink_to(os.environ["SCREENS_CONNECTOR"])
    for repo in repos:
        for args in (["init", "--quiet"],
                     ["-c", "user.name=bench", "-c", "user.email=bench@example.com",
                      "commit", "--quiet", "--allow-empty", "-m", "init"]):
            subprocess.run(["git", "-C", str(repo), *args], check=True)
    (home / ".vibe" / ".env").write_text("MISTRAL_API_KEY=placeholder\n")
    (home / ".grok" / "config.toml").write_text(
        "[features]\ntelemetry = false\n[telemetry]\ntrace_upload = false\n[cli]\nauto_update = false\n"
        "[harness]\ndisable_workspace_teleport = true\n[diagnostics]\nerror_reporting = false\n")
    (home / ".grok" / "auth.json").write_text('{"access_token":"placeholder","user_id":"trial"}')

    api = Api()
    _, _, headers = api.request("POST", "/api/v3/ui/setup", {
        "login": "admin", "email": "admin@example.com", "display_name": "Alice",
        "organization_name": "Demo", "personal_code": ADMIN_PASSWORD,
    }, {"X-Odea-Interface": "1"})
    cookie = next(v.split(";")[0] for v in headers.get_all("Set-Cookie")
                  if v.startswith("__Host-odea_interface="))
    api.owner = {"Cookie": cookie, "X-Odea-Interface": "1"}
    enrolled = api.call("POST", "/api/v3/enroll", {"machine": MACHINE, "account": "admin"})
    api.call("POST", f"/api/v3/admin/enrollments/{enrolled['user_code']}/approve", {}, api.owner)
    token = api.call("POST", "/api/v3/enroll/token", {"device_code": enrolled["device_code"]})["token"]
    (home / ".odea" / "token").write_text(token + "\n")
    (home / ".odea" / "config.json").write_text(json.dumps({
        "url": os.environ["SCREENS_URL"],
        "token_file": str(home / ".odea" / "token"),
        "discovery": {"roots": [str(root)]},
        "tools": {
            "vibe": {"binary": str(fakes / "vibe"), "models": ["e2e-model"]},
            "grok": {"binary": str(fakes / "grok"), "models": ["grok-e2e"]},
        },
    }))
    (state / "base.json").write_text(json.dumps({
        "token": token, "owner": api.owner, "machine": MACHINE, "password": ADMIN_PASSWORD,
        "home": str(home), "root": str(root), "repos": [str(r) for r in repos],
    }))


if __name__ == "__main__":
    main()
