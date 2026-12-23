#!/usr/bin/env python3
"""Redact what the end-to-end scenario writes before anyone else reads it.

The logs and artifacts of a public repository are public. Every credential of the
scenario is throwaway, yet none is published, nor any address or machine name.

  redact_logs.py --filter           copy standard input to standard output, redacted
  redact_logs.py SOURCE TARGET      redact the *.log files of SOURCE into a new TARGET
  redact_logs.py --self-test
"""

import os
import re
import socket
import sys

# The fixed test values of run-e2e-recette.sh and of the scenario.
KNOWN = (
    "recette-admin-pass-2026",
    "odea_recette_pass",
    "odearecettesecret",
    "s3cr3t-aead-recette-value-2026",
)

SECRET_KEY = (
    r"[A-Za-z_-]*(?:token|secret|password|passwd|cookie|authorization|credential"
    r"|device_code|user_code|personal_code|ceremony|challenge|signature)[A-Za-z_-]*"
    r"|code|value"
)

RULES = (
    # Authentication headers and cookies, up to the end of the value.
    (re.compile(r"(?i)\b(authorization|set-cookie|cookie|x-odea-token|x-odea-session-secret|x-odea-gateway)"
                r"(\"?\s*[:=]\s*\"?\[?)[^\"\]\r\n]+"), r"\1\2[redacted]"),
    (re.compile(r"__Host-odea_interface=[^;\s\"]+"), "__Host-odea_interface=[redacted]"),
    (re.compile(r"(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+"), "Bearer [redacted]"),
    # JSON fields and key=value pairs that carry a secret.
    (re.compile(r"(?i)(\\?\"(?:" + SECRET_KEY + r")\\?\"\s*:\s*\\?\")[^\"\\]+"), r"\1[redacted]"),
    (re.compile(r"(?i)\b(token|secret|password|code)=[^&\s\"]+"), r"\1=[redacted]"),
    # Guest codes and tokens.
    (re.compile(r"\bag[pt]-[A-Za-z0-9_-]+"), "[redacted]"),
    # A password inside a URL.
    (re.compile(r"([a-z][a-z0-9+.-]*://[^/\s:@\"]+:)[^/\s@\"]+@"), r"\1[redacted]@"),
    # Any long random string: both cases and two digits, or hexadecimal. The
    # names of Go tests look alike and are kept.
    (re.compile(r"(?<![A-Za-z0-9_-])(?=[A-Za-z0-9_-]*[a-z])(?=[A-Za-z0-9_-]*[A-Z])(?=(?:[A-Za-z_-]*\d){2})"
                r"(?!Test)(?!\d_)[A-Za-z0-9_-]{24,}"), "[redacted]"),
    (re.compile(r"\b[0-9a-fA-F]{32,}\b"), "[redacted]"),
    # Network addresses: IPv4, then IPv6 (never a time of day).
    (re.compile(r"(?<![\d.])(?:\d{1,3}\.){3}\d{1,3}(?![\d.])"), "[ip]"),
    (re.compile(r"(?<![\w:])(?:[0-9a-fA-F]{1,4}:){3,7}[0-9a-fA-F]{1,4}(?![\w:])"), "[ip]"),
    (re.compile(r"(?<![\w:])(?:[0-9a-fA-F]{1,4}(?::[0-9a-fA-F]{1,4})*)?::"
                r"(?:[0-9a-fA-F]{1,4}(?::[0-9a-fA-F]{1,4})*)?(?![\w:])"), "[ip]"),
)


def redact(line, host=None):
    for value in KNOWN:
        line = line.replace(value, "[redacted]")
    for pattern, replacement in RULES:
        line = pattern.sub(replacement, line)
    host = socket.gethostname() if host is None else host
    for name in sorted({host, host.split(".")[0]}, key=len, reverse=True):
        if len(name) > 3 and name != "localhost":
            line = re.sub(re.escape(name), "[host]", line, flags=re.IGNORECASE)
    return line


def self_test():
    token = "Zx9kQ2mVb7Lr4Tn8Wp3Ys6Hd1Fg5Jc0A"
    secrets = {
        f"X-Odea-Token: {token}": token,
        f'{{"token":"{token}"}}': token,
        'body = {\\"device_code\\":\\"abc-def\\"}': "abc-def",
        '{"code": "K7QP-22"}': "K7QP-22",
        f"log: {token} end": token,
        "Cookie: __Host-odea_interface=abc.def": "abc.def",
        "opened /passerelle#agp-abc123": "agp-abc123",
        "postgres://odea:hunter2@db:5432/x": "hunter2",
        "GET /a?token=abc123&x=1": "abc123",
        "fingerprint " + "0f" * 20: "0f" * 20,
        "from 203.0.113.7:5432": "203.0.113.7",
        "from fe80::1c2d:3e4f": "fe80::1c2d",
        "from 2001:db8:0:1:2:3:4:5": "2001:db8",
        "on Build-Host-7.example": "Build-Host-7",
        "login recette-admin-pass-2026": "recette-admin-pass-2026",
    }
    for line, secret in secrets.items():
        out = redact(line, host="build-host-7")
        if secret.lower() in out.lower():
            sys.exit(f"redact_logs self-test: not redacted: {line!r} -> {out!r}")
    for line in (
        "2026-01-02T03:04:05.123Z first turn completed",
        "--- FAIL: TestE2EFullRecette/8_RealToolLifecycle (1.2s)",
        'GET /api/v3/machines status=403 subject "recette-msg-agent-123456-7"',
    ):
        out = redact(line, host="build-host-7")
        if out != line:
            sys.exit(f"redact_logs self-test: altered: {line!r} -> {out!r}")


def redact_folder(source, target):
    # A new folder: nothing that was not redacted here can be in it.
    os.makedirs(target)
    for name in sorted(os.listdir(source)):
        if not name.endswith(".log"):
            continue
        with open(os.path.join(source, name), encoding="utf-8", errors="replace") as src, \
                open(os.path.join(target, name), "w", encoding="utf-8") as dst:
            for line in src:
                dst.write(redact(line))


def main(args):
    if args == ["--self-test"]:
        self_test()
    elif args == ["--filter"]:
        sys.stdin.reconfigure(errors="replace")
        for line in sys.stdin:
            sys.stdout.write(redact(line))
            sys.stdout.flush()
    elif len(args) == 2:
        redact_folder(*args)
    else:
        sys.exit(__doc__)


if __name__ == "__main__":
    main(sys.argv[1:])
