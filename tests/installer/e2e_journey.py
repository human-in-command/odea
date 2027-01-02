#!/usr/bin/env python3
"""Post-install non-admin E2E journey up to the first reply from tests/contract/fake-tool."""

from __future__ import annotations

import argparse
import getpass
import json
import os
import platform
import shutil
import subprocess
import sys
import time
import urllib.error
import urllib.request
from http.cookies import SimpleCookie
from pathlib import Path

E2E_ROLE = "local-e2e-dev"
E2E_MODEL = "e2e-model"
POLL_TIMEOUT_S = 90.0
POLL_STEP_S = 0.5


def wait_for(label: str, predicate, timeout: float = POLL_TIMEOUT_S) -> None:
    deadline = time.monotonic() + timeout
    while not predicate():
        if time.monotonic() > deadline:
            raise RuntimeError(f"timed out after {timeout:.0f}s waiting for {label}")
        time.sleep(POLL_STEP_S)


class LocalAPIClient:
    def __init__(self, base_url: str) -> None:
        self.base_url = base_url.rstrip("/")
        self.cookie = ""

    def call(self, method: str, path: str, body: dict | None = None, *, ui: bool = True) -> tuple[int, dict]:
        data = json.dumps(body).encode("utf-8") if body is not None else None
        headers = {"Accept": "application/json"}
        if data is not None:
            headers["Content-Type"] = "application/json"
        if ui:
            headers["X-Odea-Interface"] = "1"
        if self.cookie:
            headers["Cookie"] = f"__Host-odea_interface={self.cookie}"
        req = urllib.request.Request(self.base_url + path, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=30) as resp:
                raw = resp.read().decode("utf-8")
                for val in resp.headers.get_all("Set-Cookie") or []:
                    c = SimpleCookie()
                    c.load(val)
                    if "__Host-odea_interface" in c and c["__Host-odea_interface"].value:
                        self.cookie = c["__Host-odea_interface"].value
                return resp.status, (json.loads(raw) if raw else {})
        except urllib.error.HTTPError as exc:
            err_body = exc.read().decode("utf-8", errors="replace")
            raise RuntimeError(f"{method} {path} failed with HTTP {exc.code}: {err_body[:200]}") from exc


def verify_process_owner(pid: int, expected_user: str) -> None:
    sys_name = platform.system()
    if sys_name == "Linux":
        import pwd

        st = os.stat(f"/proc/{pid}")
        actual = pwd.getpwuid(st.st_uid).pw_name
    elif sys_name == "Darwin":
        out = subprocess.check_output(["ps", "-o", "user=", "-p", str(pid)], text=True).strip()
        actual = out
    else:
        ps_cmd = (
            f"$p = Get-CimInstance Win32_Process -Filter \"ProcessId={pid}\"; "
            "$o = Invoke-CimMethod -InputObject $p -MethodName GetOwner; "
            "Write-Output $o.User"
        )
        actual = subprocess.check_output(["powershell", "-NoProfile", "-Command", ps_cmd], text=True).strip()

    if actual.lower() != expected_user.lower():
        raise RuntimeError(f"PID {pid} owned by {actual!r}, expected non-admin user {expected_user!r}")


def verify_non_admin_ownership(home: Path, expected_user: str) -> None:
    server_root = home / ".odea-server"
    srv_pid = int((server_root / "run" / "server.pid").read_text(encoding="utf-8").strip())
    pg_pid = int((server_root / "pgdata" / "postmaster.pid").read_text(encoding="utf-8").splitlines()[0].strip())
    verify_process_owner(srv_pid, expected_user)
    verify_process_owner(pg_pid, expected_user)
    print(f"Verified odea-server (pid={srv_pid}) and postgres (pid={pg_pid}) run as {expected_user}")


def run_journey(base_url: str, fake_tool: Path, expected_user: str) -> None:
    is_win = platform.system() == "Windows"
    home = Path.home().resolve()
    exe_suffix = ".exe" if is_win else ""
    odea_bin = home / ".odea" / "bin" / f"odea{exe_suffix}"
    if not odea_bin.is_file():
        raise RuntimeError(f"installed odea binary missing: {odea_bin}")

    verify_non_admin_ownership(home, expected_user)

    def server_ready() -> bool:
        try:
            with urllib.request.urlopen(f"{base_url}/readyz", timeout=3) as resp:
                return resp.status == 200
        except Exception:
            return False

    wait_for("local odea-server /readyz", server_ready)

    api = LocalAPIClient(base_url)
    status, _ = api.call(
        "POST",
        "/api/v3/ui/setup",
        {
            "login": "localop",
            "email": "localop@example.test",
            "display_name": "Local Operator",
            "organization_name": "Local E2E Org",
            "personal_code": "local-e2e-pass-3780",
        },
    )
    if status != 201 or not api.cookie:
        raise RuntimeError(f"first-run setup failed with status {status}")
    print("First-run setup completed")

    work_root = home / "work"
    repo_dir = work_root / "demo"
    vibe_dir = home / ".vibe"
    odea_dir = home / ".odea"
    for folder in (repo_dir, vibe_dir, odea_dir):
        folder.mkdir(parents=True, exist_ok=True)
        if not is_win:
            os.chmod(folder, 0o700)

    for git_args in (
        ["init", "--quiet"],
        ["-c", "user.name=e2e", "-c", "user.email=e2e@example.test", "commit", "--quiet", "--allow-empty", "-m", "init"],
    ):
        subprocess.run(["git", "-C", str(repo_dir), *git_args], check=True, capture_output=True)

    vibe_env = vibe_dir / ".env"
    vibe_env.write_text("MISTRAL_API_KEY=placeholder\n", encoding="utf-8")
    if not is_win:
        os.chmod(vibe_env, 0o600)

    machine_name = f"local-{platform.system().lower()}-3780"
    st, enrolled = api.call("POST", "/api/v3/enroll", {"machine": machine_name, "account": "localop"}, ui=False)
    if st not in (200, 201):
        raise RuntimeError(f"enroll failed: status {st}")
    api.call("POST", f"/api/v3/admin/enrollments/{enrolled['user_code']}/approve", {})
    _, granted = api.call("POST", "/api/v3/enroll/token", {"device_code": enrolled["device_code"]}, ui=False)
    token_value = str(granted.get("token") or "")
    if not token_value:
        raise RuntimeError("enroll/token returned empty token")

    token_path = odea_dir / "token"
    token_path.write_text(token_value + "\n", encoding="utf-8")
    if not is_win:
        os.chmod(token_path, 0o600)

    config_path = odea_dir / "config.json"
    config_doc = {
        "url": base_url,
        "token_file": str(token_path),
        "discovery": {"roots": [str(work_root)]},
        "tools": {"vibe": {"binary": str(fake_tool), "models": [E2E_MODEL]}},
    }
    config_path.write_text(json.dumps(config_doc, indent=2) + "\n", encoding="utf-8")
    if not is_win:
        os.chmod(config_path, 0o600)

    conn_log = home / "connector-e2e.log"
    sock_path = home / ".odea" / "run" / "odea.sock"
    sock_path.parent.mkdir(parents=True, exist_ok=True)

    conn_env = os.environ.copy()
    conn_env["HOME"] = str(home)
    if is_win:
        conn_env["USERPROFILE"] = str(home)
    conn_env["PATH"] = str(odea_bin.parent) + os.pathsep + conn_env.get("PATH", "")
    conn_env["ODEA_URL"] = base_url
    conn_env["ODEA_SOCKET"] = str(sock_path)
    conn_env["ODEA_NO_UPDATE"] = "1"
    conn_env["ODEA_NO_SYSTEMCTL"] = "1"
    conn_env["ODEA_NO_DOCKER"] = "1"
    conn_env["ODEA_NO_STARTUP"] = "1"
    conn_env["ODEA_BROWSER"] = "none"
    conn_env["HTTP_PROXY"] = "http://127.0.0.1:9"
    conn_env["HTTPS_PROXY"] = "http://127.0.0.1:9"
    conn_env["NO_PROXY"] = "127.0.0.1,localhost"

    log_fh = conn_log.open("wb")
    daemon = subprocess.Popen(
        [str(odea_bin), "connector", "--config", str(config_path)],
        env=conn_env,
        stdout=log_fh,
        stderr=subprocess.STDOUT,
    )

    session_info: dict[str, object] = {"machine_id": 0, "session_id": 0, "session_code": ""}

    try:
        def read_machine() -> bool:
            _, res = api.call("GET", "/api/v3/machines")
            for item in res.get("machines") or []:
                if item.get("machine") != machine_name:
                    continue
                session_info["machine_id"] = int(item["id"])
                for sess in item.get("sessions") or []:
                    if sess.get("role") == E2E_ROLE:
                        session_info["session_id"] = int(sess["session_id"])
                        session_info["session_code"] = str(sess.get("code") or "")
                for inst in item.get("installations") or []:
                    if inst.get("tool") == "vibe" and not inst.get("credential_missing"):
                        return True
            return False

        wait_for("connector to declare fake-tool vibe", read_machine)
        machine_id = int(session_info["machine_id"])
        print(f"Connector declared vibe on machine id={machine_id}")

        for kind, key in (("tool", "vibe"), ("root", str(work_root)), ("repository", str(repo_dir))):
            api.call(
                "POST",
                "/api/v3/ui/machines/choices",
                {"machine_id": machine_id, "kind": kind, "key": key, "state": "confirmed"},
            )

        def choices_applied() -> bool:
            if not conn_log.is_file():
                return False
            txt = conn_log.read_text(encoding="utf-8", errors="replace")
            return "owner choices applied" in txt and "1 project(s)" in txt

        wait_for("connector to apply confirmed owner choices", choices_applied)

        _, launched = api.call(
            "POST",
            "/api/v3/sessions/launch",
            {
                "new_thread": {"subject": "One-line installer E2E thread"},
                "machine": machine_name,
                "tool": "vibe",
                "model": E2E_MODEL,
                "folder": str(repo_dir),
                "role": E2E_ROLE,
                "brief": "Wait for instructions in this thread.",
            },
        )
        thread_id = int(launched["thread_id"])
        print(f"Launched fake-tool session in thread id={thread_id}")

        def first_turn_done() -> bool:
            if not conn_log.is_file():
                return False
            txt = conn_log.read_text(encoding="utf-8", errors="replace")
            return read_machine() and int(session_info["session_id"]) > 0 and "first turn completed" in txt

        wait_for("fake-tool session first turn", first_turn_done)
        expected_code = str(session_info["session_code"])
        session_id = int(session_info["session_id"])

        api.call(
            "POST",
            "/api/v3/ui/message",
            {"thread_id": thread_id, "content": f"Please reply. E2E-DO:write:{thread_id}:hello-3780"},
        )

        reply_author = {"code": ""}

        def reply_received() -> bool:
            _, msgs = api.call("GET", f"/api/v3/threads/{thread_id}/messages")
            for item in msgs.get("items") or []:
                content = str(item.get("content") or "")
                if "reply:hello-3780" in content:
                    author = item.get("author") or {}
                    reply_author["code"] = str(author.get("session_code") or "")
                    return True
            return False

        wait_for("first answer reply:hello-3780 from fake-tool", reply_received)
        if reply_author["code"] != expected_code:
            raise RuntimeError(
                f"reply authored by session {reply_author['code']!r}, expected {expected_code!r}"
            )
        print(f"Verified first fake-tool reply 'reply:hello-3780' from session {expected_code}")

        api.call(
            "POST",
            f"/api/v3/ui/sessions/{session_id}/terminate",
            {"reason": "one-line installer E2E complete"},
        )
    except Exception:
        if conn_log.is_file():
            tail = conn_log.read_text(encoding="utf-8", errors="replace").splitlines()[-40:]
            print("=== connector-e2e.log tail ===", file=sys.stderr)
            for line in tail:
                if "token" not in line.lower() and "cookie" not in line.lower():
                    print(line, file=sys.stderr)
        turns_log = home / "fake-vibe" / "turns.log"
        if turns_log.is_file():
            print("=== fake-vibe/turns.log tail ===", file=sys.stderr)
            for line in turns_log.read_text(encoding="utf-8", errors="replace").splitlines()[-30:]:
                print(line, file=sys.stderr)
        raise
    finally:
        daemon.terminate()
        try:
            daemon.wait(timeout=10)
        except subprocess.TimeoutExpired:
            daemon.kill()
            daemon.wait(timeout=5)
        log_fh.close()
        subprocess.run([str(odea_bin), "server", "stop"], env=conn_env, check=False, capture_output=True)


def main() -> int:
    parser = argparse.ArgumentParser(description="Run post-install non-admin E2E up to fake-tool reply.")
    parser.add_argument("--base-url", default="http://127.0.0.1:7820")
    parser.add_argument("--fake-tool", type=Path, required=True)
    parser.add_argument("--expect-user", default=getpass.getuser())
    args = parser.parse_args()
    run_journey(args.base_url, args.fake_tool, args.expect_user)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
