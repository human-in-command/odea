"""Throwaway trial: backup, handoff, restore, on one version. Never merged."""

from __future__ import annotations

import sys
import json
import os
import re
import shutil
import subprocess
import tempfile
import time
import traceback
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

VERSION = "1.5.0-rc.4"
REPOSITORY = "ghcr.io/human-in-command/odea"
BASE = "http://127.0.0.1:7820"
ROOT = Path(__file__).resolve().parents[2]
FAKES = ROOT / "tests/contract/fake-tool/bench"
ADMIN = {"login": "admin", "personal_code": "bench-admin-pass-2026"}

WORK = Path(tempfile.mkdtemp(prefix="bench-"))
HOME = WORK / "home"
REPO = HOME / "work/demo"
ODEA = HOME / ".odea"
STATE = HOME / "fake-agent"
TURNS = STATE / "turns.log"
CONNECTOR_LOG = WORK / "connector.log"

rows: list[tuple[str, str, str, str]] = []
ctx: dict = {"cookie": "", "token": "", "daemon": None, "phase": ""}


def sh(*args, check=True, **kwargs):
    done = subprocess.run(args, cwd=ROOT, capture_output=True, text=True, **kwargs)
    if check and done.returncode:
        raise AssertionError(f"{' '.join(map(str, args))[:120]} -> {done.returncode}: {(done.stdout + done.stderr)[-1500:]}")
    return done.stdout + done.stderr


def call(method, path, body=None, raw=None, session=None, machine=False, anonymous=False, ok=True):
    headers, data = {}, raw
    if body is not None:
        data, headers["Content-Type"] = json.dumps(body).encode(), "application/json"
    elif raw is not None:
        headers["Content-Type"] = "text/plain"
    if session is not None:
        headers.update({"X-Odea-Token": ctx["token"], "X-Odea-Session": str(session)})
    elif machine:
        headers["X-Odea-Token"] = ctx["token"]
    elif not anonymous:
        headers.update({"Cookie": ctx["cookie"], "X-Odea-Interface": "1"})
    else:
        headers["X-Odea-Interface"] = "1"
    request = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            status, payload, got = response.status, response.read(), response.headers
    except urllib.error.HTTPError as error:
        status, payload, got = error.code, error.read(), error.headers
    if ok and status >= 300:
        raise AssertionError(f"{method} {path} -> {status} {payload[:400]!r}")
    for value in got.get_all("Set-Cookie") or []:
        if value.startswith("__Host-odea_interface=") and session is None:
            ctx["cookie"] = value.split(";", 1)[0]
    if got.get("Content-Type", "").startswith("application/json"):
        payload = json.loads(payload)
    return (status, payload) if not ok else payload


def await_(what, ready, timeout=120):
    deadline = time.monotonic() + timeout
    while True:
        try:
            got = ready()
            if got:
                return got
        except (OSError, AssertionError) as error:
            got = str(error)
        if time.monotonic() > deadline:
            raise AssertionError(f"still waiting for {what} ({str(got)[:200]})")
        time.sleep(1)


def check(point, run, needs=True):
    if not needs:
        rows.append((ctx["phase"], point, "not tried", "an earlier step failed"))
        return None
    started = time.monotonic()
    print(f"=== {ctx['phase']}: {point}", flush=True)
    try:
        detail = run()
    except Exception as error:
        traceback.print_exc()
        rows.append((ctx["phase"], point, "FAILS", str(error)[:300]))
        return None
    rows.append((ctx["phase"], point, "passes", str(detail or "")[:300]))
    print(f"--- passes in {time.monotonic() - started:.0f}s: {detail}", flush=True)
    return detail if detail is not None else True



def image(version):
    return f"{REPOSITORY}:{version}"


def name_image(version):
    with open(ROOT / ".env", "a") as env:
        env.write(f"\nODEA_IMAGE={image(version)}\n")


def ready():
    def seen(label, witness, thread):
    def run():
        for what in ("messages", "requests"):
            got = call("GET", f"/api/v3/threads/{thread}/{what}", session=witness)
            print(f"::group::{what} of {label}")
            print(json.dumps(got, ensure_ascii=False, indent=1)[:8000])
            print("::endgroup::")
        return f"thread {thread} dumped"
    return run


def open_request(witness, requester, target, word):
    since = mark()
    thread = call("POST", "/api/v3/threads", session=witness, body={
        "subject": word, "participants": ["#" + requester["code"], "#" + target["code"]]})["id"]
    call("POST", f"/api/v3/threads/{thread}/requests", session=witness, body={
        "content": f"E2E-ASK:{thread}:{target['code']}:{word}", "recipients": ["#" + requester["code"]]})
    asked = await_(f"the request {word}", lambda: re.search(rf"asked {word} sid={requester['sid']} rc=(\d+)", turns(since)))
    assert asked[1] == "0", turns(since)[-600:]
    await_("the target to receive it", lambda: re.search(
        rf"please answer later {word}[\s\S]*?turn end sid={target['sid']}\n", turns(since)))
    return thread


def main():
    witness = declare()
    first = open_request(witness, kept, source, "open-one")
    backups = WORK / "backups"
    backups.mkdir()

    ctx["phase"] = "B. backup, then handoff"
    assert check("deploy/backup.sh", lambda: sh("deploy/backup.sh", str(backups)).strip().splitlines()[-1].split("/")[-1])
    ready()
    archive = next(backups.glob("*.tar.gz"))
    successor = handoff(source)
    check("handoff after the backup", lambda: f"{source['sid']} #{source['code']} -> {successor['sid']} #{successor['code']}")
    check("the open request before the restore", seen("open-one before the restore", witness, first))

    ctx["phase"] = "C. restore while the connector is off"
    stop_daemon()
    assert check("deploy/restore.sh --force", lambda: (
        sh("deploy/restore.sh", "--force", str(archive)), ready(), f"running {running_version()}")[2])
    call("POST", "/api/v3/ui/login", {"login": "admin", "code": ADMIN["personal_code"]}, anonymous=True)
    opened = check("a request written while the connector is off", lambda: call(
        "POST", "/api/v3/threads", session=witness,
        body={"subject": "while-off", "participants": ["#" + source["code"]]})["id"])
    if opened:
        check("that request is accepted", lambda: json.dumps(call(
            "POST", f"/api/v3/threads/{opened}/requests", session=witness,
            body={"content": "please answer later while-off", "recipients": ["#" + source["code"]]}))[:250])
        check("what its writer sees, connector off", seen("while-off, connector off", witness, opened))

    ctx["phase"] = "D. connector started again"
    since, log_since = mark(), len(CONNECTOR_LOG.read_text())
    start_daemon(updates=False)
    time.sleep(420)
    check("request open at backup time, 7 min later", seen("open-one after", witness, first))
    if opened:
        check("request written while off, 7 min later", seen("while-off after", witness, opened))
    check("state", lambda: snapshot_sessions("7 minutes after the start"))
    print("::group::everything the sessions were told since the start")
    print(turns(since)[-12000:] or "(no turn at all)")
    print("::endgroup::")
    print("::group::connector log since the start")
    print(CONNECTOR_LOG.read_text()[log_since:][-12000:])
    print("::endgroup::")
    check("control: the untouched session answers", answers(kept, "d-kept"))
    server_log("after the restore")


def report():
    table = "| Phase | Point | Result | Detail |\n|---|---|---|---|\n" + "".join(
        "| " + " | ".join(c.replace("|", "/").replace("\n", " ") for c in row) + " |\n" for row in rows)
    print("BENCH TABLE\n" + table, flush=True)



if __name__ == "__main__":
    try:
        main()
    except Exception:
        traceback.print_exc()
        rows.append((ctx["phase"], "the trial itself", "FAILS", "stopped here, see the log"))
    finally:
        report()
        stop_daemon()
        for name, path in (("connector", CONNECTOR_LOG), ("tool turns", TURNS)):
            print(f"::group::{name}")
            print("\n".join(path.read_text().splitlines()) if path.exists() else "")
            print("::endgroup::")
        server_log("end")
        if any(row[2] == "FAILS" for row in rows):
            sys.exit(1)
