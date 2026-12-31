import glob
import os
import socket
import subprocess
import tempfile
import threading
import time
from pathlib import Path

held = []
server = socket.create_server(("127.0.0.1", 0))


def accept():
    while True:
        held.append(server.accept())
        print("local server: connection accepted, never answered", flush=True)


threading.Thread(target=accept, daemon=True).start()
home = Path(tempfile.mkdtemp())
env = {"HOME": str(home), "PATH": os.environ["PATH"], "ANTHROPIC_API_KEY": "placeholder", "ANTHROPIC_BASE_URL": f"http://127.0.0.1:{server.getsockname()[1]}"}
print("$ date:", subprocess.check_output(["date"], text=True).strip())
agent = subprocess.Popen(["claude", "-p", "hi"], cwd=home, env=env, stdin=subprocess.DEVNULL)
time.sleep(30)
print("claude -p pid:", agent.pid, "still running:", agent.poll() is None)
found = glob.glob(str(home / ".claude" / "sessions" / "*.json"))
print("registry files:", found)
for name in found:
    print(f"$ cat {name}")
    print(Path(name).read_text())
    for zone in ("UTC", "Europe/Paris"):
        out = subprocess.run(["ps", "-o", "lstart=", "-p", str(agent.pid)], capture_output=True, env={"LC_ALL": "C", "TZ": zone})
        print(f"$ LC_ALL=C TZ={zone} ps -o lstart= -p {agent.pid}")
        print(repr(out.stdout))
agent.kill()
