#!/usr/bin/env python3
"""Upgrade from the last stable release, and back, on the same volumes.

1. The last stable image starts on an empty database and writes data.
2. The image under test starts on the same volumes: the data is readable and
   writing works.
3. The last stable image starts again on the migrated database: sign-in,
   reading and writing still work.

The last stable image is the `latest` tag, which only a stable release moves.
The stack is `docker-compose.yml`, run from the repository root. It uses the
fixed volume names of that file and removes them at the end, so it refuses to
start where they already exist.

Usage: upgrade_from_stable.py <image under test>
"""

from __future__ import annotations

import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.request

STABLE_IMAGE = "ghcr.io/human-in-command/odea:latest"
BASE_URL = "http://127.0.0.1:7820"
COMPOSE = ("docker", "compose", "-f", "docker-compose.yml")
COOKIE_NAME = "__Host-odea_interface"
READY_TIMEOUT_S = 120

OPERATOR = {"login": "operator", "personal_code": "ci-secret-pass-99"}
GUEST = {"login": "visitor", "personal_code": "ci-guest-pass-99"}


class Failure(Exception):
    pass


class Client:
    """One signed-in browser. Every refused call names the step and the call."""

    def __init__(self, step: str) -> None:
        self.step = step
        self.cookie = ""

    def call(self, method: str, path: str, body=None, raw: bytes | None = None):
        headers = {"X-Odea-Interface": "1"}
        data = raw
        if body is not None:
            data = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        elif raw is not None:
            headers["Content-Type"] = "text/plain"
        if self.cookie:
            headers["Cookie"] = self.cookie
        request = urllib.request.Request(
            BASE_URL + path, data=data, headers=headers, method=method
        )
        try:
            with urllib.request.urlopen(request, timeout=30) as response:
                payload = response.read()
                for value in response.headers.get_all("Set-Cookie") or []:
                    if value.startswith(COOKIE_NAME + "="):
                        self.cookie = value.split(";", 1)[0]
                content_type = response.headers.get("Content-Type", "")
        except urllib.error.HTTPError as error:
            detail = error.read().decode(errors="replace")[:500]
            raise self.failure(method, path, f"{error.code} {detail}") from None
        except OSError as error:
            raise self.failure(method, path, str(error)) from None
        if content_type.startswith("application/json"):
            return json.loads(payload)
        return payload

    def failure(self, method: str, path: str, detail: str) -> Failure:
        return Failure(f"{self.step}: {method} {path} -> {detail}")

    def expect(self, path: str, found: bool, what: str) -> None:
        if not found:
            raise self.failure("GET", path, f"{what} is missing")

    def sign_in(self, account: dict) -> None:
        self.call(
            "POST",
            "/api/v3/ui/login",
            {"login": account["login"], "code": account["personal_code"]},
        )


def compose(*args: str, image: str | None = None, **kwargs):
    env = dict(os.environ)
    if image:
        env["ODEA_IMAGE"] = image
    return subprocess.run([*COMPOSE, *args], env=env, check=True, **kwargs)


def existing_volumes() -> str:
    listing = subprocess.run(
        ["docker", "volume", "ls", "-q", "--filter", "name=agora_agora-"],
        check=True,
        capture_output=True,
        text=True,
    )
    return " ".join(listing.stdout.split())


def start(step: str, image: str) -> None:
    print(f"== {step}: starting {image}", flush=True)
    try:
        compose("up", "-d", "--no-build", image=image)
    except subprocess.CalledProcessError as error:
        raise Failure(f"{step}: docker compose up -> {error}") from None
    deadline = time.monotonic() + READY_TIMEOUT_S
    while True:
        try:
            Client(step).call("GET", "/readyz")
            break
        except Failure:
            if time.monotonic() > deadline:
                raise
            time.sleep(2)
    compose("exec", "-T", "odea", "printenv", "ODEA_VERSION", image=image)


def write(client: Client, thread_id: int, deck_id: int, tag: str) -> dict:
    """Write on the main tables, and remember what was written."""
    thread = f"/api/v3/ui/threads/{thread_id}"
    message = f"message written {tag}"
    client.call("POST", f"/api/v3/threads/{thread_id}/messages", {"content": message})
    block = f"section written {tag}"
    client.call(
        "POST",
        f"/api/v3/threads/{thread_id}/decks/{deck_id}/blocks",
        {"type": "text", "content": block},
    )
    content = f"file written {tag}".encode()
    uploaded = client.call(
        "POST", f"{thread}/attachments?name=note.txt", raw=content
    )
    return {
        "message": message,
        "block": block,
        "attachment": (uploaded["attachment"]["id"], content),
    }


def read(client: Client, thread_id: int, deck_id: int, written: list) -> None:
    thread = f"/api/v3/ui/threads/{thread_id}"

    path = f"{thread}/messages?after=0&limit=100"
    messages = json.dumps(client.call("GET", path))
    for item in written:
        client.expect(path, item["message"] in messages, item["message"])

    path = f"{thread}/decks/{deck_id}"
    deck = json.dumps(client.call("GET", path))
    for item in written:
        client.expect(path, item["block"] in deck, item["block"])

    for item in written:
        attachment_id, content = item["attachment"]
        path = f"{thread}/attachments/{attachment_id}"
        client.expect(path, client.call("GET", path) == content, "the file")


def guest_signs_in(step: str) -> None:
    guest = Client(step)
    guest.sign_in(GUEST)
    guest.call("GET", "/api/v3/ui/threads")


def seed(step: str) -> tuple[int, int, list]:
    operator = Client(step)
    setup = operator.call(
        "POST",
        "/api/v3/ui/setup",
        {
            **OPERATOR,
            "email": "op@example.test",
            "display_name": "Operator",
            "organization_name": "CI Org",
        },
    )
    org_id = setup["organization"]["id"]
    thread_id = operator.call(
        "POST", "/api/v3/ui/threads", {"subject": "Upgrade scenario"}
    )["id"]
    deck_id = operator.call(
        "POST",
        f"/api/v3/threads/{thread_id}/decks",
        {"title": "Upgrade document"},
    )["id"]
    written = [write(operator, thread_id, deck_id, "before the upgrade")]
    invitation = operator.call(
        "POST",
        f"/api/v3/ui/organizations/{org_id}/invitations",
        {"role": "guest"},
    )
    Client(step).call(
        "POST",
        "/api/v3/ui/invitations/accept",
        {
            **GUEST,
            "code": invitation["code"],
            "email": "visitor@example.test",
            "display_name": "Visitor",
        },
    )
    read(operator, thread_id, deck_id, written)
    guest_signs_in(step)
    return thread_id, deck_id, written


def use(step: str, thread_id: int, deck_id: int, written: list, tag: str):
    """Sign in again, read everything written so far, then write more."""
    operator = Client(step)
    operator.sign_in(OPERATOR)
    read(operator, thread_id, deck_id, written)
    guest_signs_in(step)
    written.append(write(operator, thread_id, deck_id, tag))
    operator.call("POST", "/api/v3/ui/threads", {"subject": f"Opened {tag}"})
    read(operator, thread_id, deck_id, written)


def run(candidate: str) -> None:
    step = "step 1 (last stable, empty database)"
    subprocess.run(["docker", "pull", STABLE_IMAGE], check=True)
    start(step, STABLE_IMAGE)
    thread_id, deck_id, written = seed(step)

    step = "step 2 (upgrade to the image under test)"
    start(step, candidate)
    use(step, thread_id, deck_id, written, "after the upgrade")

    step = "step 3 (back to the last stable)"
    start(step, STABLE_IMAGE)
    use(step, thread_id, deck_id, written, "after the rollback")


def main() -> int:
    if len(sys.argv) != 2:
        print(__doc__, file=sys.stderr)
        return 2
    if volumes := existing_volumes():
        print(f"Refusing to run: these volumes already exist: {volumes}")
        return 1
    try:
        run(sys.argv[1])
    except Failure as failure:
        print(f"::error::{failure}", flush=True)
        compose("logs", "--no-color", "--tail", "200", "odea")
        return 1
    finally:
        compose("down", "-v")
    print("Upgrade from the last stable release, and back: OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())
