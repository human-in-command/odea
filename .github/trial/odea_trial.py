"""What both trials share: the first account, the machines, a session and its replies."""

import json
import os
import subprocess
import time
import urllib.error
import urllib.request

BASE = "http://127.0.0.1:7820"
PROBLEMS = []
if os.environ.get("RUNNER_ENVIRONMENT") != "github-hosted":
    raise SystemExit("throwaway GitHub machines only")


def say(text):
    line = f"RESULT {text}"
    print(line, flush=True)
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as summary:
        summary.write(line + "\n\n")


def sh(command, timeout=120, given=None, quiet=False):
    """Runs a command as typed, shows it with its output, and returns (exit code, output)."""
    try:
        done = subprocess.run(["bash", "-c", command], input=given, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                              text=True, errors="replace", timeout=timeout)
        code, output = done.returncode, done.stdout.strip()
    except subprocess.TimeoutExpired as late:
        code, output = 124, (late.stdout or b"").decode(errors="replace").strip()
    if not quiet:
        print(f"$ {command}\n{output}\n[exit {code}]", flush=True)
    return code, output


def last(output, count=1):
    return " / ".join(line.strip() for line in output.splitlines()[-count:])


def wait(what, check, seconds=90):
    end = time.time() + seconds
    while time.time() < end:
        found = check()
        if found:
            return found
        time.sleep(1)
    PROBLEMS.append(what)
    say(f"NOT SEEN after {seconds} s: {what}")
    return None


def finish():
    say(f"end of the trial, {len(PROBLEMS)} step(s) not seen: {PROBLEMS}")
    raise SystemExit(1 if PROBLEMS else 0)


class Odea:
    def __init__(self):
        body = {"login": "emma", "email": "emma@example.test", "personal_code": "trial-pass-2027"}
        request = urllib.request.Request(BASE + "/api/v3/ui/setup", json.dumps(body).encode(),
                                         {"Content-Type": "application/json", "X-Odea-Interface": "1"})
        with urllib.request.urlopen(request, timeout=20) as answer:
            cookies = answer.headers.get_all("Set-Cookie") or []
        self.cookie = "; ".join(c.split(";")[0] for c in cookies)

    def call(self, method, path, body=None):
        headers = {"Content-Type": "application/json", "X-Odea-Interface": "1", "Cookie": self.cookie}
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(BASE + path, data, headers, method=method)
        try:
            with urllib.request.urlopen(request, timeout=30) as answer:
                return answer.status, json.loads(answer.read() or b"{}")
        except urllib.error.HTTPError as refused:
            raw = refused.read().decode(errors="replace")
            print(f"{method} {path}: {refused.code} {raw[:600]}", flush=True)
            return refused.code, {}

    def code(self, machine=None):
        return self.call("POST", "/api/v3/ui/installations", {"machine": machine} if machine else {})[1]["code"]

    def machines(self):
        return [m for m in self.call("GET", "/api/v3/machines")[1].get("machines", [])]

    def machine(self, name):
        return next((m for m in self.machines() if m.get("machine") == name), None)

    def names(self):
        return [(m.get("id"), m.get("machine")) for m in self.machines()]

    def describe(self, name):
        found = self.machine(name) or {}
        plain = {k: v for k, v in found.items() if not isinstance(v, (list, dict))}
        print(f"machine {name}: {json.dumps(plain)}", flush=True)
        return plain

    def has_tool(self, name):
        found = self.machine(name) or {}
        return any(i.get("tool") == "vibe" and i.get("credential_missing") is not True
                   for i in found.get("installations") or [])

    def session(self, machine, role):
        found = self.machine(machine) or {}
        return next((s for s in found.get("sessions") or [] if s.get("role") == role), None)

    def allow(self, name, home):
        """What the owner ticks on the card of the machine: the tool, the folder, the project."""
        number = self.machine(name)["id"]
        for kind, key in (("tool", "vibe"), ("root", home), ("repository", f"{home}/work/demo")):
            status, _ = self.call("POST", "/api/v3/ui/machines/choices",
                                  {"machine_id": number, "kind": kind, "key": key, "state": "confirmed"})
            print(f"choice {kind} {key}: {status}", flush=True)

    def launch(self, name, home, role):
        """Launches a session and returns (thread, session) once its first turn has run."""
        opened = {}

        def start():
            status, answer = self.call("POST", "/api/v3/ui/sessions/launch", {
                "new_thread": {"subject": f"Trial {role}"}, "machine": name, "tool": "vibe",
                "model": "trial-model", "folder": f"{home}/work/demo", "role": role,
                "brief": "Wait for the instructions written in this thread."})
            opened.update(answer)
            return status == 201

        if not wait(f"launch accepted on {name}", start, 60):
            return None, None
        return opened["thread_id"], wait(f"session {role} on {name}", lambda: self.session(name, role))

    def write(self, thread, text):
        return self.call("POST", "/api/v3/ui/message", {"thread_id": thread, "content": text})[0]

    def reply(self, thread, word):
        items = self.call("GET", f"/api/v3/threads/{thread}/messages")[1].get("items", [])
        return next((m for m in items if (m.get("content") or "").strip() == f"reply:{word}"), None)

    def ask(self, thread, word, seconds=90):
        """Sends a message that wakes the session, and returns its reply."""
        self.write(thread, f"Please answer. TRIAL:write:{thread}:{word}")
        return wait(f"reply {word} in thread {thread}", lambda: self.reply(thread, word), seconds)
