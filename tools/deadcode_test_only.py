#!/usr/bin/env python3
"""Check Go functions reachable only from tests across linux, darwin, and windows.

Runs `deadcode` without `-test` on `server/` and `connector/` for linux, darwin,
and windows (CGO_ENABLED=0), intersects the three OS sets per module, excludes
packages listed in `TEST_ONLY_PACKAGES`, and compares against
`tools/deadcode_test_only.txt`.

Usage:
  python3 tools/deadcode_test_only.py check
  python3 tools/deadcode_test_only.py write
"""

from __future__ import annotations

import argparse
from collections.abc import Callable, Iterable
from dataclasses import dataclass
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parent.parent
FROZEN_LIST_PATH = Path(__file__).resolve().parent / "deadcode_test_only.txt"
MODULES: tuple[str, ...] = ("server", "connector")
TARGET_OSES: tuple[str, ...] = ("linux", "darwin", "windows")
TEST_ONLY_PACKAGES: frozenset[str] = frozenset(
    {
        "odea/connector/internal/testhome",
        "odea/connector/internal/testturn",
        "odea/connector/internal/v3fake",
        "odea/server/internal/testattach",
        "odea/server/internal/testgolden",
        "odea/server/internal/testhttp",
        "odea/server/internal/testmessaging",
        "odea/server/internal/testorchestration",
        "odea/server/internal/testpg",
        "odea/server/internal/testserver",
        "odea/server/internal/testui",
        "odea/server/internal/testworker",
    }
)


@dataclass(order=True, frozen=True)
class Entry:
    package: str
    func: str


@dataclass(frozen=True)
class Position:
    file: str
    line: int
    col: int


Runner = Callable[[Path, str, str, str], tuple[set[Entry], dict[Entry, Position]]]


def parse_deadcode_json(raw_json: str) -> tuple[set[Entry], dict[Entry, Position]]:
    """Parse `deadcode -json` stdout into Entry set and source positions."""
    stripped = raw_json.strip()
    if not stripped or stripped == "null":
        return set(), {}
    packages = json.loads(stripped)
    if not isinstance(packages, list):
        raise ValueError("Expected JSON array from deadcode -json")
    entries: set[Entry] = set()
    positions: dict[Entry, Position] = {}
    for pkg in packages:
        if not isinstance(pkg, dict):
            raise ValueError("Expected package object in deadcode -json output")
        pkg_path = pkg.get("Path")
        if not isinstance(pkg_path, str) or not pkg_path:
            raise ValueError("Missing package Path in deadcode -json output")
        for fn in pkg.get("Funcs") or []:
            if not isinstance(fn, dict):
                raise ValueError("Expected function object in deadcode -json output")
            func_name = fn.get("Name")
            if not isinstance(func_name, str) or not func_name:
                raise ValueError(f"Missing function Name in package {pkg_path}")
            entry = Entry(package=pkg_path, func=func_name)
            entries.add(entry)
            pos = fn.get("Position") or {}
            if isinstance(pos, dict) and pos.get("File"):
                positions[entry] = Position(
                    file=str(pos.get("File", "")),
                    line=int(pos.get("Line", 0)),
                    col=int(pos.get("Col", 0)),
                )
    return entries, positions


def intersect_module(by_os: dict[str, set[Entry]]) -> set[Entry]:
    """Return entries present in every target OS for one module."""
    missing = [os_name for os_name in TARGET_OSES if os_name not in by_os]
    if missing:
        raise ValueError(f"Missing deadcode results for OS(es): {', '.join(missing)}")
    common = set(by_os[TARGET_OSES[0]])
    for os_name in TARGET_OSES[1:]:
        common &= by_os[os_name]
    return common


def resolve_deadcode_bin(explicit: str | None = None) -> str:
    """Locate the deadcode binary from --deadcode, PATH, or GOPATH/bin."""
    if explicit:
        path = Path(explicit)
        if not path.is_file():
            raise FileNotFoundError(f"deadcode binary not found: {explicit}")
        return str(path)
    found = shutil.which("deadcode")
    if found:
        return found
    proc = subprocess.run(
        ["go", "env", "GOPATH"],
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    if proc.returncode == 0:
        for gopath in proc.stdout.strip().split(os.pathsep):
            if not gopath:
                continue
            for name in ("deadcode", "deadcode.exe"):
                candidate = Path(gopath) / "bin" / name
                if candidate.is_file():
                    return str(candidate)
    raise FileNotFoundError(
        "deadcode binary not found on PATH or in GOPATH/bin "
        "(install with: go install golang.org/x/tools/cmd/deadcode@v0.54.0)"
    )


def run_deadcode_for_os(
    root: Path,
    module: str,
    target_os: str,
    deadcode_bin: str,
) -> tuple[set[Entry], dict[Entry, Position]]:
    """Run `deadcode -json ./...` without `-test` for one module and target OS."""
    env = dict(os.environ, CGO_ENABLED="0", GOOS=target_os)
    proc = subprocess.run(
        [deadcode_bin, "-json", "./..."],
        cwd=root / module,
        env=env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )
    if proc.returncode != 0:
        detail = proc.stderr.strip() or proc.stdout.strip() or f"exit {proc.returncode}"
        raise RuntimeError(f"deadcode failed in {module}/ (GOOS={target_os}): {detail}")
    return parse_deadcode_json(proc.stdout)


def scan_repo(
    root: Path = ROOT,
    deadcode_bin: str = "deadcode",
    runner: Runner = run_deadcode_for_os,
) -> tuple[set[Entry], dict[Entry, Position]]:
    """Scan all configured modules across all target OSes and return the union of intersections."""
    all_entries: set[Entry] = set()
    all_positions: dict[Entry, Position] = {}
    for module in MODULES:
        by_os: dict[str, set[Entry]] = {}
        pos_by_os: dict[str, dict[Entry, Position]] = {}
        for target_os in TARGET_OSES:
            entries, positions = runner(root, module, target_os, deadcode_bin)
            by_os[target_os] = entries
            pos_by_os[target_os] = positions
        common = {
            entry
            for entry in intersect_module(by_os)
            if entry.package not in TEST_ONLY_PACKAGES
        }
        all_entries |= common
        for entry in common:
            for target_os in TARGET_OSES:
                pos = pos_by_os[target_os].get(entry)
                if pos is not None:
                    all_positions[entry] = pos
                    break
    return all_entries, all_positions


def parse_frozen_list(text: str) -> set[Entry]:
    """Parse lines of `<package> <func>` from the frozen list text."""
    entries: set[Entry] = set()
    for lineno, raw_line in enumerate(text.splitlines(), start=1):
        line = raw_line.strip()
        if not line or line.startswith("#"):
            continue
        parts = line.split(None, 1)
        if len(parts) != 2 or not parts[1].strip():
            raise ValueError(f"Malformed frozen deadcode entry at line {lineno}: {raw_line!r}")
        entries.add(Entry(package=parts[0], func=parts[1].strip()))
    return entries


def load_frozen_list(path: Path = FROZEN_LIST_PATH) -> set[Entry]:
    """Load frozen entries from disk, returning empty set if file is absent."""
    if not path.exists():
        return set()
    return parse_frozen_list(path.read_text(encoding="utf-8"))


def render_frozen_list(entries: Iterable[Entry]) -> str:
    """Render entries sorted by package then function name."""
    ordered = sorted(set(entries))
    if not ordered:
        return ""
    return "\n".join(f"{entry.package} {entry.func}" for entry in ordered) + "\n"


def _format_entry(entry: Entry, positions: dict[Entry, Position]) -> str:
    pos = positions.get(entry)
    if pos is not None and pos.file:
        return f"  {entry.package} {entry.func} ({pos.file}:{pos.line}:{pos.col})"
    return f"  {entry.package} {entry.func}"


def check_entries(
    actual: set[Entry],
    frozen: set[Entry],
    positions: dict[Entry, Position] | None = None,
) -> list[str]:
    """Compare live results against the frozen list; return human-readable error blocks."""
    pos_map = positions or {}
    added = sorted(actual - frozen)
    removed = sorted(frozen - actual)
    errors: list[str] = []
    if added:
        lines = "\n".join(_format_entry(entry, pos_map) for entry in added)
        errors.append(
            f"Rule: no new Go function reachable only from tests (or dead without -test).\n"
            f"Found {len(added)} new unreachable function(s) across {', '.join(TARGET_OSES)}:\n"
            f"{lines}\n"
            f"What to do: delete the unused function (and any test that was its sole caller), "
            f"or wire it into production code."
        )
    if removed:
        lines = "\n".join(f"  {entry.package} {entry.func}" for entry in removed)
        errors.append(
            f"Rule: disappeared entries must be removed from {FROZEN_LIST_PATH.name}.\n"
            f"Found {len(removed)} frozen entry(ies) that are no longer unreachable without -test:\n"
            f"{lines}\n"
            f"What to do: run `python3 tools/deadcode_test_only.py write` to update "
            f"tools/deadcode_test_only.txt."
        )
    return errors


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Check Go functions unreachable without -test against tools/deadcode_test_only.txt."
    )
    parser.add_argument("cmd", choices=("check", "write"))
    parser.add_argument("--root", type=Path, default=ROOT)
    parser.add_argument("--list", dest="list_path", type=Path, default=FROZEN_LIST_PATH)
    parser.add_argument("--deadcode", default=None)
    args = parser.parse_args(argv)

    deadcode_bin = resolve_deadcode_bin(args.deadcode)
    actual, positions = scan_repo(root=args.root, deadcode_bin=deadcode_bin)
    if args.cmd == "write":
        args.list_path.write_text(render_frozen_list(actual), encoding="utf-8")
        print(f"Wrote {len(actual)} entry(ies) to {args.list_path.name}.")
        return 0

    frozen = load_frozen_list(args.list_path)
    errors = check_entries(actual, frozen, positions)
    if errors:
        for err in errors:
            print(f"ERROR: {err}\n", file=sys.stderr)
        return 1
    print(f"OK: deadcode without -test clean ({len(actual)} frozen entry(ies)).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
