#!/usr/bin/env python3
"""Shape checks of the files changed against main: CI's command lines, run before CI does.

The rules stay in the tools CI calls; this file only picks which command lines of
`.github/workflows/ci.yml` to run. CI keeps every check; `deadcode` stays there only, its six
builds take more than a minute.

Usage: python3 tools/prepush_checks.py                 # by hand: the working tree against main
       python3 tools/prepush_checks.py REMOTE [URL]    # from .githooks/pre-push, refs on stdin

Exit 1 when a check refuses. A tool missing on the machine prints one line and does not refuse.
"""
from __future__ import annotations

import os
import shlex
import shutil
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from typing import NamedTuple

GO_MODULES = ("server", "connector", "shared")
TSC = "npx --yes -p typescript@5.8.3 tsc"
LINT = "golangci-lint run --config=../.golangci.yml --new-from-rev={base} ./..."


class Check(NamedTuple):
    name: str
    command: str  # as written in ci.yml; {base} is the revision the branch left main at
    cwd: str
    advice: str
    probe: str = ""  # a command that fails when the tool cannot run here


TOOL_NAMES = Check(
    "tool name guard", "python3 tools/tool_name_guard.py check", ".",
    "declare the capability instead of naming a tool, provider or model (AGENT_GUIDES/axioms.md, axiom 3)")
COMMENT_CEILINGS = Check(
    "comment ceilings", "python3 tools/comment_guard.py check", ".",
    "keep only what a tool reads, or a reason in three lines citing its issue (AGENT_GUIDES/development-workflow.md)")
CODE_SUFFIXES = (".go", ".js", ".mjs", ".ts", ".css", ".py")
GO_GATE = Check(
    "Go architecture and file length", "go test -count=1 ./internal", "server",
    "split or move the code each failure names; never raise a baseline")
SCREEN_GATE = Check(
    "screen architecture and file length", "node --test --test-reporter=dot tests/front/architecture.test.mjs", ".",
    "split or move the code each failure names; never raise a ceiling (AGENT_GUIDES/screens.md)")
PURE_TYPES = Check(
    "pure module typing", f"{TSC} -p tests/front/tsconfig.check.json --noEmit", ".",
    "fix the types at the line given", probe=f"{TSC} -v")
SCREEN_TYPES = Check(
    "screen typing", "python3 tools/screens_typecheck.py check", ".",
    "fix the types; when a count went down, lower its ceiling", probe=f"{TSC} -v")


def lint_check(module: str) -> Check:
    return Check(f"golangci-lint ({module})", LINT, module,
                 "fix each finding at the line given; no nolint (.golangci.yml holds the rules)")


def select_checks(changed: list[str]) -> list[Check]:
    """The checks for these paths, relative to the repository root."""
    if not changed:
        return []
    config = ".golangci.yml" in changed
    modules = {m for m in GO_MODULES if any(p.startswith(f"{m}/") for p in changed)}
    go = bool(modules) or config or any(p in ("go.work", "go.work.sum") for p in changed)
    web = any(p.startswith(("web/", "tests/front/")) for p in changed)

    checks = [TOOL_NAMES]
    if any(p.endswith(CODE_SUFFIXES) for p in changed):
        checks.append(COMMENT_CEILINGS)
    if go:
        checks.append(GO_GATE)
    if web:
        checks += [SCREEN_GATE, PURE_TYPES, SCREEN_TYPES]
    if go:
        everything = config or "shared" in modules or not modules
        checks += [lint_check(m) for m in GO_MODULES if everything or m in modules]
    return checks


def parse_refs(text: str) -> list[str]:
    """Local object names of a `pre-push` stdin, deleted refs left out."""
    lines = (line.split() for line in text.splitlines())
    return [p[1] for p in lines if len(p) == 4 and set(p[1]) != {"0"}]


def skip_reason(pushed: list[str], head: str, dirty: bool) -> str:
    """Why the folder does not show what is pushed, or "" when it does."""
    if head not in pushed:
        return "the pushed commit is not the HEAD of this folder"
    if dirty:
        return "this folder has uncommitted or untracked files"
    return ""


def base_candidates(remote: str | None) -> list[str]:
    names = [f"refs/remotes/{remote}/main"] if remote else []
    return names + ["refs/remotes/origin/main", "refs/heads/main"]


def resolve(command: str, which=shutil.which) -> list[str] | None:
    """The argv to run, or None when its program is not on this machine."""
    argv = shlex.split(command)
    program = sys.executable if argv[0] == "python3" else which(argv[0])
    return [program, *argv[1:]] if program else None


def run_checks(checks: list[Check], base: str, execute, say, which=shutil.which, clock=time.monotonic) -> int:
    """Run every check and report in order; `execute(argv, cwd)` returns (exit code, output)."""
    probes: dict[str, bool] = {}
    lanes: dict[str, list[tuple[Check, list[str]]]] = {}
    for check in checks:
        argv = resolve(check.command.replace("{base}", base), which)
        if argv and check.probe:
            # Before any check starts: the probe also downloads the tool, once.
            if check.probe not in probes:
                probe = resolve(check.probe, which)
                probes[check.probe] = bool(probe) and execute(probe, check.cwd)[0] == 0
            if not probes[check.probe]:
                argv = None
        if argv:
            # One lane per command line: golangci-lint refuses two runs at once.
            lanes.setdefault(check.command, []).append((check, argv))
        else:
            tool = shlex.split(check.probe)[:-1] if check.probe else shlex.split(check.command)[:1]
            say(f"shape checks: {check.name} skipped, {' '.join(tool)} is not available here (CI runs it)")

    def run_lane(lane):
        done = []
        for check, argv in lane:
            start = clock()
            code, output = execute(argv, check.cwd)
            done.append((check, code, output, clock() - start))
        return done

    refused: list[Check] = []
    with ThreadPoolExecutor(max_workers=max(len(lanes), 1)) as pool:
        for done in pool.map(run_lane, lanes.values()):
            for check, code, output, seconds in done:
                if code == 0:
                    say(f"shape checks: {check.name} ok ({seconds:.1f} s)")
                    continue
                refused.append(check)
                say(f"shape checks: {check.name} REFUSED ({seconds:.1f} s): "
                    f"{check.command.replace('{base}', base)} (in {check.cwd})")
                say(output.rstrip())
    for check in refused:
        say(f"shape checks: {check.name}: what to do: {check.advice}.")
    return 1 if refused else 0


def git(root: str, *args: str) -> str | None:
    run = subprocess.run(["git", "-C", root, *args], capture_output=True, encoding="utf-8",
                         errors="replace", check=False)
    return run.stdout.strip() if run.returncode == 0 else None


def execute_in(root: str, environ: dict[str, str]):
    # A hook receives GIT_DIR and its kin, which would send the tools' own git calls elsewhere.
    env = {k: v for k, v in environ.items()
           if k not in ("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX")}
    env.setdefault("GOMAXPROCS", "2")

    def execute(argv: list[str], cwd: str) -> tuple[int, str]:
        run = subprocess.run(argv, cwd=Path(root) / cwd, env=env, stdout=subprocess.PIPE,
                             stderr=subprocess.STDOUT, encoding="utf-8", errors="replace", check=False)
        return run.returncode, run.stdout

    return execute


def run(root: str, remote: str | None, pushed: list[str] | None, say, git=git, execute=None) -> int:
    """`pushed` is None by hand: the working tree is then what is checked."""
    status = git(root, "status", "--porcelain") or ""
    if pushed is not None:
        if not pushed:
            return 0
        head = git(root, "rev-parse", "HEAD") or ""
        commits = [git(root, "rev-parse", f"{sha}^{{commit}}") or sha for sha in pushed]
        reason = skip_reason(commits, head, bool(status))
        if reason:
            say(f"shape checks skipped: {reason} (CI runs them)")
            return 0
    base = None
    for name in base_candidates(remote):
        base = git(root, "merge-base", "HEAD", name)
        if base:
            break
    if not base:
        say("shape checks skipped: no main branch to compare with (CI runs them)")
        return 0
    changed = (git(root, "diff", "--name-only", "--no-renames", base) or "").splitlines()
    changed += (git(root, "ls-files", "--others", "--exclude-standard") or "").splitlines()
    return run_checks(select_checks(changed), base, execute or execute_in(root, dict(os.environ)), say)


def main(argv: list[str] | None = None) -> int:
    args = sys.argv[1:] if argv is None else argv
    sys.stderr.reconfigure(errors="replace")

    def say(text: str) -> None:
        print(text, file=sys.stderr, flush=True)

    root = git(".", "rev-parse", "--show-toplevel")
    if not root:
        say("shape checks: not inside a git work tree")
        return 2
    pushed = parse_refs(sys.stdin.read()) if args else None
    return run(root, args[0] if args else None, pushed, say)


if __name__ == "__main__":
    sys.exit(main())
