"""The HTTP and SQL helpers shared by the bootstrap and the seeds."""

import json
import os
import subprocess
import time
import urllib.error
import urllib.request
from pathlib import Path

ADMIN_PASSWORD = "recette-admin-pass-2026"


class Api:
    def __init__(self):
        self.url = os.environ["SCREENS_URL"]
        self.owner = {}
        self.seed = {}
        self.base = {}
        base = Path(os.environ["SCREENS_STATE"]) / "base.json"
        if base.exists():
            self.base = json.loads(base.read_text())
            self.owner = self.base["owner"]

    def request(self, method, path, body=None, headers=None, raw=None, content_type=None):
        data = raw
        hdrs = {"Accept": "application/json", **(headers or {})}
        if raw is not None:
            hdrs["Content-Type"] = content_type or "application/octet-stream"
        elif body is not None:
            data = json.dumps(body).encode()
            hdrs["Content-Type"] = "application/json"
        req = urllib.request.Request(self.url + path, data=data, headers=hdrs, method=method)
        try:
            with urllib.request.urlopen(req, timeout=20) as resp:
                text = resp.read().decode()
                return resp.status, json.loads(text) if text else {}, resp.headers
        except urllib.error.HTTPError as err:
            raise RuntimeError(f"{method} {path}: {err.code} {err.read().decode()[:600]}") from None

    def call(self, method, path, body=None, headers=None, **kwargs):
        return self.request(method, path, body, headers, **kwargs)[1]

    def session(self, agent_type, name, repo, role):
        """Declare a session that no connector runs; returns its headers and identity."""
        token = {"X-Odea-Token": self.base["token"]}
        reply = self.call("POST", "/api/v3/sessions", {
            "agent_type": agent_type, "adapter": agent_type, "name": name, "repo": repo,
            "role": role, "session_key": f"bench-{name}",
        }, token)
        return {**token, "X-Odea-Session": str(reply["session_id"])}, reply["identity"]["handle"]

    def sql(self, statement):
        done = subprocess.run(
            ["docker", "exec", "-i", os.environ["SCREENS_PG"], "psql", "-U", "odea", "-d", "odea_recette",
             "-v", "ON_ERROR_STOP=1", "-At", "-c", statement],
            capture_output=True, text=True)
        if done.returncode:
            raise RuntimeError(f"sql: {done.stderr.strip()}")
        return done.stdout.strip()

    def wait(self, what, ready, seconds=90):
        deadline = time.time() + seconds
        while True:
            value = ready()
            if value:
                return value
            if time.time() > deadline:
                raise RuntimeError(f"still waiting for {what}")
            time.sleep(0.5)

    def turns(self):
        path = Path(self.base["home"]) / "fake-agent" / "turns.log"
        return path.read_text() if path.exists() else ""
