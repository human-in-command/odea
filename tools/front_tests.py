#!/usr/bin/env python3
"""Run the front tests: one shared Node process, then the files that cannot share it.

A file that calls process.exit ends a shared run silently with exit code 0, so
the run also fails when a test file did not report back.

Usage: python3 tools/front_tests.py [--root DIR]
"""

import argparse
import os
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FRONT = "tests/front"
SETUP = "tests/front/setup-locale.mjs"
REPORTER = "tools/front_tests_reporter.mjs"

# Files and folders run in a second pass, each process on its own. Keep the reason with the entry.
ISOLATED = {
    "tests/front/for-you/": "for-you.ts sets window.matchMedia when it loads and keeps state in for-you-shared.ts.",
    "tests/front/machines/": "modules that read window and the DOM keep state from their first load (per-file causes not listed yet).",
    "tests/front/network/": "modules that read window and the DOM keep state from their first load (per-file causes not listed yet).",
    "tests/front/subscriptions/subscription-settings.test.mjs": "subscription-settings.ts keeps its settings block in module state (blockEl), reused by every later test.",
}


def is_isolated(rel: str) -> bool:
    return any(rel == key or (key.endswith("/") and rel.startswith(key)) for key in ISOLATED)


def split_files(files: list[str]) -> tuple[list[str], list[str]]:
    shared = [f for f in files if not is_isolated(f)]
    isolated = [f for f in files if is_isolated(f)]
    return shared, isolated


def discover(root: Path) -> list[str]:
    found = (root / FRONT).rglob("*.test.*")
    return sorted(p.relative_to(root).as_posix() for p in found if p.is_file())


def parse_report(output: str, root: Path) -> tuple[set[str], list[str]]:
    ran: set[str] = set()
    failures: list[str] = []
    for line in output.splitlines():
        if line.startswith("front-file "):
            ran.add(os.path.relpath(line[len("front-file "):].strip(), root))
        elif line.startswith("front-fail "):
            failures.append(line[len("front-fail "):].strip())
    return ran, failures


def missing_files(expected: list[str], ran: set[str]) -> list[str]:
    return [f for f in expected if f not in ran]


def node_pass(root: Path, files: list[str], shared: bool) -> tuple[int, str]:
    flags = ["--test", f"--import={(root / SETUP).as_uri()}", f"--test-reporter={root / REPORTER}"]
    if shared:
        flags.insert(1, "--experimental-test-isolation=none")
    proc = subprocess.run(["node", *flags, *files], cwd=root, capture_output=True, text=True)
    return proc.returncode, proc.stdout + proc.stderr


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--root", type=Path, default=ROOT)
    args = parser.parse_args(argv)
    root = args.root.resolve()

    expected = discover(root)
    if not expected:
        print(f"front tests: no test file under {FRONT}", file=sys.stderr)
        return 1
    shared, isolated = split_files(expected)

    ran: set[str] = set()
    failures: list[str] = []
    status = 0
    for label, files, is_shared in (("one process", shared, True), ("isolated", isolated, False)):
        if not files:
            continue
        code, output = node_pass(root, files, is_shared)
        print(output, end="" if output.endswith("\n") else "\n")
        pass_ran, pass_failures = parse_report(output, root)
        ran |= pass_ran
        failures += pass_failures
        if code != 0:
            print(f"front tests: the {label} pass exited with {code}", file=sys.stderr)
            status = 1

    missing = missing_files(expected, ran)
    if missing:
        print(f"front tests: {len(missing)} of {len(expected)} files did not report back:", file=sys.stderr)
        for rel in missing[:50]:
            print(f"  {rel}", file=sys.stderr)
        status = 1
    if failures:
        status = 1
    print(f"front tests: {len(ran)} of {len(expected)} files ran "
          f"({len(shared)} in one process, {len(isolated)} isolated); {len(failures)} failing tests")
    return status


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
