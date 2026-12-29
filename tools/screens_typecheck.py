#!/usr/bin/env python3
"""Strict TypeScript typecheck for web/js modules.

Checks both `tests/front/tsconfig.check.json` (`*-pure.ts`) and `tests/front/tsconfig.screens.json`
(display modules) in strict mode with zero errors allowed, and refuses any `// typecheck-ceiling:`
comment in `web/js/`.

Usage: python3 tools/screens_typecheck.py check
"""
import collections
import pathlib
import re
import shutil
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
JS_DIR = ROOT / "web/js"
CEILING_PREFIX = "// typecheck-ceiling:"
ERROR_LINE = re.compile(r"^(web/js/(?:[\w.-]+/)*[\w.-]+\.(?:js|ts))\(\d+,\d+\): error TS\d+")

PURE_SUFFIXES = ("-pure.js", "-pure.ts")


def count_errors(tsconfig="tests/front/tsconfig.screens.json", pure_only=False):
    npx = shutil.which("npx") or "npx"  # Windows: npx is npx.cmd, which CreateProcess does not guess
    cmd = [npx, "--yes", "-p", "typescript@5.8.3", "tsc", "-p", tsconfig, "--noEmit"]
    run = subprocess.run(cmd, cwd=ROOT, capture_output=True, text=True, check=False)
    counts = collections.Counter()
    for line in run.stdout.splitlines():
        m = ERROR_LINE.match(line)
        if not m:
            continue
        is_pure = m.group(1).endswith(PURE_SUFFIXES)
        if is_pure == pure_only:
            counts[m.group(1)[len("web/js/"):]] += 1
    if run.returncode not in (0, 1, 2):
        sys.exit(f"tsc failed to run:\n{run.stdout}\n{run.stderr}")
    if run.returncode != 0 and not counts:
        sys.exit(f"tsc failed ({tsconfig}, rc={run.returncode}):\n{run.stdout}\n{run.stderr}")
    return counts


def all_modules():
    return sorted(
        p.relative_to(JS_DIR).as_posix()
        for pattern in ("*.js", "*.ts")
        for p in JS_DIR.rglob(pattern)
    )


def check_no_ceilings():
    """Refuse any // typecheck-ceiling: comment in web/js/."""
    problems = []
    for name in all_modules():
        with open(JS_DIR / name, encoding="utf-8") as f:
            first = f.readline().rstrip("\r\n")
        if first.startswith(CEILING_PREFIX):
            problems.append(f"{name}: {CEILING_PREFIX} comments are not allowed ({first!r})")
    return problems


def format_errors(counts):
    return [f"{name}: {counts[name]} errors" for name in sorted(counts) if counts[name] > 0]


def main():
    mode = sys.argv[1] if len(sys.argv) > 1 else "check"
    if mode != "check":
        sys.exit(f"unknown mode: {mode!r} (expected check)")

    problems = check_no_ceilings()
    pure_counts = count_errors("tests/front/tsconfig.check.json", pure_only=True)
    screen_counts = count_errors("tests/front/tsconfig.screens.json", pure_only=False)
    problems += format_errors(pure_counts)
    problems += format_errors(screen_counts)

    if problems:
        print("\n".join(problems))
        return 1
    print("screens typecheck: 0 errors in strict mode")
    return 0


if __name__ == "__main__":
    sys.exit(main())
