#!/usr/bin/env python3
"""Compare the journals of two days, once numbers that change are masked.

Usage: compare_days.py <journal> <journal>
"""

import difflib
import re
import sys

MASKS = (
    (re.compile(r"\d{4}-\d\d-\d\d[T ]\d\d:\d\d(:\d\d(\.\d+)?)?(Z|[+-]\d\d:?\d\d)?"), "<time>"),
    (re.compile(r"\b\d\d:\d\d(:\d\d)?\b"), "<hour>"),
    (re.compile(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}"), "<uuid>"),
    (re.compile(r"/tmp/odea-day-\d+"), "<home>"),
    (re.compile(r"enrollments/[A-Z0-9-]+/approve"), "enrollments/<code>/approve"),
    (re.compile(r"127\.0\.0\.1:\d+"), "<server>"),
    (re.compile(r"E2E-RUN:\S+?:([a-z0-9-]+):[A-Za-z0-9+/=]+"), r"E2E-RUN:\1"),
    (re.compile(r"\b\d+(\.\d+)? ?(ms|s|min)\b"), "<span>"),
    (re.compile(r"^=== turn, resumed True\nOdea — message\(s\) for this conversation;.*\n", re.M), ""),
)


def read(path: str) -> list:
    with open(path, encoding="utf-8", errors="replace") as stream:
        text = stream.read()
    codes = re.findall(r"^=== code (\S+)$", text, re.M)
    for rank, code in enumerate(codes, 1):
        text = re.sub(rf"\b{re.escape(code)}\b", f"<session-{rank}>", text)
    for pattern, mask in MASKS:
        text = pattern.sub(mask, text)
    return text.splitlines()


def main() -> int:
    first, second = sys.argv[1], sys.argv[2]
    diff = list(difflib.unified_diff(read(first), read(second), first, second, lineterm="", n=2))
    if not diff:
        print("same day")
        return 0
    print("\n".join(diff[:600]))
    print(f"FAIL: the days differ ({len(diff)} lines of difference)", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
