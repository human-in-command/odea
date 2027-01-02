#!/usr/bin/env python3
"""Run the front tests: one Node process per folder and one per isolated file.

Folder processes and isolated files run side by side, as many at a time as there are
CPUs, largest folders started first; their output is printed in deterministic order,
folders first then isolated files.

Folders are found by the command, never listed here: only ISOLATED is written, with
the reason of each entry. A process writes an end marker when it reaches the end of
its test run; a test that ends the process early (process.exit) leaves no marker and
fails the run, with the folder or file named.

The files of tests/front/network/ share processes through tests/front/setup-worlds.mjs:
each gets its own instances of the modules it imports, and its own globals. When large,
that folder is split into balanced interleaved shards (up to 4) that run in parallel
while keeping deterministic output order.

With --reverse, Node would sort the files it is given, so each folder runs
through a temporary entry that imports them in reverse order. An import that
throws is caught, the remaining files still run, and the error is reported by
a per-file test at the end of the entry. The reporter does not count a
synthetic pass for a file that registered tests of its own; it counts one for
a file without node:test, as in the normal order, and a synthetic failure
always counts.

Usage: python3 tools/front_tests.py [--root DIR] [--reverse]
"""

import argparse
import json
import os
import posixpath
import subprocess
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FRONT = "tests/front"
SETUP = "tests/front/setup-locale.mjs"
WORLDS = "tests/front/setup-worlds.mjs"
WORLDS_FOLDER = "tests/front/network/"
WORLDS_MAX_SHARDS = 4
WORLDS_MIN_FILES_PER_SHARD = 16
REPORTER = "tools/front_tests_reporter.mjs"
END_MARKER = "front-end"
COUNT_KEYS = ("tests", "pass", "fail", "skipped", "todo")

ISOLATED: dict[str, str] = {
    "tests/front/structures/structure-aim.test.mjs": "loads the screen on its own page, which the other screen tests would inherit",
    "tests/front/structures/structure-sign.test.mjs": "installs the For-you fake page at load, over the page the screen tests click on",
}


def is_isolated(rel: str) -> bool:
    return any(rel == key or (key.endswith("/") and rel.startswith(key)) for key in ISOLATED)


def discover(root: Path) -> list[str]:
    found = (root / FRONT).rglob("*.test.*")
    return sorted(p.relative_to(root).as_posix() for p in found if p.is_file())


def order(files: list[str], reverse: bool) -> list[str]:
    return list(reversed(files)) if reverse else list(files)


def plan(files: list[str], reverse: bool) -> tuple[list[tuple[str, list[str]]], list[str]]:
    groups: dict[str, list[str]] = {}
    isolated: list[str] = []
    for rel in files:
        if is_isolated(rel):
            isolated.append(rel)
        else:
            groups.setdefault(posixpath.dirname(rel), []).append(rel)
    folders = [(folder, order(groups[folder], reverse)) for folder in sorted(groups)]
    return folders, order(isolated, reverse)


def node_command(root: Path, files: list[str], worlds: bool = False) -> list[str]:
    extra = [f"--import={(root / WORLDS).as_uri()}"] if worlds else []
    return ["node", "--test", "--experimental-test-isolation=none",
            f"--import={(root / SETUP).as_uri()}", *extra,
            "--test-reporter=spec", "--test-reporter-destination=stdout",
            f"--test-reporter={root / REPORTER}", "--test-reporter-destination=stderr", *files]


def order_entry(root: Path, files: list[str]) -> str:
    lines = ["import test from 'node:test';\n", "const results = [];\n"]
    for rel in files:
        uri = json.dumps((root / rel).as_uri())
        path = json.dumps((root / rel).as_posix())
        lines.append(
            f"try {{ await import({uri}); results.push([{path}, null]); }} "
            f"catch (error) {{ results.push([{path}, error]); }}\n"
        )
    lines.append("for (const [file, error] of results) {\n")
    lines.append("  test(`front-file ${file}`, () => { if (error) throw error; });\n")
    lines.append("}\n")
    return "".join(lines)


def run_files(root: Path, files: list[str], worlds: bool) -> tuple[int, str]:
    proc = subprocess.run(node_command(root, files, worlds), cwd=root, capture_output=True, text=True)
    return proc.returncode, proc.stdout + proc.stderr


def run_node(root: Path, files: list[str], reverse: bool = False) -> tuple[int, str]:
    worlds = files[0].startswith(WORLDS_FOLDER)
    if not reverse or len(files) < 2:
        return run_files(root, files, worlds)
    with tempfile.TemporaryDirectory(prefix="front-tests-") as tmp:
        name = f"front-order-{posixpath.dirname(files[0]).replace('/', '-')}.mjs"
        entry = Path(tmp) / name
        entry.write_text(order_entry(root, files), encoding="utf-8")
        return run_files(root, [entry.as_posix()], worlds)


def parse_output(output: str) -> tuple[bool, list[str], dict[str, int]]:
    lines = output.splitlines()
    finished = END_MARKER in lines
    failures = [line[len("front-fail "):] for line in lines if line.startswith("front-fail ")]
    counts = {key: 0 for key in COUNT_KEYS}
    for line in lines:
        if line.startswith("front-count "):
            for item in line.split()[1:]:
                key, value = item.split("=")
                counts[key] = int(value)
    return finished, failures, counts


def account(label: str, code: int, output: str, totals: dict[str, int]) -> int:
    print(output, end="" if output.endswith("\n") else "\n")
    finished, _failures, counts = parse_output(output)
    for key in COUNT_KEYS:
        totals[key] += counts[key]
    if not finished:
        print(f"front tests: {label} did not reach its end: a test ended the process (exit {code})", file=sys.stderr)
        return 1
    if code != 0:
        print(f"front tests: {label} exited with {code}", file=sys.stderr)
        return 1
    return 0


def split_shards(files: list[str], max_shards: int, min_per_shard: int | None = None) -> list[list[str]]:
    floor = WORLDS_MIN_FILES_PER_SHARD if min_per_shard is None else min_per_shard
    count = min(max(1, max_shards), max(1, len(files) // max(1, floor)))
    if count <= 1:
        return [files]
    return [files[i::count] for i in range(count)]


def build_jobs(
    folders: list[tuple[str, list[str]]],
    isolated: list[str],
    reverse: bool,
    workers: int,
) -> tuple[list[tuple[str, list[str], bool]], int]:
    jobs: list[tuple[str, list[str], bool]] = []
    worlds_shards = min(WORLDS_MAX_SHARDS, max(1, workers))
    for folder, files in folders:
        if f"{folder}/" == WORLDS_FOLDER:
            shards = split_shards(files, worlds_shards)
            if len(shards) > 1:
                for idx, chunk in enumerate(shards, start=1):
                    jobs.append((f"folder {folder} ({idx}/{len(shards)})", chunk, reverse))
                continue
        jobs.append((f"folder {folder}", files, reverse))
    folder_procs = len(jobs)
    jobs.extend((f"isolated {rel}", [rel], False) for rel in isolated)
    return jobs, folder_procs


def schedule_order(jobs: list[tuple[str, list[str], bool]]) -> list[int]:
    return sorted(range(len(jobs)), key=lambda idx: -len(jobs[idx][1]))


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--root", type=Path, default=ROOT)
    parser.add_argument("--reverse", action="store_true", help="run the files of each folder in reverse order")
    args = parser.parse_args(argv)
    root = args.root.resolve()

    expected = discover(root)
    if not expected:
        print(f"front tests: no test file under {FRONT}", file=sys.stderr)
        return 1
    folders, isolated = plan(expected, args.reverse)
    cpus = max(1, os.cpu_count() or 1)
    jobs, folder_procs = build_jobs(folders, isolated, args.reverse, cpus)
    status = 0
    totals = {key: 0 for key in COUNT_KEYS}
    workers = min(len(jobs), cpus)
    with ThreadPoolExecutor(max_workers=workers) as pool:
        futures = {}
        for idx in schedule_order(jobs):
            _label, files, rev = jobs[idx]
            futures[idx] = pool.submit(run_node, root, files, rev)
        for idx, (label, _files, _rev) in enumerate(jobs):
            code, output = futures[idx].result()
            status = max(status, account(label, code, output, totals))
    print(f"front tests: {len(expected)} files in {folder_procs} folder processes "
          f"and {len(isolated)} isolated processes; {totals['tests']} tests: "
          f"{totals['pass']} passed, {totals['fail']} failed, {totals['skipped']} skipped, {totals['todo']} todo")
    return status


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
