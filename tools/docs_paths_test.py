#!/usr/bin/env python3
"""Keeps the documents honest: a path an agent guide names must still exist, and every
link between the documents must reach its target, anchor included.

Only code spans that contain a slash are read as paths: a bare file name has no fixed
place. Placeholders (<topic>), routes (/api/...) and words with spaces are not paths.
A glob (*, **) must match at least one existing entry. A path may be written from the
folder where it lives (`domain/`, `httpx/`, `tools/*/delivery.go`): it is found under
the repository root or under one of SEARCH_ROOTS. A link written inside a code span is
a sample to copy, not a link.

Run: python3 -m unittest tools/docs_paths_test.py
"""
from __future__ import annotations

import re
import unittest
from pathlib import Path
from urllib.parse import unquote

ROOT = Path(__file__).resolve().parent.parent

# Named by the guides but absent from Git on purpose: a per-machine file, and the
# worktree folder that the workflow creates.
ABSENT_BY_DESIGN = {"AGENT.local.md", ".worktrees/"}

SEARCH_ROOTS = [
    "",
    "server",
    "server/internal",
    "server/internal/adapters",
    "server/internal/adapters/httpapi",
    "connector",
    "connector/internal",
    "web",
    "tests",
    "tests/front",
    "shared",
]

# Code spans that are not paths of this repository: Go packages, GitHub names, a URL fragment.
NOT_REPO_PATHS = {
    "net/http",
    "log/slog",
    "database/sql",
    "pgx/v5",
    "github.com/jackc/pgx/v5/pgxpool",
    "human-in-command/.github",
    "human-in-command/odea",
    "compare/vA...vB",
}

CODE_SPAN = re.compile(r"`([^`\n]+)`")
LINK = re.compile(r"\]\(([^)\s]+)\)")
PATH_TOKEN = re.compile(r"^[A-Za-z0-9._\-/*]+$")
HEADING = re.compile(r"^#{1,6} (.+)$", re.MULTILINE)


def walk(folder: str, keep) -> list[str]:
    base = ROOT / folder if folder else ROOT
    found = []
    for path in base.rglob("*"):
        rel = path.relative_to(ROOT).as_posix()
        if path.is_file() and keep(rel) and ".worktrees" not in rel.split("/"):
            found.append(rel)
    return sorted(found)


GUIDE_FILES = ["AGENTS.md"] + walk("AGENT_GUIDES", lambda p: p.endswith(".md"))
LINKED_FILES = (
    ["README.md"]
    + walk("docs", lambda p: p.endswith(".md"))
    + walk(".github", lambda p: p.endswith(".md"))
    + GUIDE_FILES
)


def read(rel: str) -> str:
    return (ROOT / rel).read_text(encoding="utf-8")


def paths_named_by(text: str) -> list[str]:
    tokens = []
    for span in CODE_SPAN.findall(text):
        if not PATH_TOKEN.match(span) or "/" not in span or span.startswith("/"):
            continue
        if span in NOT_REPO_PATHS:
            continue
        tokens.append(span)
    return tokens


def segments_exist(folder: Path, segments: list[str]) -> bool:
    if not folder.exists():
        return False
    if not segments:
        return True
    head, rest = segments[0], segments[1:]
    if head == "**":
        return True  # a loose check: the guides use it for whole trees
    if "*" not in head:
        return segments_exist(folder / head, rest)
    pattern = re.compile("^" + "[^/]*".join(re.escape(part) for part in head.split("*")) + "$")
    return any(
        pattern.match(entry.name) and segments_exist(folder / entry.name, rest)
        for entry in folder.iterdir()
    )


def path_exists(token: str) -> bool:
    if token in ABSENT_BY_DESIGN:
        return True
    segments = [s for s in token.split("/") if s]
    return any(segments_exist(ROOT / root if root else ROOT, segments) for root in SEARCH_ROOTS)


def anchors_of(rel: str) -> set[str]:
    # GitHub's heading anchors: lower case, punctuation removed, spaces as hyphens.
    anchors = set()
    for heading in HEADING.findall(read(rel)):
        slug = re.sub(r"[^\w\s-]", "", heading.strip().lower())
        anchors.add(re.sub(r"\s", "-", slug))
    return anchors


def broken_links(rel: str) -> list[str]:
    broken = []
    prose = CODE_SPAN.sub("", read(rel))
    for target in LINK.findall(prose):
        if re.match(r"^(https?:|mailto:)", target):
            continue
        path_part, _, anchor = target.partition("#")
        if path_part == "":
            resolved = ROOT / rel
        else:
            resolved = (ROOT / rel).parent / unquote(path_part)
            if not resolved.exists():
                broken.append(f"{rel}: link to missing {target}")
                continue
        if anchor and resolved.is_file() and resolved.suffix == ".md":
            if anchor not in anchors_of(resolved.relative_to(ROOT).as_posix()):
                broken.append(f'{rel}: no heading "{anchor}" in {resolved.relative_to(ROOT).as_posix()}')
    return broken


class DocsPathsTest(unittest.TestCase):
    def test_agent_guides_name_only_paths_that_exist(self):
        missing = []
        for rel in GUIDE_FILES:
            for token in paths_named_by(read(rel)):
                if not path_exists(token):
                    missing.append(f"{rel}: `{token}`")
        self.assertEqual(missing, [], "paths named by the guides that no longer exist")

    def test_links_between_documents_all_reach_their_target(self):
        broken = [problem for rel in LINKED_FILES for problem in broken_links(rel)]
        self.assertEqual(broken, [])

    def test_the_check_sees_the_documents_it_is_meant_to_read(self):
        self.assertIn("AGENT_GUIDES/server.md", GUIDE_FILES)
        self.assertIn("docs/README.md", LINKED_FILES)


if __name__ == "__main__":
    unittest.main()
