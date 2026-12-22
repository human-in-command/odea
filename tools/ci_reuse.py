#!/usr/bin/env python3
"""Decide whether a push to `main` may reuse the green merge queue run of the same commit (issue #1976).

The merge queue tests a commit (event `merge_group`). The squash merge then puts that same commit on
`main` as a `push`, and CI would test it a second time. On `push`, the `changes` job of `ci.yml` asks
this script for one of three modes, printed on stdout:

- `reuse`: a `CI` run of this commit is green for the `merge_group` event. The heavy jobs are skipped
  and the run ends green. `docker-build` still runs when its area changed, so that main's cache stays
  fresh.
- `all`: every job runs, as when nothing is known. It is the answer when the changed files are empty,
  when a `go.sum` or a `.github/workflows/` file changed, and whenever the API answer is missing,
  empty, not JSON or unexpected, or holds no green run of this commit.
- `normal`: any other event. The path filters of `ci.yml` decide, as before.

The reason goes to stderr. The decision is pure: the workflow fetches the API answer
(`GET repos/{repo}/actions/runs?event=merge_group&head_sha=<sha>`) and pipes the changed files on stdin.

Usage: printf '%s\\n' <changed files> | python3 tools/ci_reuse.py decide --event push --sha <sha> --runs-file <json>
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
from typing import Iterable

CI_NAME = "CI"
CI_PATH = ".github/workflows/ci.yml"
MERGE_GROUP_EVENT = "merge_group"

NORMAL = "normal"
REUSE = "reuse"
ALL = "all"

# A change to a Go checksum file or to a workflow refreshes main's caches only when every job runs.
FULL_RUN_PATTERNS = (
    re.compile(r"(^|/)go(\.work)?\.sum$"),
    re.compile(r"^\.github/workflows/"),
)


def decide(event: str, sha: str, changed_files: Iterable[str], runs_text: str | None) -> tuple[str, str]:
    """Return (mode, reason) for one event. `runs_text` is the raw API answer, or None when there is none."""
    if event != "push":
        return NORMAL, f"event {event!r}: the path filters apply"
    files = [path for path in changed_files if path]
    if not files:
        return ALL, "no changed files"
    if not sha:
        return ALL, "no commit sha"
    for path in files:
        if any(pattern.search(path) for pattern in FULL_RUN_PATTERNS):
            return ALL, f"{path} changed: every job runs to refresh the caches of main"
    run_id, problem = _green_merge_group_run(sha, runs_text)
    if run_id is None:
        return ALL, problem
    return REUSE, f"merge queue run {run_id} of this commit is green"


def _green_merge_group_run(sha: str, runs_text: str | None) -> tuple[str | None, str]:
    """Return (run id, '') for a green `CI` merge queue run of `sha`, else (None, reason)."""
    if runs_text is None or not runs_text.strip():
        return None, "no API answer: every job runs"
    try:
        payload = json.loads(runs_text)
    except ValueError:
        return None, "API answer is not JSON: every job runs"
    runs = payload.get("workflow_runs") if isinstance(payload, dict) else None
    if not isinstance(runs, list):
        return None, "API answer has no workflow_runs list: every job runs"
    if not all(isinstance(run, dict) for run in runs):
        return None, "unexpected entry in the API answer: every job runs"
    for run in runs:
        if (
            run.get("name") == CI_NAME
            and run.get("path") == CI_PATH
            and run.get("event") == MERGE_GROUP_EVENT
            and run.get("head_sha") == sha
            and run.get("status") == "completed"
            and run.get("conclusion") == "success"
        ):
            return str(run.get("id")), ""
    return None, "no green merge queue run of this commit: every job runs"


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Decide whether a push reuses a green merge queue run.")
    commands = parser.add_subparsers(dest="command", required=True)
    decide_parser = commands.add_parser("decide", help="print normal, reuse or all")
    decide_parser.add_argument("--event", required=True, help="the GitHub event name")
    decide_parser.add_argument("--sha", required=True, help="the commit pushed or queued")
    decide_parser.add_argument("--runs-file", help="the API answer for the merge queue runs of --sha")
    args = parser.parse_args(argv)

    changed: list[str] = []
    runs_text: str | None = None
    if args.event == "push":
        changed = sys.stdin.read().splitlines()
        if args.runs_file and os.path.isfile(args.runs_file):
            with open(args.runs_file, encoding="utf-8", errors="replace") as handle:
                runs_text = handle.read()
    mode, reason = decide(args.event, args.sha, changed, runs_text)
    print(f"ci-reuse: {mode}: {reason}", file=sys.stderr)
    print(mode)
    return 0


if __name__ == "__main__":
    sys.exit(main())
