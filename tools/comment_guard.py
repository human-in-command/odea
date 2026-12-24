#!/usr/bin/env python3
"""Ceilings on comment lines per directory (the rule is in AGENT_GUIDES/development-workflow.md).

A comment line is a line of comment text in a Go, JavaScript, TypeScript, CSS or Python file.
Not counted, because a tool reads them or they are not prose: directives (`//go:build`,
`//nolint`, `// @ts-check`, `# type:`, ...), JSDoc type lines (`@param`, `@returns`, `@type`, ...,
which keep their type and name), the headers of generated files, licence notices, and lines
without text. Vendored code, released migrations and generated files are not scanned.

tools/comment_ceilings.json holds one count per directory. A count above its ceiling fails. A count
below it passes with a note: the cleanup lowers the ceiling in the same change
(`python3 tools/comment_guard.py write`). tools/no_bypass.py refuses a ceiling that goes up.

Python docstrings are not counted: they are runtime values (`__doc__`), not comments.

Usage: python3 tools/comment_guard.py check   # compare the counts with the ceilings
       python3 tools/comment_guard.py write   # rewrite the ceilings from the current counts
"""

from __future__ import annotations

import argparse
import collections
import io
import json
import pathlib
import re
import subprocess
import sys
import tokenize

ROOT = pathlib.Path(__file__).resolve().parent.parent
CEILINGS_PATH = ROOT / "tools" / "comment_ceilings.json"

LANGUAGES = {".go": "go", ".js": "js", ".mjs": "js", ".ts": "js", ".css": "css", ".py": "python"}
EXCLUDED_PATH = re.compile(r"(^|/)vendor/|^server/db/migrations/|\.min\.m?js$|\.generated\.")

# Directives a tool reads, by their first line (raw) or their text after the comment marker.
GO_DIRECTIVE_PREFIXES = ("//go:", "//line ", "//export ", "//extern ", "//nolint", "//lint:",
                         "// +build", "//+build", "//#cgo", "// #cgo")
GO_EXAMPLE_OUTPUT = ("Output:", "Unordered output:")  # read only in *_test.go examples
JS_DIRECTIVE = re.compile(r"(@ts-(check|nocheck|ignore|expect-error)\b|typecheck-ceiling:|eslint-|"
                          r"prettier-ignore|# sourceMappingURL|/\s*<reference\b)")
PY_DIRECTIVE = re.compile(r"(type:|noqa\b|pragma\b|pylint:|mypy:|pyright:|ruff:|isort:|fmt:|-\*-|"
                          r"coding[:=])")
LICENCE = re.compile(r"(SPDX-License-Identifier:|Copyright\b)")
GENERATED = re.compile(r"Code generated\b.*\bDO NOT EDIT|@generated\b|\bDO NOT EDIT\b")

# JSDoc tags whose line carries a type: the line stays, its sentence goes.
TYPE_TAGS = frozenset({"arg", "argument", "callback", "enum", "import", "param", "prop", "property",
                       "return", "returns", "satisfies", "template", "this", "type", "typedef"})
NAMED_TAGS = frozenset({"arg", "argument", "callback", "param", "prop", "property", "template",
                        "typedef"})

# Words after which a slash starts a regular expression, not a division (JavaScript).
JS_REGEX_WORDS = frozenset({"return", "typeof", "instanceof", "in", "of", "new", "delete", "void",
                            "throw", "case", "do", "else", "yield", "await"})
WORD = re.compile(r"[A-Za-z_$][\w$]*|\d[\w.]*")


def language_of(path: str) -> str | None:
    return LANGUAGES.get(pathlib.PurePosixPath(path).suffix)


def is_scanned(path: str) -> bool:
    return language_of(path) is not None and EXCLUDED_PATH.search(path) is None


# --- finding comments -------------------------------------------------------------------------


def _skip_string(text: str, index: int, quote: str) -> int:
    end = len(text)
    index += 1
    while index < end:
        char = text[index]
        if char == "\\":
            index += 2
            continue
        if char == quote:
            return index + 1
        if char == "\n":
            return index
        index += 1
    return end


def _template_text(text: str, index: int) -> tuple[int, bool]:
    """Skip template text from `index`; True when it stops at a `${` substitution."""
    end = len(text)
    while index < end:
        char = text[index]
        if char == "\\":
            index += 2
        elif char == "`":
            return index + 1, False
        elif text.startswith("${", index):
            return index + 2, True
        else:
            index += 1
    return end, False


def _skip_regex(text: str, index: int) -> int:
    end = len(text)
    index += 1
    in_class = False
    while index < end:
        char = text[index]
        if char == "\\":
            index += 2
            continue
        if char == "\n":
            return index
        if in_class:
            in_class = char != "]"
        elif char == "[":
            in_class = True
        elif char == "/":
            index += 1
            break
        index += 1
    else:
        return end
    while index < end and (text[index].isalnum() or text[index] == "_"):
        index += 1
    return index


def _regex_allowed(last: str) -> bool:
    if last == "" or last in JS_REGEX_WORDS:
        return True
    if last == "lit" or last[0].isalnum() or last[0] in "_$" or last in (")", "]", "}"):
        return False
    return True


def _c_like_spans(text: str, lang: str) -> list[tuple[int, int]]:
    """Offsets of each comment in a Go, JavaScript or CSS text; strings, regular expressions and
    template text are skipped so that `//` or `/*` inside them is not a comment."""
    spans: list[tuple[int, int]] = []
    end = len(text)
    index = 0
    last = ""  # last code token: a word, "lit" for a literal, or one punctuation character
    stack: list[str] = []  # JavaScript: "{" for a brace, "`" for a template substitution
    while index < end:
        char = text[index]
        pair = text[index:index + 2]
        if char.isspace():
            index += 1
        elif pair == "//" and lang != "css":
            stop = text.find("\n", index)
            stop = end if stop < 0 else stop
            spans.append((index, stop))
            index = stop
        elif pair == "/*":
            stop = text.find("*/", index + 2)
            stop = end if stop < 0 else stop + 2
            spans.append((index, stop))
            index = stop
        elif char in "\"'":
            index = _skip_string(text, index, char)
            last = "lit"
        elif lang == "go" and char == "`":
            stop = text.find("`", index + 1)
            index = end if stop < 0 else stop + 1
            last = "lit"
        elif lang == "css":
            if text[index:index + 4].lower() == "url(":
                stop = text.find(")", index)
                index = end if stop < 0 else stop + 1
                last = "lit"
            else:
                index += 1
        elif lang == "js" and char == "`":
            index, opened = _template_text(text, index + 1)
            if opened:
                stack.append("`")
            last = "lit"
        elif lang == "js" and char == "}" and stack and stack[-1] == "`":
            stack.pop()
            index, opened = _template_text(text, index + 1)
            if opened:
                stack.append("`")
            last = "lit"
        elif lang == "js" and char == "/" and _regex_allowed(last):
            index = _skip_regex(text, index)
            last = "lit"
        else:
            if lang == "js" and char in "{}":
                if char == "{":
                    stack.append("{")
                elif stack:
                    stack.pop()
            word = WORD.match(text, index)
            if word:
                last = "lit" if word.group(0)[0].isdigit() else word.group(0)
                index = word.end()
            else:
                last = char
                index += 1
    return spans


def find_comments(lang: str, text: str) -> list[tuple[int, str]]:
    """(line number, text) of each comment of a file."""
    if lang == "python":
        found = tokenize.generate_tokens(io.StringIO(text).readline)
        return [(tok.start[0], tok.string) for tok in found if tok.type == tokenize.COMMENT]
    return [(text.count("\n", 0, start) + 1, text[start:stop])
            for start, stop in _c_like_spans(text, lang)]


# --- classifying comment lines ----------------------------------------------------------------


def jsdoc_type_core(text: str) -> str | None:
    """The part of a JSDoc type line that a cleanup keeps: the tag, its type and its name.
    None when the line is not a type line."""
    match = re.match(r"@(\w+)", text)
    if not match or match.group(1) not in TYPE_TAGS:
        return None
    tag = match.group(1)
    if tag == "import":
        return text
    rest = text[match.end():].lstrip()
    parts = ["@" + tag]
    if rest.startswith("{"):
        depth = 0
        for position, char in enumerate(rest):
            if char == "{":
                depth += 1
            elif char == "}":
                depth -= 1
                if depth == 0:
                    parts.append(rest[:position + 1])
                    rest = rest[position + 1:].lstrip()
                    break
        else:
            return text
    if tag in NAMED_TAGS:
        name = re.match(r"\[[^\]]*\]|[\w$.]+", rest)
        if name:
            parts.append(name.group(0))
    return " ".join(parts)


def _is_directive(lang: str, path: str, first: str, body: str) -> bool:
    if lang == "go":
        if first.startswith(GO_DIRECTIVE_PREFIXES):
            return True
        if path.endswith("_test.go") and body.startswith(GO_EXAMPLE_OUTPUT):
            return True
        return body.startswith("Deprecated:")
    if lang == "js":
        return (bool(JS_DIRECTIVE.match(body)) or first.startswith(("//#", "/*!"))
                or (first.startswith("/*") and body.startswith("global ")))
    if lang == "css":
        return first.startswith(("/*!", "/*#"))
    return first.startswith("#!") or bool(PY_DIRECTIVE.match(body))


def _body(raw: str, first: bool) -> str:
    text = raw.strip()
    if first:
        if text.startswith("//"):
            text = text[2:]
        elif text.startswith("/*"):
            text = text[2:]
            if text.startswith("*"):
                text = text[1:]
        elif text.startswith("#"):
            text = text[1:]
    if text.endswith("*/"):
        text = text[:-2]
    if text.startswith("*"):
        text = text[1:]
    return text.strip()


def classify(lang: str, path: str, comment: str) -> list[tuple[str, str]]:
    """(kind, text) for each physical line of one comment. Kind is "count" (prose, a comment
    line), "kept" (read by a tool, or a JSDoc type line: its text is what a cleanup must keep)
    or "empty". Kept texts are the comparison key of tools/comment_proof.py."""
    lines = comment.split("\n")
    first = lines[0]
    whole_kept = lang in ("js", "css") and first.startswith("/*!")
    result: list[tuple[str, str]] = []
    open_braces = 0  # a type that goes on over the next lines of its JSDoc block
    for index, raw in enumerate(lines):
        body = _body(raw, index == 0)
        if whole_kept or (index == 0 and _is_directive(lang, path, first.lstrip(), body)):
            result.append(("kept", raw.rstrip()))
        elif open_braces > 0 and body:
            open_braces = max(0, open_braces + body.count("{") - body.count("}"))
            result.append(("kept", body))
        elif not body:
            result.append(("empty", ""))
        elif LICENCE.match(body):
            result.append(("kept", body))
        elif lang == "js" and body.startswith("@") and jsdoc_type_core(body) is not None:
            open_braces = max(0, body.count("{") - body.count("}"))
            result.append(("kept", jsdoc_type_core(body) or body))
        else:
            result.append(("count", body))
    return result


def is_generated(text: str) -> bool:
    """A generator's header: a comment among the first lines, not a string of the generator."""
    return any(GENERATED.search(line) for line in text.split("\n")[:5]
               if line.lstrip().startswith(("//", "/*", "#", "*")))


TICKET = re.compile(r"#\d+")
TICKET_EXEMPT_MAX_LINES = 3


def comment_groups(comments: list[tuple[int, str]]) -> list[list[tuple[int, str]]]:
    """Consecutive line comments form one comment; a block comment is one on its own."""
    groups: list[list[tuple[int, str]]] = []
    for line, text in comments:
        if groups:
            last_line, last_text = groups[-1][-1]
            if line == last_line + 1 and not text.startswith("/*") and not last_text.startswith("/*"):
                groups[-1].append((line, text))
                continue
        groups.append([(line, text)])
    return groups


def count_comment_lines(path: str, text: str) -> int:
    """Lines of prose in a file. A comment of three lines at most that cites a ticket (#123) is
    not counted: its reason is kept, its text is not. From four lines, everything counts."""
    lang = language_of(path)
    if lang is None or not is_scanned(path) or is_generated(text):
        return 0
    total = 0
    for group in comment_groups(find_comments(lang, text)):
        counted = sum(1 for _, comment in group
                      for kind, _ in classify(lang, path, comment) if kind == "count")
        if not counted:
            continue
        spanned = sum(comment.count("\n") + 1 for _, comment in group)
        cited = TICKET.search("\n".join(comment for _, comment in group))
        if cited and spanned <= TICKET_EXEMPT_MAX_LINES:
            continue
        total += counted
    return total


def count_by_directory(files: dict[str, str]) -> dict[str, int]:
    counts: collections.Counter[str] = collections.Counter()
    for path, text in files.items():
        total = count_comment_lines(path, text)
        if total:
            counts[str(pathlib.PurePosixPath(path).parent)] += total
    return dict(counts)


# --- ceilings ---------------------------------------------------------------------------------


def read_ceilings(path: pathlib.Path = CEILINGS_PATH) -> dict[str, int]:
    if not path.exists():
        return {}
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, dict) or any(
            not isinstance(value, int) or isinstance(value, bool) or value < 1
            for value in data.values()):
        raise ValueError(f"{path}: expected a JSON object of positive integers")
    return data


def render_ceilings(ceilings: dict[str, int]) -> str:
    if not ceilings:
        return "{}\n"
    items = sorted(ceilings.items())
    body = ",\n".join(f"  {json.dumps(key)}: {value}" for key, value in items)
    return "{\n" + body + "\n}\n"


def compare(counts: dict[str, int], ceilings: dict[str, int]) -> list[str]:
    """Problems: a directory over its ceiling. Above a ceiling the change fails; below it, the
    cleanup lot lowers the ceiling (see below), so a lower count is only noted."""
    problems = []
    for directory in sorted(set(counts) | set(ceilings)):
        found = counts.get(directory, 0)
        allowed = ceilings.get(directory, 0)
        if found > allowed:
            problems.append(
                f"{directory}: {found} comment lines, ceiling {allowed}. A new comment line is "
                "not allowed: keep only what a tool reads, or a reason the code cannot show "
                "(three lines at most, citing the issue when there is one). See "
                "AGENT_GUIDES/development-workflow.md.")
    return problems


def notes(counts: dict[str, int], ceilings: dict[str, int]) -> list[str]:
    """Directories under their ceiling: a cleanup lot lowers the ceiling in its change."""
    return [f"{directory}: {counts.get(directory, 0)} comment lines, ceiling "
            f"{ceilings[directory]}: lower it in the same change "
            "(python3 tools/comment_guard.py write)"
            for directory in sorted(ceilings)
            if counts.get(directory, 0) < ceilings[directory]]


def tracked_files(root: pathlib.Path = ROOT) -> dict[str, str]:
    listed = subprocess.run(["git", "-C", str(root), "ls-files", "-z"], capture_output=True,
                            check=True).stdout.decode("utf-8")
    files = {}
    for path in filter(None, listed.split("\0")):
        if is_scanned(path) and (root / path).is_file():
            files[path] = (root / path).read_text(encoding="utf-8", errors="replace")
    return files


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    parser.add_argument("command", choices=("check", "write"))
    args = parser.parse_args(argv)
    counts = count_by_directory(tracked_files())
    if args.command == "write":
        CEILINGS_PATH.write_text(render_ceilings(counts), encoding="utf-8")
        print(f"wrote {CEILINGS_PATH.relative_to(ROOT)}: {sum(counts.values())} comment lines "
              f"in {len(counts)} directories")
        return 0
    ceilings = read_ceilings()
    problems = compare(counts, ceilings)
    for problem in problems:
        print(problem, file=sys.stderr)
    for note in notes(counts, ceilings):
        print(f"note: {note}")
    if problems:
        print(f"comment ceilings: {len(problems)} directories over their ceiling", file=sys.stderr)
        return 1
    print(f"comment ceilings: {sum(counts.values())} comment lines, none over a ceiling")
    return 0


if __name__ == "__main__":
    sys.exit(main())
