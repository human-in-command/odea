#!/usr/bin/env python3
"""Anonymised corpus of thread system events, and before/after comparison.

Measurement tooling for the typed thread-events work. It never writes to
any database and it never runs against a production instance from this
repository's automation: the operator runs ``collect`` against a database
they designate, read-only, and hands back the anonymised JSONL file. The
real corpus stays outside the repository; only the small hand-written
synthetic corpus committed under ``tools/testdata/events_synthetic_corpus.jsonl``
is versioned.

Subcommands:

- ``collect``: read-only SQL through ``psql`` selecting one representative
  row per real form (sorted ``event_data`` keys plus the closed-list
  values of ``by``, ``par``, ``etape``, ``cause``, ``trigger``...) plus
  every row without ``event_data``, then anonymise and write JSONL.
- ``anonymise``: the same anonymisation applied to an existing raw JSONL
  corpus (pure transform, no database).
- ``render``: for every corpus row, in French and in English, the string
  the legacy path displays: the Go normaliser (``odea-events-normalize``)
  followed by ``eventRendering`` of the checkout given by ``--root``.
  Run it on the ``before`` checkout and on the ``after`` checkout.
- ``compare``: diff two rendered (golden) files and report every
  difference by event and locale; exit code 1 when the files differ.

Anonymisation: an address ``local@machine`` (optional ``#code`` or
`` « role »`` suffix) becomes ``agent-N@machine-N`` consistently across the
corpus. Every other string is tokenised by default; a token mixing letters and
digits, or containing `_`/`-`, is masked entirely (letters, digits and
punctuation alike) while standalone numbers are kept, so counts and sentence
shape survive. Unless its key is on the closed allowlist (``KEEP_KEYS``:
``by``, ``par``, ``etape``...), so an unknown ``event_data`` key can never
leak its text. URLs, IP addresses and bare dotted domains are masked before
tokenising; a bare name under an address key (``qui``...) is tokenised like
free text. Inside ``content`` only, a structural vocabulary (wording the prose
parsers key on) is kept verbatim and other words become equal-length tokens.
The ``caused_by`` handle is anonymised like any address; message ids are kept,
they are the identity ``compare`` keys on.

Known limits (by design): standalone digits and phone numbers are kept;
digits embedded in a token are masked; structural words doubling as
surnames/particles (``Min``, ``Son``, ``Fin``, ``de``, ``Du``) survive in
``content``; names are only reliably masked inside quotes or as an address
``local@machine``.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import urllib.parse
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent

# The keep module lives next to this script; make it importable whether the
# script is run directly or loaded by file path (as the unit tests do).
sys.path.insert(0, str(Path(__file__).resolve().parent))
from events_corpus_keep import (  # noqa: E402
    ADDRESS_KEYS, CLOSED_LIST_VALUES, KEEP_KEYS, MACHINE_KEYS,
    STRUCTURAL_WORDS,
)


class ToolError(Exception):
    """Tool failure: exit code 2, distinct from a compare difference (1)."""

ADDRESS_ANCHORED_RE = re.compile(
    r"^\s*(?P<local>[A-Za-z0-9][\w.\-]*?)@(?P<machine>[A-Za-z0-9][\w.\-]*?)"
    r"(?:#(?P<code>.+)| «(?P<role>[^»]+)»)?\s*$"
)
ADDRESS_EMBEDDED_RE = re.compile(
    r"(?P<local>[A-Za-z0-9][\w.\-]*?)@(?P<machine>[A-Za-z0-9][\w.\-]*)"
    r"(?:#(?P<code>[^\s#@«»\".,;:!?()]+)| «(?P<role>[^»]+)»)?"
)
QUOTED_RE = re.compile(r"(«)([^»]*)(»)|(\")([^\"]*)(\")|(\u201c)([^\u201d]*)(\u201d)")
# Alphanumeric token (Unicode letters, digits, `_`, `-`). A token mixing
# letters and digits, or containing `_`/`-`, is masked entirely; standalone
# numbers are kept.
TOKEN_RE = re.compile(r"[\w\-]+", re.UNICODE)
URL_RE = re.compile(r"https?://[^\s\"'«»()]+")
IPV4_RE = re.compile(r"\b(?:\d{1,3}\.){3}\d{1,3}\b")
# Masked when it holds `::`, has 8 groups, or 3+ non-time groups; bare times
# (`HH:MM[:SS]`) are left intact.
_IPV6_CANDIDATE = re.compile(r"(?<![\w.])[0-9A-Fa-f:]*:[0-9A-Fa-f:]*(?![\w.])")
_TIME_RE = re.compile(r"\b\d{1,2}:\d{1,2}(?::\d{1,2})?\b")
DOMAIN_RE = re.compile(r"\b[A-Za-z0-9][\w\-]*(?:\.[A-Za-z0-9][\w\-]*)+\b")
# ISO 8601 datetimes (e.g. 2026-12-04T14:07:21Z) are kept verbatim: they are
# server-stored timestamps, not free text, and must survive anonymisation so
# the before/after render stays identical.
ISO_DATETIME_RE = re.compile(
    r"\d{4}-\d{2}-\d{2}(?:T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?)?"
)


class Anonymiser:
    """Consistent address mapping plus equal-length tokenisation."""

    def __init__(self) -> None:
        self.agents: dict[str, int] = {}
        self.machines: dict[str, int] = {}
        self.codes: dict[str, int] = {}
        self.roles: dict[str, int] = {}
        self._placeholder_values: list[str] = []

    @staticmethod
    def _number(mapping: dict[str, int], key: str) -> int:
        if key not in mapping:
            mapping[key] = len(mapping) + 1
        return mapping[key]

    def _address(self, local: str, machine: str, code: str | None,
                 role: str | None) -> str:
        machine = machine.rstrip(".-")
        out = "agent-%d@machine-%d" % (
            self._number(self.agents, local),
            self._number(self.machines, machine),
        )
        if code:
            out += "#C%d" % self._number(self.codes, code)
        elif role:
            out += " «R%d»" % self._number(self.roles, role)
        return out

    def machine_name(self, machine: str) -> str:
        return "machine-%d" % self._number(self.machines, machine)

    def addresses(self, text: str) -> str:
        anchored = ADDRESS_ANCHORED_RE.match(text)
        if anchored and "@" in text:
            return self._address(anchored["local"], anchored["machine"],
                                 anchored["code"], anchored["role"])

        def repl(m: re.Match) -> str:
            trailing = m["machine"][len(m["machine"].rstrip(".-")):]
            return self._address(m["local"], m["machine"], m["code"], m["role"]) + trailing

        return ADDRESS_EMBEDDED_RE.sub(repl, text)

    def _protect_addresses(self, text: str) -> tuple[str, list[str]]:
        values: list[str] = []

        def repl(m: re.Match) -> str:
            trailing = m["machine"][len(m["machine"].rstrip(".-")):]
            values.append(self._address(m["local"], m["machine"],
                                        m["code"], m["role"]) + trailing)
            return "\x00%d\x00" % (len(values) - 1)

        return ADDRESS_EMBEDDED_RE.sub(repl, text), values

    @staticmethod
    def _restore(text: str, values: list[str]) -> str:
        for i, value in enumerate(values):
            text = text.replace("\x00%d\x00" % i, value)
        return text

    def _protect_isodatetimes(self, text: str) -> tuple[str, list[str]]:
        values: list[str] = []

        def repl(m: re.Match) -> str:
            values.append(m.group(0))
            return "\x01%d\x01" % (len(values) - 1)

        return ISO_DATETIME_RE.sub(repl, text), values

    @staticmethod
    def _restore_isodatetimes(text: str, values: list[str]) -> str:
        for i, value in enumerate(values):
            text = text.replace("\x01%d\x01" % i, value)
        return text

    @staticmethod
    def tokenise(text: str, keep_words: bool = False) -> str:
        def repl(m: re.Match) -> str:
            word = m.group(0)
            if keep_words and (word.lower() in STRUCTURAL_WORDS or re.fullmatch(r"v\d{1,4}", word)):
                return word
            mixed = any(c.isalpha() for c in word) or "_" in word or "-" in word
            if mixed:
                return "x" * len(word)
            return word

        return TOKEN_RE.sub(repl, text)

    def quoted(self, text: str) -> str:
        def repl(m: re.Match) -> str:
            for open_g, inner_g, close_g in ((1, 2, 3), (4, 5, 6), (7, 8, 9)):
                if m.group(inner_g) is not None:
                    return m.group(open_g) + self.tokenise(m.group(inner_g)) + m.group(close_g)
            return m.group(0)

        return QUOTED_RE.sub(repl, text)

    @staticmethod
    def _mask_userinfo(text: str) -> str:
        """Mask URL `user:pass`/`user` credentials so they are not address-mapped."""
        return re.sub(r"(?<=://)[^@#?/:]+(?::[^@#?/:]*)?(?=@)",
                      lambda m: "x" * len(m.group(0)), text)

    @staticmethod
    def mask_network(text: str) -> str:
        def blank(m: re.Match) -> str:
            return "x" * len(m.group(0))

        def ipv6(m: re.Match) -> str:
            s = m.group(0)
            if "::" in s:
                return "x" * len(s)
            groups = s.split(":")
            if len(groups) == 8:
                return "x" * len(s)
            if len(groups) >= 3 and not _TIME_RE.fullmatch(s):
                return "x" * len(s)
            return s

        text = URL_RE.sub(blank, text)
        text = IPV4_RE.sub(blank, text)
        text = _IPV6_CANDIDATE.sub(ipv6, text)
        return DOMAIN_RE.sub(blank, text)

    def content(self, text: str) -> str:
        text = self._mask_userinfo(text)
        protected, iso_values = self._protect_isodatetimes(text)
        protected, values = self._protect_addresses(protected)
        protected = self.mask_network(protected)
        protected = self.quoted(protected)
        protected = self.tokenise(protected, keep_words=True)
        protected = self._restore(protected, values)
        return self._restore_isodatetimes(protected, iso_values)

    def free_text(self, text: str) -> str:
        text = self._mask_userinfo(text)
        protected, iso_values = self._protect_isodatetimes(text)
        protected, values = self._protect_addresses(protected)
        protected = self.mask_network(protected)
        protected = self.tokenise(protected)
        protected = self._restore(protected, values)
        return self._restore_isodatetimes(protected, iso_values)

    def string(self, value: str, key: str | None) -> str:
        if key == "content":
            return self.content(value)
        if key in ADDRESS_KEYS:
            anchored = ADDRESS_ANCHORED_RE.fullmatch(value)
            if anchored:
                return self._address(anchored["local"], anchored["machine"],
                                     anchored["code"], anchored["role"])
            return self.free_text(value)
        if key in MACHINE_KEYS and value and "@" not in value:
            return self.machine_name(value)
        if key in KEEP_KEYS:
            if value in CLOSED_LIST_VALUES:
                return value
            return self.free_text(value)
        return self.free_text(value)

    def value(self, node, key: str | None = None):
        if isinstance(node, str):
            return self.string(node, key)
        if isinstance(node, dict):
            out: dict = {}
            for k, v in node.items():
                out[k] = self.value(v, k)
            return out
        if isinstance(node, list):
            return [self.value(v, key) for v in node]
        return node

    def row(self, row: dict) -> dict:
        row_id = row.get("id")
        if row_id is not None and not isinstance(row_id, int):
            raise ToolError("events_corpus row: non-integer id %r" % (row_id,))
        out: dict = {"id": row_id, "event": row.get("event")}
        for key, value in row.items():
            if key in ("id", "event"):
                continue
            out[key] = self.value(value, key)
        return out


def anonymise_rows(rows: list[dict]) -> list[dict]:
    anonymiser = Anonymiser()
    return [anonymiser.row(row) for row in rows]


def read_jsonl(path: Path) -> list[dict]:
    rows: list[dict] = []
    with path.open(encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if line:
                node = json.loads(line)
                if not isinstance(node, dict):
                    raise ToolError("events_corpus read_jsonl: row is not a JSON object")
                rows.append(node)
    return rows


def write_jsonl(path: Path, rows: list[dict]) -> None:
    with path.open("w", encoding="utf-8") as fh:
        for row in rows:
            fh.write(json.dumps(row, ensure_ascii=False, sort_keys=True) + "\n")


# --- collect: read-only representatives, through psql -------------------------

_CLOSED_LIST_KEYS = ("by", "par", "etape", "quoi", "stage", "what")
# Keys that may also hold free text: only a closed-list value makes a new form.
_MIXED_KEYS = ("action", "cause", "declencheur", "nature", "reason",
               "requested_by", "state", "trigger")
_CLOSED_SQL = ", ".join("'%s'" % value for value in sorted(CLOSED_LIST_VALUES))
_FORM_EXPR = " || '|' || ".join(
    ["coalesce((select string_agg(k, ',' order by k) "
     "from jsonb_object_keys(coalesce(m.event_data, '{}'::jsonb)) k), '')"]
    + ["coalesce(m.event_data->>'%s', '')" % key for key in _CLOSED_LIST_KEYS]
    + ["case when m.event_data->>'%s' in (%s) then m.event_data->>'%s' else '' end"
       % (key, _CLOSED_SQL, key) for key in _MIXED_KEYS]
)
_HANDLE_EXPR = (
    "case when a.id is null then null else a.name || '@' || mac.name || "
    "case when s.id is null then '' "
    "when s.role is not null and s.role <> '' then ' \u00ab ' || s.role || ' \u00bb' "
    "when s.code is not null then '#' || s.code else '' end end"
)

COLLECT_SQL = (
    "BEGIN TRANSACTION READ ONLY; "
    "WITH base AS ("
    "SELECT m.id AS id, m.event AS event, m.event_data AS event_data, "
    "m.content AS content, " + _HANDLE_EXPR + " AS caused_by, "
    + _FORM_EXPR + " AS form "
    "FROM messages m "
    "LEFT JOIN agents a ON a.id = m.caused_by_agent "
    "LEFT JOIN machines mac ON mac.id = a.machine_id "
    "LEFT JOIN sessions s ON s.id = m.caused_by_session "
    "WHERE m.kind = 'system' AND m.deleted_at IS NULL"
    "), reps AS ("
    "SELECT DISTINCT ON (event, form) id, event, event_data, content, caused_by "
    "FROM base ORDER BY event, form, id"
    "), nodata AS ("
    "SELECT id, event, event_data, content, caused_by FROM base "
    "WHERE event_data IS NULL OR event IS NULL"
    ") SELECT row_to_json(x) FROM ("
    "SELECT * FROM reps UNION SELECT * FROM nodata ORDER BY id"
    ") x; COMMIT;"
)


def _libpq_env(database_url: str | None) -> dict[str, str]:
    """Split a PostgreSQL URL into PGHOST/PGPORT/PGUSER/PGPASSWORD/PGDB.

    libpq only honours an explicit `dbname=`, so a bare `postgresql://` URL
    is decomposed. Returns {} when no URL is given.
    """
    if not database_url:
        return {}
    parsed = urllib.parse.urlparse(database_url)
    env: dict[str, str] = {}
    if parsed.hostname:
        env["PGHOST"] = parsed.hostname
    if parsed.port is not None:
        env["PGPORT"] = str(parsed.port)
    if parsed.username:
        env["PGUSER"] = urllib.parse.unquote(parsed.username)
    if parsed.password is not None:
        env["PGPASSWORD"] = urllib.parse.unquote(parsed.password)
    if parsed.path:
        env["PGDATABASE"] = urllib.parse.unquote(parsed.path.lstrip("/"))
    return env


def run_collect(database_url: str | None, psql: str = "psql") -> list[dict]:
    if not shutil.which(psql):
        raise ToolError("events_corpus collect: psql not found (install PostgreSQL client tools)")
    env = dict(os.environ)
    env.update(_libpq_env(database_url))
    readonly = "-c default_transaction_read_only=on"
    if env.get("PGOPTIONS"):
        env["PGOPTIONS"] = env["PGOPTIONS"] + " " + readonly
    else:
        env["PGOPTIONS"] = readonly
    if not env.get("PGDATABASE"):
        raise ToolError("events_corpus collect: no database (PGDATABASE or --database-url)")
    proc = subprocess.run(
        [psql, "-q", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-c", COLLECT_SQL],
        capture_output=True, text=True, env=env, check=False,
    )
    if proc.returncode != 0:
        detail = (proc.stderr or proc.stdout or "").strip().splitlines()
        raise ToolError("events_corpus collect: psql failed: "
                         + (detail[-1] if detail else "unknown error"))
    rows = []
    for line in proc.stdout.splitlines():
        line = line.strip()
        if line.startswith("{"):
            try:
                rows.append(json.loads(line))
            except json.JSONDecodeError as exc:
                raise ToolError("events_corpus collect: bad JSON row: %s" % exc)
    return rows


# --- compare ------------------------------------------------------------------

COMPARE_FIELDS = ("family", "tone", "who", "text")


def compare_golden(before: list[dict], after: list[dict]) -> list[dict]:
    def keyed(rows: list[dict]) -> dict[tuple, dict]:
        out = {}
        for row in rows:
            out[(row.get("id"), row.get("locale"))] = row
        return out

    before_by, after_by = keyed(before), keyed(after)
    differences: list[dict] = []
    for key in sorted(before_by.keys() | after_by.keys(),
                      key=lambda k: (str(k[0]), str(k[1]))):
        old, new = before_by.get(key), after_by.get(key)
        base = {"id": key[0], "locale": key[1],
                "event": (new or old or {}).get("event")}
        if old is None:
            differences.append({**base, "field": "row", "before": None, "after": "present"})
            continue
        if new is None:
            differences.append({**base, "field": "row", "before": "present", "after": None})
            continue
        for field in COMPARE_FIELDS:
            if old.get(field) != new.get(field):
                differences.append({**base, "field": field,
                                      "before": old.get(field), "after": new.get(field)})
    return differences


def report_lines(differences: list[dict]) -> list[str]:
    if not differences:
        return ["no difference: before and after render identically in fr and en"]
    lines = ["%d difference(s):" % len(differences)]
    seen: set[tuple] = set()
    for diff in differences:
        head = (diff.get("event"), diff.get("locale"))
        if head not in seen:
            seen.add(head)
            lines.append("- event %s, locale %s" % (head[0], head[1]))
        lines.append("  id %s %s: %r != %r"
                     % (diff.get("id"), diff.get("field"), diff.get("before"), diff.get("after")))
    return lines


# --- render: Go normaliser then the checkout's JS renderer --------------------


def run_render(root: Path, corpus: Path, out: Path) -> None:
    root = root.resolve()
    corpus = corpus.resolve()
    out = out.resolve()
    server_dir = root / "server"
    driver = Path(__file__).resolve().parent / "events_render.mjs"
    if not (server_dir / "cmd" / "odea-events-normalize").is_dir():
        raise ToolError("events_corpus render: no Go normaliser under %s" % server_dir)
    if not (root / "web" / "js" / "events-pure.js").is_file():
        raise ToolError("events_corpus render: no web renderer under %s" % root)
    for tool in ("go", "node"):
        if not shutil.which(tool):
            raise ToolError("events_corpus render: %s not found in PATH" % tool)
    with tempfile.TemporaryDirectory() as tmp:
        normalized = Path(tmp) / "normalized.jsonl"
        proc = subprocess.run(
            ["go", "run", "./cmd/odea-events-normalize", "-in", str(corpus), "-out", str(normalized)],
            cwd=server_dir, capture_output=True, text=True, check=False,
        )
        if proc.returncode != 0:
            raise ToolError("events_corpus render: normaliser failed: "
                             + (proc.stderr.strip().splitlines() or ["unknown error"])[-1])
        proc = subprocess.run(
            ["node", str(driver), "--corpus", str(normalized), "--out", str(out),
             "--root", str(root)],
            capture_output=True, text=True, check=False,
        )
        if proc.returncode != 0:
            raise ToolError("events_corpus render: node renderer failed: "
                             + (proc.stderr.strip().splitlines() or ["unknown error"])[-1])


# --- CLI ----------------------------------------------------------------------


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="command", required=True)

    p_collect = sub.add_parser("collect", help="read-only SQL representatives, anonymised")
    p_collect.add_argument("--database-url", default=os.environ.get("ODEA_EVENTS_CORPUS_DATABASE_URL", ""))
    p_collect.add_argument("--out", required=True)
    p_collect.add_argument("--psql", default="psql")

    p_anonymise = sub.add_parser("anonymise", help="anonymise a raw corpus JSONL")
    p_anonymise.add_argument("--input", required=True)
    p_anonymise.add_argument("--out", required=True)

    p_render = sub.add_parser("render", help="render a corpus fr+en through one checkout")
    p_render.add_argument("--corpus", required=True)
    p_render.add_argument("--out", required=True)
    p_render.add_argument("--root", default=str(REPO_ROOT))

    p_compare = sub.add_parser("compare", help="report differences between two golden files")
    p_compare.add_argument("--before", required=True)
    p_compare.add_argument("--after", required=True)
    p_compare.add_argument("--out")

    args = parser.parse_args(argv)
    try:
        return dispatch(args, parser)
    except ToolError as exc:
        print(str(exc), file=sys.stderr)
        return 2
    except (OSError, ValueError) as exc:
        print("events_corpus: %s: %s" % (type(exc).__name__, exc), file=sys.stderr)
        return 2
    except (TypeError, AttributeError, RecursionError) as exc:
        print("events_corpus: %s: %s" % (type(exc).__name__, exc), file=sys.stderr)
        return 2


def dispatch(args: argparse.Namespace, parser: argparse.ArgumentParser) -> int:
    if args.command == "collect":
        rows = anonymise_rows(run_collect(args.database_url, args.psql))
        write_jsonl(Path(args.out), rows)
        print("events_corpus collect: %d anonymised row(s) -> %s" % (len(rows), args.out))
        return 0
    if args.command == "anonymise":
        rows = anonymise_rows(read_jsonl(Path(args.input)))
        write_jsonl(Path(args.out), rows)
        print("events_corpus anonymise: %d row(s) -> %s" % (len(rows), args.out))
        return 0
    if args.command == "render":
        run_render(Path(args.root), Path(args.corpus), Path(args.out))
        print("events_corpus render: --root %s -> %s" % (args.root, args.out))
        return 0
    differences = compare_golden(read_jsonl(Path(args.before)), read_jsonl(Path(args.after)))
    for line in report_lines(differences):
        print(line)
    if args.out:
        write_jsonl(Path(args.out), differences)
    return 1 if differences else 0


if __name__ == "__main__":
    sys.exit(main())
