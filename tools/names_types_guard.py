#!/usr/bin/env python3
"""Guard for Go identifier lengths (vs. scope) and exported types per file.

Axiom 13 (AGENT_GUIDES/axioms.md) & issue #2357:
- Every name says what the thing is (short names are only for idiomatic Go cases
  or tiny scopes).
- A file holds one main exported type (or one cohesive responsibility).

Existing occurrences are frozen per directory in `tools/names_types_ceilings.json`
with descending ceilings: adding a new violation over a directory ceiling fails
CI, and cleaning a directory requires lowering its ceiling in the same change
(`python3 tools/names_types_guard.py write`).

Usage:
  python3 tools/names_types_guard.py check
  python3 tools/names_types_guard.py write
"""

from __future__ import annotations

import argparse
import collections
from dataclasses import dataclass
import json
import pathlib
import re
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
CEILINGS_PATH = ROOT / "tools" / "names_types_ceilings.json"

SCAN_ROOTS: tuple[str, ...] = ("server/", "connector/", "shared/")
EXCLUDED_PATH = re.compile(r"(^|/)vendor/|\.pb\.go$")
GENERATED_HEADER = re.compile(r"Code generated\b.*\bDO NOT EDIT|@generated\b|\bDO NOT EDIT\b")

MIN_NAME_LENGTH = 3
SHORT_SCOPE_MAX_LINES = 6

ALLOWED_SHORT_NAMES: dict[str, str] = {
    "_": "blank identifier",
    "ok": "idiomatic Go boolean check (comma-ok idiom)",
    "tx": "idiomatic Go database transaction",
    "id": "standard domain identifier (ID)",
    "db": "standard database handle",
    "io": "standard Go I/O stream or reader/writer",
    "os": "standard Go OS abstraction",
    "fs": "standard Go filesystem abstraction",
    "ip": "standard network IP address",
    "ui": "standard UI layer/model abbreviation",
    "wg": "idiomatic sync.WaitGroup",
    "mu": "idiomatic sync.Mutex or sync.RWMutex",
    "ch": "idiomatic Go channel",
    "fn": "idiomatic callback or function parameter",
}

TEST_ALLOWED_SHORT_NAMES: dict[str, str] = {
    "t": "standard *testing.T test parameter",
    "b": "standard *testing.B benchmark parameter",
    "f": "standard *testing.F fuzz parameter",
    "m": "standard *testing.M TestMain parameter",
    "tt": "idiomatic Go table-driven test case",
    "tc": "idiomatic Go test case",
}

STRUCTURAL_EXCEPTIONS: dict[str, str] = {
    "receiver": "method receiver (1-2 letter abbreviation of receiver type)",
    "loop_index": "loop variable declared in a for or range header",
    "short_scope": f"local/function scope spanning at most {SHORT_SCOPE_MAX_LINES} lines",
}

GO_KEYWORDS: frozenset[str] = frozenset(
    {
        "break", "case", "chan", "const", "continue", "default", "defer", "else",
        "fallthrough", "for", "func", "go", "goto", "if", "import", "interface",
        "map", "package", "range", "return", "select", "struct", "switch", "type", "var",
    }
)


@dataclass(frozen=True)
class Token:
    kind: str
    value: str
    line: int


@dataclass(frozen=True)
class ShortNameFinding:
    path: str
    line: int
    name: str
    scope_kind: str
    scope_lines: int


@dataclass(frozen=True)
class ExportedTypeFinding:
    path: str
    line: int
    name: str


@dataclass(frozen=True)
class FileAnalysis:
    short_names: list[ShortNameFinding]
    exported_types: list[ExportedTypeFinding]

    @property
    def extra_exported_types(self) -> int:
        return max(0, len(self.exported_types) - 1)


def is_scanned_path(rel_path: str) -> bool:
    norm = rel_path.replace("\\", "/").lstrip("./")
    if not norm.endswith(".go"):
        return False
    if not any(norm.startswith(root) for root in SCAN_ROOTS):
        return False
    return EXCLUDED_PATH.search(norm) is None


def is_generated(text: str) -> bool:
    for line in text.splitlines()[:5]:
        stripped = line.lstrip()
        if stripped.startswith(("//", "/*")) and GENERATED_HEADER.search(stripped):
            return True
    return False


def is_allowed_short_name(name: str, is_test: bool) -> bool:
    if len(name) >= MIN_NAME_LENGTH:
        return True
    if name in ALLOWED_SHORT_NAMES:
        return True
    if is_test and name in TEST_ALLOWED_SHORT_NAMES:
        return True
    return False


def tokenize_go(text: str) -> list[Token]:
    """Tokenize Go source code, skipping comments and string/rune literals."""
    tokens: list[Token] = []
    n = len(text)
    i = 0
    line = 1
    while i < n:
        ch = text[i]
        if ch == "\n":
            line += 1
            i += 1
        elif ch in " \t\r":
            i += 1
        elif ch == "/" and i + 1 < n and text[i + 1] == "/":
            nl = text.find("\n", i + 2)
            if nl == -1:
                break
            i = nl
        elif ch == "/" and i + 1 < n and text[i + 1] == "*":
            end = text.find("*/", i + 2)
            if end == -1:
                break
            line += text.count("\n", i + 2, end)
            i = end + 2
        elif ch in ('"', "'"):
            quote = ch
            i += 1
            while i < n:
                c = text[i]
                if c == "\\":
                    i += 2
                    continue
                if c == "\n":
                    line += 1
                    i += 1
                    break
                i += 1
                if c == quote:
                    break
            tokens.append(Token("STR", quote, line))
        elif ch == "`":
            start_line = line
            end = text.find("`", i + 1)
            if end == -1:
                line += text.count("\n", i + 1)
                tokens.append(Token("STR", "`", start_line))
                break
            line += text.count("\n", i + 1, end)
            i = end + 1
            tokens.append(Token("STR", "`", start_line))
        elif ch.isalpha() or ch == "_":
            j = i + 1
            while j < n and (text[j].isalnum() or text[j] == "_"):
                j += 1
            tokens.append(Token("IDENT", text[i:j], line))
            i = j
        elif ch.isdigit():
            j = i + 1
            while j < n and (text[j].isalnum() or text[j] in "._"):
                j += 1
            tokens.append(Token("NUM", text[i:j], line))
            i = j
        elif text.startswith(":=", i):
            tokens.append(Token("OP", ":=", line))
            i += 2
        elif text.startswith("...", i):
            tokens.append(Token("OP", "...", line))
            i += 3
        else:
            tokens.append(Token("OP", ch, line))
            i += 1
    return tokens


def _match_delimiters(tokens: list[Token]) -> dict[int, int]:
    """Return mapping from opening '{', '(', '[' token index to its matching closer."""
    pairs: dict[int, int] = {}
    stack: list[tuple[str, int]] = []
    match_for = {"}": "{", ")": "(", "]": "["}
    for idx, tok in enumerate(tokens):
        if tok.kind == "OP" and tok.value in ("{", "(", "["):
            stack.append((tok.value, idx))
        elif tok.kind == "OP" and tok.value in match_for:
            want = match_for[tok.value]
            while stack:
                opener, open_idx = stack.pop()
                if opener == want:
                    pairs[open_idx] = idx
                    break
    return pairs


def _parse_param_names(tokens: list[Token], open_paren: int, close_paren: int) -> list[tuple[str, int]]:
    """Extract declared parameter/result names from a (...) signature list.

    In Go, a parameter list item has names only when followed by a type before `,` or `)`
    or when grouped as `a, b Type`. A single unnamed type like `(string, error)` has no
    declared parameter names.
    """
    groups: list[list[Token]] = []
    cur: list[Token] = []
    depth = 0
    for idx in range(open_paren + 1, close_paren):
        tok = tokens[idx]
        if tok.kind == "OP" and tok.value in ("(", "[", "{"):
            depth += 1
        elif tok.kind == "OP" and tok.value in (")", "]", "}"):
            depth = max(0, depth - 1)
        if depth == 0 and tok.kind == "OP" and tok.value == ",":
            if cur:
                groups.append(cur)
                cur = []
            continue
        cur.append(tok)
    if cur:
        groups.append(cur)

    names: list[tuple[str, int]] = []
    prev_was_named_with_type = False
    for grp in reversed(groups):
        if len(grp) >= 2 and grp[0].kind == "IDENT" and grp[0].value not in GO_KEYWORDS:
            second = grp[1]
            if not (second.kind == "OP" and second.value == "."):
                names.append((grp[0].value, grp[0].line))
                prev_was_named_with_type = True
                continue
        if len(grp) == 1 and grp[0].kind == "IDENT" and grp[0].value not in GO_KEYWORDS and prev_was_named_with_type:
            names.append((grp[0].value, grp[0].line))
            continue
        prev_was_named_with_type = False
    names.reverse()
    return names


def _skip_bracket_group(tokens: list[Token], idx: int, pairs: dict[int, int]) -> int:
    if idx < len(tokens) and idx in pairs:
        return pairs[idx] + 1
    return idx + 1


def _parse_func_signature(
    tokens: list[Token],
    func_idx: int,
    pairs: dict[int, int],
) -> tuple[bool, str | None, int, list[tuple[str, int]], int | None, int]:
    """Parse `func` at func_idx.

    Returns (has_receiver, func_name, func_line, param_and_result_names, body_open_idx, next_idx).
    """
    n = len(tokens)
    idx = func_idx + 1
    has_receiver = False
    func_name: str | None = None
    func_line = tokens[func_idx].line

    if idx < n and tokens[idx].kind == "OP" and tokens[idx].value == "(":
        close_recv = pairs.get(idx)
        if close_recv is not None and close_recv + 1 < n and tokens[close_recv + 1].kind == "IDENT":
            has_receiver = True
            idx = close_recv + 1

    if idx < n and tokens[idx].kind == "IDENT":
        func_name = tokens[idx].value
        func_line = tokens[idx].line
        idx += 1

    if idx < n and tokens[idx].kind == "OP" and tokens[idx].value == "[":
        idx = _skip_bracket_group(tokens, idx, pairs)

    param_names: list[tuple[str, int]] = []
    if idx < n and tokens[idx].kind == "OP" and tokens[idx].value == "(":
        close_params = pairs.get(idx)
        if close_params is not None:
            param_names.extend(_parse_param_names(tokens, idx, close_params))
            idx = close_params + 1

    if idx < n and tokens[idx].kind == "OP" and tokens[idx].value == "(":
        close_res = pairs.get(idx)
        if close_res is not None:
            param_names.extend(_parse_param_names(tokens, idx, close_res))
            idx = close_res + 1
    else:
        while idx < n and not (tokens[idx].kind == "OP" and tokens[idx].value in ("{", ";", ")", ",")):
            if tokens[idx].kind == "OP" and tokens[idx].value in ("(", "["):
                idx = _skip_bracket_group(tokens, idx, pairs)
            else:
                idx += 1

    body_open_idx = idx if (idx < n and tokens[idx].kind == "OP" and tokens[idx].value == "{") else None
    return has_receiver, func_name, func_line, param_names, body_open_idx, idx


def analyze_file(rel_path: str, text: str) -> FileAnalysis:
    """Analyze a single Go file for short names and exported types."""
    if not is_scanned_path(rel_path) or is_generated(text):
        return FileAnalysis([], [])

    is_test = rel_path.endswith("_test.go")
    tokens = tokenize_go(text)
    pairs = _match_delimiters(tokens)
    n = len(tokens)

    short_names: list[ShortNameFinding] = []
    exported_types: list[ExportedTypeFinding] = []

    def record_short(name: str, line: int, scope_kind: str, scope_lines: int) -> None:
        if is_allowed_short_name(name, is_test):
            return
        short_names.append(
            ShortNameFinding(
                path=rel_path,
                line=line,
                name=name,
                scope_kind=scope_kind,
                scope_lines=scope_lines,
            )
        )

    brace_stack: list[int] = []
    in_for_header_until: int = -1
    if_header_end_line: dict[int, int] = {}

    i = 0
    while i < n:
        tok = tokens[i]

        if tok.kind == "OP" and tok.value == "{":
            brace_stack.append(i)
            i += 1
            continue
        if tok.kind == "OP" and tok.value == "}":
            if brace_stack:
                brace_stack.pop()
            i += 1
            continue

        brace_depth = len(brace_stack)

        if tok.kind == "IDENT" and tok.value == "for" and brace_depth > 0:
            j = i + 1
            while j < n:
                if tokens[j].kind == "OP" and tokens[j].value == "{":
                    in_for_header_until = j
                    break
                if tokens[j].kind == "OP" and tokens[j].value in ("(", "[", "{"):
                    j = _skip_bracket_group(tokens, j, pairs)
                else:
                    j += 1
            i += 1
            continue

        if tok.kind == "IDENT" and tok.value in ("if", "switch") and brace_depth > 0:
            j = i + 1
            while j < n:
                if tokens[j].kind == "OP" and tokens[j].value == "{":
                    close_b = pairs.get(j)
                    if close_b is not None:
                        for k in range(i + 1, j):
                            if_header_end_line[k] = tokens[close_b].line
                    break
                if tokens[j].kind == "OP" and tokens[j].value in ("(", "["):
                    j = _skip_bracket_group(tokens, j, pairs)
                else:
                    j += 1
            i += 1
            continue

        if tok.kind == "IDENT" and tok.value == "type" and brace_depth == 0:
            if i + 1 < n and tokens[i + 1].kind == "OP" and tokens[i + 1].value == "(":
                close_p = pairs.get(i + 1)
                if close_p is not None:
                    k = i + 2
                    p_depth = 0
                    expect_name = True
                    while k < close_p:
                        tk = tokens[k]
                        if tk.kind == "OP" and tk.value in ("(", "[", "{"):
                            if tk.value == "{" and k in pairs:
                                k = pairs[k] + 1
                                expect_name = True
                                continue
                            p_depth += 1
                        elif tk.kind == "OP" and tk.value in (")", "]", "}"):
                            p_depth = max(0, p_depth - 1)
                        elif p_depth == 0 and expect_name and tk.kind == "IDENT" and tk.value not in GO_KEYWORDS:
                            if tk.value[0].isupper():
                                exported_types.append(ExportedTypeFinding(rel_path, tk.line, tk.value))
                            record_short(tk.value, tk.line, "package", 999)
                            expect_name = False
                        elif p_depth == 0 and tk.kind == "OP" and tk.value == ";":
                            expect_name = True
                        elif p_depth == 0 and not expect_name and tk.line > tokens[k - 1].line:
                            prev_val = tokens[k - 1].value
                            if prev_val not in ("=", ",") and tk.kind == "IDENT" and tk.value not in GO_KEYWORDS:
                                if tk.value[0].isupper():
                                    exported_types.append(ExportedTypeFinding(rel_path, tk.line, tk.value))
                                record_short(tk.value, tk.line, "package", 999)
                        k += 1
                    i = close_p + 1
                    continue
            elif i + 1 < n and tokens[i + 1].kind == "IDENT":
                name_tok = tokens[i + 1]
                if name_tok.value[0].isupper():
                    exported_types.append(ExportedTypeFinding(rel_path, name_tok.line, name_tok.value))
                record_short(name_tok.value, name_tok.line, "package", 999)
                i += 2
                continue

        if tok.kind == "IDENT" and tok.value == "func":
            _, func_name, func_line, param_names, body_open_idx, _ = _parse_func_signature(tokens, i, pairs)
            if func_name is not None and brace_depth == 0:
                record_short(func_name, func_line, "package", 999)
            if body_open_idx is not None and body_open_idx in pairs:
                body_close_idx = pairs[body_open_idx]
                body_span = tokens[body_close_idx].line - tokens[body_open_idx].line + 1
                if body_span > SHORT_SCOPE_MAX_LINES:
                    for pname, pline in param_names:
                        record_short(pname, pline, "parameter", body_span)
            i += 1
            continue

        if tok.kind == "IDENT" and tok.value in ("var", "const"):
            scope_kind = "package" if brace_depth == 0 else "local"
            if i + 1 < n and tokens[i + 1].kind == "OP" and tokens[i + 1].value == "(":
                close_p = pairs.get(i + 1)
                if close_p is not None:
                    k = i + 2
                    last_spec_line = -1
                    p_depth = 0
                    while k < close_p:
                        tk = tokens[k]
                        if tk.kind == "OP" and tk.value in ("(", "[", "{"):
                            if tk.value == "{" and k in pairs:
                                k = pairs[k] + 1
                                continue
                            p_depth += 1
                        elif tk.kind == "OP" and tk.value in (")", "]", "}"):
                            p_depth = max(0, p_depth - 1)
                        elif p_depth == 0 and tk.kind == "IDENT" and tk.line != last_spec_line and tk.value not in GO_KEYWORDS:
                            end_line = tokens[pairs[brace_stack[-1]]].line if brace_stack and brace_stack[-1] in pairs else tk.line + 999
                            span = 999 if brace_depth == 0 else (end_line - tk.line + 1)
                            if span > SHORT_SCOPE_MAX_LINES:
                                record_short(tk.value, tk.line, scope_kind, span)
                            last_spec_line = tk.line
                        k += 1
                    i = close_p + 1
                    continue
            elif i + 1 < n and tokens[i + 1].kind == "IDENT":
                if i <= in_for_header_until:
                    i += 1
                    continue
                k = i + 1
                while k < n and tokens[k].kind == "IDENT" and tokens[k].value not in GO_KEYWORDS:
                    end_line = if_header_end_line.get(k)
                    if end_line is None:
                        end_line = tokens[pairs[brace_stack[-1]]].line if brace_stack and brace_stack[-1] in pairs else tokens[k].line + 999
                    span = 999 if brace_depth == 0 else (end_line - tokens[k].line + 1)
                    if span > SHORT_SCOPE_MAX_LINES:
                        record_short(tokens[k].value, tokens[k].line, scope_kind, span)
                    if k + 1 < n and tokens[k + 1].kind == "OP" and tokens[k + 1].value == ",":
                        k += 2
                    else:
                        break
                i += 1
                continue

        if tok.kind == "OP" and tok.value == ":=" and brace_depth > 0:
            if i <= in_for_header_until:
                i += 1
                continue
            lhs: list[Token] = []
            k = i - 1
            while k >= 0 and tokens[k].kind == "IDENT" and tokens[k].value not in GO_KEYWORDS:
                lhs.append(tokens[k])
                if k - 1 >= 0 and tokens[k - 1].kind == "OP" and tokens[k - 1].value == ",":
                    k -= 2
                else:
                    break
            for name_tok in reversed(lhs):
                end_line = if_header_end_line.get(i)
                if end_line is None:
                    end_line = tokens[pairs[brace_stack[-1]]].line if brace_stack and brace_stack[-1] in pairs else name_tok.line + 999
                span = end_line - name_tok.line + 1
                if span > SHORT_SCOPE_MAX_LINES:
                    record_short(name_tok.value, name_tok.line, "local", span)
            i += 1
            continue

        i += 1

    return FileAnalysis(short_names=short_names, exported_types=exported_types)


def analyze_repo(
    files: dict[str, str],
) -> tuple[dict[str, dict[str, int]], dict[str, list[ShortNameFinding]], dict[str, list[ExportedTypeFinding]]]:
    """Analyze all provided Go files and aggregate counts by directory."""
    counts: dict[str, dict[str, int]] = collections.defaultdict(
        lambda: {"short_names": 0, "extra_exported_types": 0}
    )
    short_by_dir: dict[str, list[ShortNameFinding]] = collections.defaultdict(list)
    types_by_dir: dict[str, list[ExportedTypeFinding]] = collections.defaultdict(list)

    for rel_path, text in sorted(files.items()):
        analysis = analyze_file(rel_path, text)
        directory = str(pathlib.PurePosixPath(rel_path).parent)
        if analysis.short_names:
            counts[directory]["short_names"] += len(analysis.short_names)
            short_by_dir[directory].extend(analysis.short_names)
        if analysis.extra_exported_types > 0:
            counts[directory]["extra_exported_types"] += analysis.extra_exported_types
            types_by_dir[directory].extend(analysis.exported_types)

    cleaned_counts: dict[str, dict[str, int]] = {}
    for directory in sorted(counts):
        entry = {k: v for k, v in counts[directory].items() if v > 0}
        if entry:
            cleaned_counts[directory] = entry
    return cleaned_counts, dict(short_by_dir), dict(types_by_dir)


def load_ceilings(path: pathlib.Path = CEILINGS_PATH) -> dict[str, dict[str, int]]:
    if not path.exists():
        return {}
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        raise ValueError(f"{path}: expected a JSON object")
    out: dict[str, dict[str, int]] = {}
    for directory, metrics in data.items():
        if not isinstance(metrics, dict):
            raise ValueError(f"{path}: expected object for {directory}")
        out[str(directory)] = {str(k): int(v) for k, v in metrics.items()}
    return out


def render_ceilings(ceilings: dict[str, dict[str, int]]) -> str:
    if not ceilings:
        return "{}\n"
    ordered = {
        directory: {k: ceilings[directory][k] for k in sorted(ceilings[directory]) if ceilings[directory][k] > 0}
        for directory in sorted(ceilings)
    }
    ordered = {k: v for k, v in ordered.items() if v}
    return json.dumps(ordered, indent=2) + "\n"


def _allowed_summary() -> str:
    names = ", ".join(sorted(k for k in ALLOWED_SHORT_NAMES if k != "_"))
    test_names = ", ".join(sorted(TEST_ALLOWED_SHORT_NAMES))
    return (
        f"Allowed short names (< {MIN_NAME_LENGTH} chars): {names} "
        f"(and {test_names} in *_test.go), plus method receivers, loop indexes, "
        f"and local/function scopes <= {SHORT_SCOPE_MAX_LINES} lines."
    )


def compare_ceilings(
    counts: dict[str, dict[str, int]],
    ceilings: dict[str, dict[str, int]],
    short_by_dir: dict[str, list[ShortNameFinding]],
    types_by_dir: dict[str, list[ExportedTypeFinding]],
) -> tuple[list[str], list[str]]:
    """Return (errors, notes) comparing counts against frozen per-directory ceilings."""
    errors: list[str] = []
    notes: list[str] = []

    all_dirs = sorted(set(counts) | set(ceilings))
    for directory in all_dirs:
        actual_dir = counts.get(directory, {})
        ceiling_dir = ceilings.get(directory, {})

        actual_short = actual_dir.get("short_names", 0)
        ceiling_short = ceiling_dir.get("short_names", 0)
        if actual_short > ceiling_short:
            details = "\n".join(
                f"  {f.path}:{f.line}: short name {f.name!r} ({f.scope_kind} scope, {f.scope_lines} lines)"
                for f in short_by_dir.get(directory, [])[:10]
            )
            errors.append(
                f"{directory}: {actual_short} short name(s) over scope, ceiling {ceiling_short}.\n"
                f"{details}\n"
                f"What is allowed: {_allowed_summary()}\n"
                f"Fix: rename to a descriptive identifier (>= {MIN_NAME_LENGTH} chars) or narrow its scope."
            )
        elif actual_short < ceiling_short:
            notes.append(
                f"{directory}: short_names {actual_short} < ceiling {ceiling_short}: "
                "lower it in the same change (python3 tools/names_types_guard.py write)"
            )

        actual_types = actual_dir.get("extra_exported_types", 0)
        ceiling_types = ceiling_dir.get("extra_exported_types", 0)
        if actual_types > ceiling_types:
            by_file: dict[str, list[ExportedTypeFinding]] = collections.defaultdict(list)
            for tf in types_by_dir.get(directory, []):
                by_file[tf.path].append(tf)
            details = "\n".join(
                f"  {path}: {len(tlist)} exported types ({', '.join(t.name for t in tlist)})"
                for path, tlist in sorted(by_file.items())
                if len(tlist) > 1
            )
            errors.append(
                f"{directory}: {actual_types} extra exported type(s), ceiling {ceiling_types}.\n"
                f"{details}\n"
                f"What is allowed: one main exported type per file (small types that only make sense together "
                f"may share a file when within ceiling; split large files by subject)."
            )
        elif actual_types < ceiling_types:
            notes.append(
                f"{directory}: extra_exported_types {actual_types} < ceiling {ceiling_types}: "
                "lower it in the same change (python3 tools/names_types_guard.py write)"
            )

    return errors, notes


def tracked_go_files(root: pathlib.Path = ROOT) -> dict[str, str]:
    listed = subprocess.run(
        ["git", "-C", str(root), "ls-files", "-z"],
        capture_output=True,
        check=True,
    ).stdout.decode("utf-8")
    files: dict[str, str] = {}
    for rel_path in filter(None, listed.split("\0")):
        if is_scanned_path(rel_path) and (root / rel_path).is_file():
            files[rel_path] = (root / rel_path).read_text(encoding="utf-8", errors="replace")
    return files


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    parser.add_argument("command", choices=("check", "write"))
    args = parser.parse_args(argv)

    counts, short_by_dir, types_by_dir = analyze_repo(tracked_go_files())
    if args.command == "write":
        CEILINGS_PATH.write_text(render_ceilings(counts), encoding="utf-8")
        total_short = sum(v.get("short_names", 0) for v in counts.values())
        total_types = sum(v.get("extra_exported_types", 0) for v in counts.values())
        print(
            f"wrote {CEILINGS_PATH.relative_to(ROOT)}: "
            f"{total_short} short names, {total_types} extra exported types across {len(counts)} directories"
        )
        return 0

    ceilings = load_ceilings()
    errors, notes = compare_ceilings(counts, ceilings, short_by_dir, types_by_dir)
    for err in errors:
        print(f"ERROR: {err}\n", file=sys.stderr)
    for note in notes:
        print(f"note: {note}")
    if errors:
        return 1
    total_short = sum(v.get("short_names", 0) for v in counts.values())
    total_types = sum(v.get("extra_exported_types", 0) for v in counts.values())
    print(f"OK: names & types guard clean ({total_short} short names, {total_types} extra exported types).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
