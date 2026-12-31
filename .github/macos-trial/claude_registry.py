import glob
import json
import os
import pty
import signal
import subprocess
import threading
import time
from pathlib import Path

home = Path.home()
work = home / "projects" / "demo"
(home / ".claude.json").write_text(json.dumps({
    "hasCompletedOnboarding": True,
    "theme": "dark",
    "customApiKeyResponses": {"approved": ["placeholder"], "rejected": []},
    "projects": {str(work.resolve()): {"hasTrustDialogAccepted": True}},
}))
os.environ["ANTHROPIC_API_KEY"] = "placeholder"
os.environ["TERM"] = "xterm-256color"
pid, fd = pty.fork()
if pid == 0:
    os.chdir(work)
    os.execvp("claude", ["claude"])


def drain():
    while True:
        try:
            if not os.read(fd, 4096):
                return
        except OSError:
            return


threading.Thread(target=drain, daemon=True).start()
time.sleep(30)
found = glob.glob(str(home / ".claude" / "sessions" / "*.json"))
print("registry files:", len(found))
for name in found:
    entry = json.loads(Path(name).read_text())
    print("keys:", sorted(entry))
    print(json.dumps({k: entry.get(k) for k in ("pid", "procStart", "startedAt", "version", "kind", "entrypoint", "status")}))
    for zone in ("UTC", "America/New_York"):
        out = subprocess.run(["ps", "-o", "lstart=", "-p", str(entry.get("pid"))], capture_output=True, text=True, env=dict(os.environ, TZ=zone, LC_ALL="C"))
        print(f"ps lstart TZ={zone}: {out.stdout.rstrip()!r}")
os.kill(pid, signal.SIGKILL)
