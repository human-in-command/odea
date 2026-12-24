#!/usr/bin/env python3
"""Proof that a comment cleanup leaves the code unchanged.

For each code file changed since BASE, compares the file at BASE with the working tree:

- the code tokens are identical: Go through go/scanner (automatic semicolons included),
  screens through the TypeScript scanner of the pinned typescript the screens typecheck uses,
  Python through tokenize, CSS as the chunks left once comments are blanked;
- the kept lines are identical, in order, each with the token it sits before: directives
  (`//go:build` with its blank line, `// @ts-check`, `# type:`, ...) and JSDoc type lines,
  compared up to their type and name, so that their sentences may go.

Comments that go away are not compared: removing them is the cleanup. The counts of
tools/comment_guard.py are printed before and after, for the pull request.

Needs `go` for .go files, Node 22 and npx (POSIX shell) for .js, .mjs and .ts files.

Usage: python3 tools/comment_proof.py check --base origin/main
"""

from __future__ import annotations

import argparse
import bisect
import dataclasses
import io
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import tokenize

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import comment_guard  # noqa: E402

ROOT = comment_guard.ROOT
GO_HELPER = ROOT / "tools" / "comment_proof" / "scan.go"
JS_HELPER = ROOT / "tools" / "comment_proof" / "scan.mjs"
TYPESCRIPT_VERSION = "5.8.3"  # the pin of tools/screens_typecheck.py
IGNORED_PYTHON_TOKENS = frozenset({tokenize.COMMENT, tokenize.NL, tokenize.ENCODING})


@dataclasses.dataclass
class Scan:
    tokens: list[tuple[str, str, bool]]  # (kind, text, a line break precedes it)
    # (comment text, index of the token after it, a blank line separates them).
    comments: list[tuple[str, int, bool]]


def scan_python(text: str) -> Scan:
    raw = list(tokenize.generate_tokens(io.StringIO(text).readline))
    significant = [tok for tok in raw if tok.type not in IGNORED_PYTHON_TOKENS]
    starts = [tok.start for tok in significant]
    lines = text.split("\n")
    comments = []
    for tok in raw:
        if tok.type != tokenize.COMMENT:
            continue
        index = bisect.bisect_left(starts, tok.start)
        next_row = significant[index].start[0] if index < len(significant) else len(lines) + 1
        blank = any(not lines[row - 1].strip() for row in range(tok.start[0] + 1, next_row))
        comments.append((tok.string, index, blank))
    tokens = [(tokenize.tok_name[tok.type], tok.string, False) for tok in significant]
    return Scan(tokens, comments)


def scan_css(text: str) -> Scan:
    spans = comment_guard._c_like_spans(text, "css")
    blanked = list(text)
    for start, stop in spans:
        blanked[start:stop] = " " * (stop - start)
    blanked_text = "".join(blanked)
    tokens = [("css", chunk, False) for chunk in blanked_text.split()]
    comments = [(text[start:stop], len(blanked_text[:start].split()), False)
                for start, stop in spans]
    return Scan(tokens, comments)


def typescript_lib() -> str:
    npx = shutil.which("npx")
    if npx is None:
        raise SystemExit("npx is needed for the screens proof")
    run = subprocess.run(
        [npx, "--yes", "-p", f"typescript@{TYPESCRIPT_VERSION}", "-c",
         'dirname "$(readlink -f "$(command -v tsc)")"'],
        capture_output=True, text=True, check=False)
    lines = run.stdout.strip().splitlines()
    if run.returncode or not lines:
        raise SystemExit(f"cannot locate typescript@{TYPESCRIPT_VERSION}:\n{run.stderr}")
    return str(pathlib.Path(lines[-1]).parent / "lib" / "typescript.js")


def run_helper(command: list[str], paths: list[str], env: dict[str, str] | None = None) -> list[dict]:
    result = subprocess.run([*command, *paths], capture_output=True, text=True, env=env,
                            check=False)
    if result.returncode:
        raise SystemExit(f"{command[0]} helper failed:\n{result.stderr}")
    return json.loads(result.stdout)


def scan_helper_output(entries: list[dict]) -> list[Scan | str]:
    scans: list[Scan | str] = []
    for entry in entries:
        if entry.get("error"):
            scans.append(entry["error"])
            continue
        tokens = [(kind, text, bool(nl)) for kind, text, nl in entry["tokens"]]
        comments = [(text, int(nxt), bool(blank)) for text, nxt, blank in entry["comments"]]
        scans.append(Scan(tokens, comments))
    return scans


def scan_texts(lang: str, texts: list[str]) -> list[Scan | str]:
    """One scan per text; a string instead of a Scan reports a file that could not be read."""
    if lang == "python":
        scans: list[Scan | str] = []
        for text in texts:
            try:
                scans.append(scan_python(text))
            except (tokenize.TokenError, SyntaxError) as error:
                scans.append(f"unreadable Python: {error}")
        return scans
    if lang == "css":
        return [scan_css(text) for text in texts]
    with tempfile.TemporaryDirectory() as folder:
        paths = []
        for index, text in enumerate(texts):
            path = pathlib.Path(folder) / str(index)
            path.write_bytes(text.encode("utf-8"))
            paths.append(str(path))
        if lang == "go":
            if shutil.which("go") is None:
                raise SystemExit("go is needed for the Go proof")
            entries = run_helper(["go", "run", str(GO_HELPER)], paths)
        else:
            env = {**os.environ, "TS_LIB": typescript_lib()}
            entries = run_helper(["node", str(JS_HELPER)], paths, env)
        return scan_helper_output(entries)


def kept_lines(lang: str, path: str, scan: Scan) -> list[tuple[str, int, bool | None]]:
    """The lines a tool reads or a type line keeps, with the token each sits before. The blank
    line gap is compared for line comments only: that is what a directive needs."""
    kept = []
    for text, next_index, blank in scan.comments:
        line_comment = not text.startswith("/*")
        for kind, line in comment_guard.classify(lang, path, text):
            if kind == "kept":
                kept.append((line, next_index, blank if line_comment else None))
    return kept


def first_difference(before: list, after: list) -> int:
    for index, (old, new) in enumerate(zip(before, after)):
        if old != new:
            return index
    return min(len(before), len(after))


def compare_scans(lang: str, path: str, before: Scan, after: Scan) -> list[str]:
    problems = []
    if before.tokens != after.tokens:
        index = first_difference(before.tokens, after.tokens)
        old = before.tokens[index] if index < len(before.tokens) else "end of file"
        new = after.tokens[index] if index < len(after.tokens) else "end of file"
        problems.append(f"{path}: code tokens change at token {index}: {old!r} -> {new!r}")
    old_kept = kept_lines(lang, path, before)
    new_kept = kept_lines(lang, path, after)
    if old_kept != new_kept:
        index = first_difference(old_kept, new_kept)
        old = old_kept[index] if index < len(old_kept) else "nothing"
        new = new_kept[index] if index < len(new_kept) else "nothing"
        problems.append(f"{path}: kept comment lines differ at line {index + 1} of the kept "
                        f"lines: {old!r} -> {new!r}")
    return problems


def changed_files(base: str) -> list[tuple[str, str]]:
    """(status, path) of each changed code file. Renames are listed as a deletion and an
    addition: a renamed file that also changed is never compared as if it were a rename."""
    listed = subprocess.run(["git", "-C", str(ROOT), "diff", "--name-status", "-z", "--no-renames",
                             base, "--"], capture_output=True, text=True, check=True).stdout
    fields = listed.split("\0")
    return [(status, path) for status, path in zip(fields[0::2], fields[1::2])
            if comment_guard.is_scanned(path)]


def structural_problems(changes: list[tuple[str, str]]) -> list[str]:
    """A cleanup changes existing files only: an added, deleted or otherwise retyped code file
    has no before and after to compare, so nothing is proven about it."""
    return [f"{path}: {status} on a code file, not a comment-only change: the proof cannot "
            "hold for it" for status, path in changes if status != "M"]


def base_text(base: str, path: str) -> str | None:
    shown = subprocess.run(["git", "-C", str(ROOT), "show", f"{base}:{path}"],
                           capture_output=True, check=False)
    return shown.stdout.decode("utf-8") if shown.returncode == 0 else None


def check(base: str) -> int:
    changes = changed_files(base)
    if not changes:
        print("no changed code file: nothing to prove")
        return 0
    problems: list[str] = structural_problems(changes)
    pairs = []
    for status, path in changes:
        if status != "M":
            continue
        before = base_text(base, path)
        target = ROOT / path
        if before is None or not target.is_file():
            problems.append(f"{path}: modified, but not present at both ends")
            continue
        pairs.append((path, before, target.read_bytes().decode("utf-8")))
    by_language: dict[str, list[tuple[str, str, str]]] = {}
    for item in pairs:
        by_language.setdefault(comment_guard.language_of(item[0]), []).append(item)
    compared: dict[str, tuple[Scan | str, Scan | str]] = {}
    for lang, items in by_language.items():
        olds = scan_texts(lang, [before for _, before, _ in items])
        news = scan_texts(lang, [after for _, _, after in items])
        for (path, _, _), old, new in zip(items, olds, news):
            compared[path] = (old, new)
    counted_before = counted_after = 0
    for path, before, after in pairs:
        old, new = compared[path]
        lang = comment_guard.language_of(path)
        counted_before += comment_guard.count_comment_lines(path, before)
        counted_after += comment_guard.count_comment_lines(path, after)
        if isinstance(old, str) or isinstance(new, str):
            problems.append(f"{path}: {old if isinstance(old, str) else new}")
            continue
        file_problems = compare_scans(lang, path, old, new)
        problems.extend(file_problems)
        if not file_problems:
            print(f"ok    {path}: {len(new.tokens)} code tokens and "
                  f"{len(kept_lines(lang, path, new))} kept lines identical")
    print(f"comment lines counted: {counted_before} before, {counted_after} after "
          f"(not compared: that is the cleanup)")
    for problem in problems:
        print(f"FAIL  {problem}", file=sys.stderr)
    return 1 if problems else 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    parser.add_argument("command", choices=("check",))
    parser.add_argument("--base", default="origin/main", help="the commit to compare with")
    args = parser.parse_args(argv)
    return check(args.base)


if __name__ == "__main__":
    sys.exit(main())
