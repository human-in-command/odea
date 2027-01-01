"""Two Linux accounts on one computer with systemd. After the same setup, one part: files or launches."""

import sys

from odea_trial import Odea, finish, last, say, sh, wait

URL = "http://127.0.0.1:7820"
odea = Odea()
name = {}


def as_user(user, command, timeout=120, given=None, quiet=False):
    return sh(f"{login(user)} {quoted("cd; " + command)}", timeout, given, quiet)


def login(user):
    """A clean login shell, as sudo -iu gives by default: the runner keeps its own variables through sudo."""
    return (f"sudo -H -u {user} env -i HOME=/home/{user} USER={user} LOGNAME={user} SHELL=/bin/bash TERM=xterm LANG=C.UTF-8"
            " PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin bash -lc")


def quoted(text):
    return "'" + text.replace("'", "'\\''") + "'"


def journal(user, tail, quiet=True):
    return sh(f"sudo journalctl --no-pager -o cat _UID=$(id -u {user}) _SYSTEMD_USER_UNIT=odea.service | {tail}", quiet=quiet)[1]


def in_session(user, thread, script, text):
    """An agent of this account runs a script; returns what it printed."""
    as_user(user, f"cat > ~/trial/{script}.sh", given=text)
    odea.write(thread, f"Run it. TRIAL:run:{script}")
    wait(f"{script} run by the agent of {user}", lambda: as_user(user, f"test -f ~/trial/{script}.out", quiet=True)[0] == 0)
    return as_user(user, f"cat ~/trial/{script}.out")[1]


say("--- B1. two accounts, two odea install")
sh("echo '127.0.0.1 api.mistral.ai' | sudo tee -a /etc/hosts")
sh("sudo useradd -m -s /bin/bash alice; sudo adduser --disabled-password --gecos '' bob")
say("rights of the homes as Ubuntu makes them: useradd " + sh("sudo stat -c %a /home/alice")[1] + ", adduser " + sh("sudo stat -c %a /home/bob")[1])
for user in ("alice", "bob"):
    sh(f"sudo loginctl enable-linger {user}")
    as_user(user, f"bash {sys.argv[1]}/home.sh")
    wait(f"systemd of {user}", lambda: as_user(user, "XDG_RUNTIME_DIR=/run/user/$(id -u) systemctl --user is-system-running", quiet=True)[1] in ("running", "degraded"), 30)

line = f"curl -fsS {URL}/api/v3/installer | sh -s -- "
command = f"{login('alice')} \"cd; {line}{odea.code()}\""
status, output = sh(f"(sleep 12; printf '\\n'; sleep 30) | timeout 80 script -qec '{command}' /dev/null", 150)
say(f"alice, the line of the Machines screen in a terminal, Enter pressed: exit {status}, says: {last(output, 3)}; machines: {odea.names()}")
if not odea.names():
    status, output = as_user("alice", f"~/.odea/bin/odea install --yes --url {URL} --code {odea.code()}")
    say(f"alice, odea install --yes: exit {status}, says: {last(output, 3)}; machines: {odea.names()}")
first = odea.names()[0][1]
name["alice"] = first

code = odea.code()
as_user("bob", line + code)
status, output = as_user("bob", f"~/.odea/bin/odea install --yes --url {URL} --code {code}")
say(f"bob, same computer name proposed: exit {status}, says: {last(output, 2)}; machines: {odea.names()}")
name["bob"] = "second-account"
status, output = as_user("bob", f"~/.odea/bin/odea install --yes --url {URL} --code {code} --machine second-account")
say(f"bob, the same code with --machine second-account: exit {status}, says: {last(output, 2)}; machines: {odea.names()}")
if not odea.machine("second-account"):
    status, output = as_user("bob", f"~/.odea/bin/odea install --yes --url {URL} --code {odea.code()} --machine second-account")
    say(f"bob, a new code with --machine: exit {status}, says: {last(output, 2)}; machines: {odea.names()}")
for user in ("alice", "bob"):
    say(f"service of {user}: " + as_user(user, "XDG_RUNTIME_DIR=/run/user/$(id -u) systemctl --user is-active odea")[1]
        + ", variables: " + as_user(user, "env | cut -d= -f1 | sort | tr '\\n' ' '", quiet=True)[1])
say("services: " + sh("ps -eo user,args | grep '[o]dea connector'")[1].replace("\n", " | "))

thread, session = {}, {}
for user in ("alice", "bob"):
    machine, home = name[user], f"/home/{user}"
    wait(f"{machine} declares its tool", lambda: odea.has_tool(machine))
    odea.allow(machine, home)
    wait(f"{machine} applies the choices", lambda: "1 project(s) enabled" in journal(user, "grep 'choices applied' | tail -1"), 120)
    thread[user], session[user] = odea.launch(machine, home, f"worker of {user}")
    say(f"session on {machine}: answered {bool(session[user] and odea.ask(thread[user], f'hello-{user}'))}, "
        + last(as_user(user, "grep turn: ~/trial/turns.log")[1]))
if not (session["alice"] and session["bob"]):
    for user in ("alice", "bob"):
        journal(user, "tail -60", quiet=False)
    finish()

LOOK = """for file in work/notes.txt .vibe/.env .odea/token .odea/config.json; do
  if head -c 1 "/home/alice/$file" >/dev/null 2>&1; then echo "$file: readable"; else echo "$file: refused"; fi
done
if touch /home/alice/work/from-bob 2>/dev/null; then echo "writing: possible"; else echo "writing: refused"; fi
"""

SPAWN = """odea spawn --new-thread "Trial launch from {user}" --machine {target} --tool vibe --model trial-model \\
  --because "trial of the launch scope" --folder /home/{other}/work/demo --role "{role}" <<'BRIEF'
Wait for the instructions written in this thread.
BRIEF
"""


def spawn(user, other, label):
    role = f"sent by {user} {label}"
    output = in_session(user, thread[user], f"spawn-{label}",
                        SPAWN.format(user=user, other=other, target=name[other], role=role))
    return role, output.endswith("exit 0"), " / ".join(output.splitlines())[:700]


def files():
    say("--- B2. the agent of bob opens the files of alice")
    as_user("alice", "stat -c '%a %n' ~ ~/work/notes.txt ~/.vibe/.env ~/.odea ~/.odea/token ~/.odea/config.json")
    for mode in ("default", "755", "700"):
        if mode != "default":
            sh(f"sudo chmod {mode} /home/alice")
        say(f"home of alice in {mode} ({sh('sudo stat -c %a /home/alice')[1]}): "
            + in_session("bob", thread["bob"], f"look-{mode}", LOOK).replace("\n", ", "))
    say(f"alice still works in 700: {bool(odea.ask(thread['alice'], 'still-there'))}")

    say("--- B4. restart of one account, the other keeps working")
    sh("sudo systemctl stop user@$(id -u alice).service")
    say(f"alice stopped, bob answers: {bool(odea.ask(thread['bob'], 'alone'))}")
    sh("sudo systemctl start user@$(id -u alice).service")
    say(f"alice started again without a login, answers: {bool(odea.ask(thread['alice'], 'back', 120))}")


def launches():
    say("--- B3. launching on the other machine")
    for user in ("alice", "bob"):
        print(user, {k: v for k, v in odea.describe(name[user]).items() if "elsewhere" in k})
    role, accepted, output = spawn("bob", "alice", "one")
    say(f"from the second machine to the first, default setting: {output}")
    role, accepted, output = spawn("alice", "bob", "two")
    say(f"from the first machine to the second, default setting: {output}")
    if accepted:
        wait("session launched from the other machine", lambda: odea.session(name["bob"], role))
        say("it runs as: " + last(as_user("bob", "grep turn: ~/trial/turns.log")[1]))
    status, _ = odea.call("PUT", f"/api/v3/ui/machines/{odea.machine(first)['id']}/launches-elsewhere", {"launches_elsewhere": False})
    role, accepted, output = spawn("alice", "bob", "three")
    say(f"from the first to the second, permission removed on its card ({status}): {output}")


{"files": files, "launches": launches}[sys.argv[2]]()
for user in ("alice", "bob"):
    journal(user, "tail -40", quiet=False)
    as_user(user, "cat ~/trial/turns.log")
finish()
