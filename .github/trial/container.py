"""Agents in a container without systemd. Three parts, each on its own server: install, recreate, short."""

import sys
import time

from odea_trial import Odea, finish, last, say, sh, wait

HOME = "/home/agent"
URL = "http://odea:7820"
odea = Odea()


def run(name, volume, command, options=""):
    mount = f"-v {volume}:{HOME}" if volume else ""
    return sh(f"docker run -d --name {name} --hostname {name} --network odea_default "
              f"--add-host api.mistral.ai:127.0.0.1 {mount} {options} trial-agents {command}")


def turns(name):
    sh(f"docker exec {name} cat trial/turns.log")


def serve(name):
    """The machine is there, its owner ticks the project, a session answers."""
    if not wait(f"{name} declares its tool", lambda: odea.has_tool(name)):
        sh(f"docker logs --tail 60 {name}")
        return None, None
    odea.allow(name, HOME)
    wait(f"{name} applies the choices", lambda: "1 project(s) enabled" in sh(f"docker logs {name} 2>&1 | grep 'choices applied' | tail -1", quiet=True)[1], 120)
    thread, session = odea.launch(name, HOME, f"worker of {name}")
    if session:
        answered = odea.ask(thread, "awake")
        say(f"{name}: session {session['session_id']} launched, message received and answered: {bool(answered)}")
    return thread, session


start = ("bash -c '[ -s ~/.odea/token ] || odea enroll --url $ODEA_URL --code $CODE --machine $HOSTNAME || exit 1; exec odea connector'")
fetch = f"mkdir -p .odea/bin && curl -fsS {URL}/api/v3/onboarding/odea/1.4.0/linux-amd64 -o .odea/bin/odea && chmod 755 .odea/bin/odea"


def enrolled(name):
    """The short way: the binary in the volume, then enroll and connector in one start command."""
    sh(f"docker run --rm --network odea_default -v {name}-home:{HOME} trial-agents sh -c '{fetch}'")
    run(name, f"{name}-home", start, f"-e ODEA_URL={URL} -e CODE={odea.code()}")
    return serve(name)


def install():
    say("--- A1. odea install in a container without systemd")
    run("plain", "plain-home", "sleep infinity")
    code = odea.code()
    status, output = sh(f"docker exec plain sh -c 'curl -fsS {URL}/api/v3/installer | sh -s -- {code}'")
    say(f"the line of the Machines screen, without a terminal: exit {status}, says: {last(output)}; machines: {odea.names()}")
    status, output = sh("(sleep 12; printf '\\n'; sleep 25) | timeout 80 script -qec "
                        f"\"docker exec -it plain sh -c 'curl -fsS {URL}/api/v3/installer | sh -s -- {code}'\" /dev/null", 150)
    say(f"the same line in a terminal, Enter pressed: exit {status}, says: {last(output, 3)}; machines: {odea.names()}")
    if not odea.machine("plain"):
        status, output = sh(f"docker exec plain odea install --yes --url {URL} --code {odea.code()}")
        say(f"odea install --yes: exit {status}, says: {last(output, 3)}; machines: {odea.names()}")
    say("files left: " + sh("docker exec plain sh -c 'ls -la .odea .local/bin; cat .odea/config.json'")[1].replace("\n", " | ")[:900])
    status, output = sh("docker exec plain odea install")
    say(f"odea install run again: exit {status}, says: {last(output, 2)}")
    sh("docker rm -f plain")

    say("--- A2. odea connector as the main program, on the volume of that install")
    run("plain", "plain-home", "odea connector")
    thread, session = serve("plain")
    if session:
        sh("docker exec -i plain sh -c 'cat > trial/alarm.sh'",
           given=f'odea wake {thread} "TRIAL:write:{thread}:rang" --in 1m\n')
        odea.write(thread, "Set the alarm. TRIAL:run:alarm")
        wait("alarm set", lambda: "exit" in sh("docker exec plain cat trial/alarm.out", quiet=True)[1], 60)
        sh("docker exec plain cat trial/alarm.out")
        begin = time.time()
        rang = wait("wake-up", lambda: odea.reply(thread, "rang"), 180)
        say(f"wake-up set by the session in one minute: answered {bool(rang)}, {time.time() - begin:.0f} s later")


def recreate():
    thread, session = enrolled("plain")
    if not session:
        finish()
    say("--- A3. container removed, then created again")
    begin = time.time()
    sh("docker stop plain")
    say(f"docker stop: {time.time() - begin:.1f} s, exit code {sh('docker inspect plain --format {{.State.ExitCode}}')[1]}")
    sh("docker rm plain")
    odea.write(thread, f"Written while the container is gone. TRIAL:write:{thread}:late")
    time.sleep(10)
    odea.describe("plain")
    run("plain", "plain-home", "odea connector")
    late = wait("message written meanwhile", lambda: odea.reply(thread, "late"), 120)
    again = odea.ask(thread, "sameplace", 120)
    now = odea.session("plain", "worker of plain") or {}
    say(f"same volume: machines {odea.names()}, session before {session['session_id']}, after {now.get('session_id')}, "
        f"message written meanwhile answered: {bool(late)}, next one: {bool(again)}")
    turns("plain")
    sh("docker rm -f plain")
    run("plain", "plain-home", "odea connector")
    say(f"same volume after a hard kill: answered {bool(odea.ask(thread, 'afterkill', 120))}, machines {odea.names()}")
    sh("docker logs plain")
    sh("docker rm -f plain")

    say("--- A3. created again without its volume")
    run("plain", "", "sleep infinity")
    sh(f"docker exec plain sh -c 'mkdir -p .odea/bin && curl -fsS {URL}/api/v3/onboarding/odea/1.4.0/linux-amd64 -o .odea/bin/odea && chmod 755 .odea/bin/odea'")
    status, output = sh("docker exec plain odea connector", 30)
    say(f"odea connector without a token: exit {status}, says: {last(output)}")
    status, output = sh(f"docker exec plain odea enroll --url {URL} --code {odea.code()} --machine plain")
    say(f"a new code, same name: exit {status}, says: {last(output)}")
    status, output = sh(f"docker exec plain odea enroll --url {URL} --code {odea.code('plain')}")
    say(f"the code of Reconnect: exit {status}, says: {last(output)}; machines {odea.names()}")
    sh("docker exec -d plain sh -c 'odea connector > connector.log 2>&1'")
    wait("plain declares its tool again", lambda: "ready" in sh("docker exec plain cat connector.log", quiet=True)[1], 60)
    odea.write(thread, f"Are you there? TRIAL:write:{thread}:novolume")
    begin = time.time()
    while odea.session("plain", "worker of plain") and not odea.reply(thread, "novolume") and time.time() - begin < 360:
        time.sleep(5)
    now = odea.session("plain", "worker of plain")
    say(f"old session looked at for {time.time() - begin:.0f} s")
    say(f"without the volume: old session {'still listed: ' + str({k: v for k, v in now.items() if not isinstance(v, (list, dict))}) if now else 'no longer listed'}, "
        f"message answered: {bool(odea.reply(thread, 'novolume'))}")
    messages = odea.call("GET", f"/api/v3/threads/{thread}/messages")[1].get("items", [])
    print("\n".join(str(m.get("content"))[:300] for m in messages[-6:]))
    sh("docker exec plain cat connector.log")
    sh("docker rm -f plain")


def short():
    say("--- A4. the short way: enroll, then connector, in one start command")
    thread, session = enrolled("short")
    say(f"enroll then connector: machines {odea.names()}, files " + sh("docker exec short ls -A .odea .local")[1].replace("\n", " "))
    if session:
        sh("docker rm -f short")
        run("short", "short-home", start, f"-e ODEA_URL={URL} -e CODE=AAAA-AAAA")
        say(f"created again with a dead code and the same volume: answered {bool(odea.ask(thread, 'shortagain', 120))}")
    sh("docker logs short")

    say("--- A5. odea install --yes with ODEA_NO_SYSTEMCTL=1")
    run("quiet", "quiet-home", "sleep infinity", "-e ODEA_NO_SYSTEMCTL=1")
    sh(f"docker exec quiet sh -c '{fetch}'")
    status, output = sh(f"docker exec quiet odea install --yes --url {URL} --code {odea.code()}")
    say(f"exit {status}, says: {last(output, 4)}; machines {odea.names()}")


{"install": install, "recreate": recreate, "short": short}[sys.argv[1]]()
finish()
