#!/usr/bin/env python3
"""Refuse a break of the public contract since the last stable version (ADR 0002).

Three sources are read at the last stable tag and in the working tree:

- `server/api/openapi.v3.yaml`, without the `/ui/` and `/connector/` paths;
- the grammar of the `odea` command (`connector/grammaire.json` or the folder
  `connector/grammar/`) and its synonyms (`connector/internal/grammar/alias_en.go`);
- the `ODEA_*` settings read by `server/cmd/odea-server`.

A removal, a rename, a type change or a new required input fails. An addition passes.
A pull request whose title carries `!` passes, with its breaks listed. A break that the
base branch already holds (`--accepted`) was accepted there and is only listed.

Usage: python3 tools/contract_break.py [--tag <tag>] [--accepted <rev>]   # PR_TITLE from env
Exit: 0 no new break, 1 new break, 2 the check could not read a source.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import pr_title  # noqa: E402

OPENAPI = "server/api/openapi.v3.yaml"
GRAMMAR_FILE = "connector/grammaire.json"
GRAMMAR_DIR = "connector/grammar/"
ALIASES = "connector/internal/grammar/alias_en.go"
SERVER_CMD = "server/cmd/odea-server/"
METHODS = ("get", "put", "post", "delete", "patch", "head", "options", "trace")
UNREAD_PATHS = re.compile(r"/(ui|connector)(/|$)")
STABLE_TAG = re.compile(r"^v(\d+)\.(\d+)\.(\d+)$")
SETTING = re.compile(r'"(ODEA_[A-Z0-9_]+)"')
ADVICE = ("Keep the former name, type and optionality (add next to it instead), or mark the pull request "
          "breaking: `!` in its title and a `## Breaking` section (ADR 0002).")
# Maintainer-approved false breaks (#1789), matched whole. Up to 1.3 the public proposal route documented a
# second 201 shape, a human correction, that only its /ui/ twin could answer: nothing changes on the wire.
# Delete once the last stable tag no longer documents it.
_PROPOSAL_201 = "POST /api/v3/threads/{thread_id}/blocks/{block_id}/proposals response 201 "
EXCEPTIONS = frozenset(f"{_PROPOSAL_201}{field}: field removed or renamed" for field in (
    ".block", ".proposal.block_version", ".proposal.decided_by", ".proposal.diff", ".proposal.stale"))


class Unreadable(Exception):
    """A source of the contract cannot be read: the check fails instead of passing blind."""


def git(*args: str, root: Path) -> str:
    done = subprocess.run(["git", "-C", str(root), *args], capture_output=True, text=True, encoding="utf-8")
    if done.returncode != 0:
        raise Unreadable(f"git {' '.join(args)}: {done.stderr.strip()}")
    return done.stdout


class Tree:
    """The files of one revision, or of the working tree when `rev` is None."""

    def __init__(self, root: Path, rev: str | None = None):
        self.root, self.rev = root, rev

    def names(self, folder: str) -> list[str]:
        """The files directly in `folder`."""
        if self.rev is None:
            path = self.root / folder
            return sorted(folder + p.name for p in path.iterdir() if p.is_file()) if path.is_dir() else []
        listed = git("ls-tree", self.rev, "--", folder, root=self.root).splitlines()
        return sorted(line.split("\t", 1)[1] for line in listed if line.split()[1] == "blob")

    def read(self, path: str) -> str | None:
        parent = path.rsplit("/", 1)[0] + "/"
        if path not in self.names(parent):
            return None
        if self.rev is None:
            return (self.root / path).read_text(encoding="utf-8")
        return git("show", f"{self.rev}:{path}", root=self.root)


def last_stable_tag(root: Path) -> str:
    tags = [t for t in git("tag", "--merged", "HEAD", root=root).split() if STABLE_TAG.match(t)]
    if not tags:
        raise Unreadable("no stable tag vX.Y.Z is reachable from HEAD (the checkout needs the full history)")
    return max(tags, key=lambda t: tuple(int(n) for n in STABLE_TAG.match(t).groups()))


def load_openapi(text: str) -> dict:
    import yaml  # here so that the rest of the check needs the standard library only

    class Loader(getattr(yaml, "CSafeLoader", yaml.SafeLoader)):
        pass

    # YAML 1.1 reads `on`, `no` or `yes` as booleans; OpenAPI 3.1 is YAML 1.2, where they are names.
    booleans = "tag:yaml.org,2002:bool"
    Loader.yaml_implicit_resolvers = {
        first: [r for r in resolvers if r[0] != booleans]
        for first, resolvers in Loader.yaml_implicit_resolvers.items()
    }
    Loader.add_implicit_resolver(booleans, re.compile(r"^(?:true|false|True|False|TRUE|FALSE)$"), list("tTfF"))
    spec = yaml.load(text, Loader=Loader)
    if not isinstance(spec, dict) or not spec.get("paths"):
        raise Unreadable(f"{OPENAPI}: no paths")
    return spec


def resolve(spec: dict, node: dict) -> dict:
    seen: set[str] = set()
    while "$ref" in node:
        ref = node["$ref"]
        if ref in seen or not ref.startswith("#/"):
            raise Unreadable(f"{OPENAPI}: unresolvable reference {ref}")
        seen.add(ref)
        node = spec
        for part in ref[2:].split("/"):
            node = node.get(part) if isinstance(node, dict) else None
            if node is None:
                raise Unreadable(f"{OPENAPI}: missing reference {ref}")
    return node


class Shape:
    """What a schema accepts, its `$ref`, unions and `allOf` merged. Empty `types`: anything."""

    def __init__(self, spec: dict, schema: dict):
        self.refs: list[str] = [schema["$ref"]] if "$ref" in schema else []
        schema = resolve(spec, schema)
        kind = schema.get("type")
        self.types: set[str] = set(kind if isinstance(kind, list) else [kind] if kind else [])
        values = [schema["const"]] if "const" in schema else schema.get("enum")
        self.enum: set[str] | None = None if values is None else {json.dumps(v) for v in values if v is not None}
        self.properties: dict[str, dict] = dict(schema.get("properties") or {})
        self.required: set[str] = set(schema.get("required") or [])
        self.items: dict | None = schema.get("items")
        extra = schema.get("additionalProperties")
        self.values: dict | None = extra if isinstance(extra, dict) else None

        union = schema.get("anyOf") or schema.get("oneOf")
        if union:
            self._union([Shape(spec, s) for s in union])
        for part in schema.get("allOf") or []:
            self._merge(Shape(spec, part))
        if self.properties and not self.types:
            self.types = {"object"}
        if schema.get("nullable") and self.types:
            self.types.add("null")

    def _adopt(self, other: Shape) -> None:
        self.refs += other.refs
        self.items = self.items or other.items
        self.values = self.values or other.values
        for name, prop in other.properties.items():
            self.properties.setdefault(name, prop)

    def _union(self, variants: list[Shape]) -> None:
        anything = any(not v.types for v in variants)
        self.types = set() if anything else set().union(*(v.types for v in variants))
        meaningful = [v for v in variants if v.types != {"null"}]
        if meaningful and all(v.enum is not None for v in meaningful):
            self.enum = set().union(*(v.enum for v in meaningful))
        objects = [v for v in meaningful if v.properties]
        if objects:
            self.required |= set.intersection(*(v.required for v in objects))
        for variant in variants:
            self._adopt(variant)

    def _merge(self, part: Shape) -> None:
        self.types |= part.types
        self.required |= part.required
        if part.enum is not None:
            self.enum = part.enum if self.enum is None else self.enum & part.enum
        self._adopt(part)


class SchemaDiff:
    def __init__(self, base: dict, head: dict):
        self.base, self.head = base, head
        self.breaks: list[str] = []

    def compare(self, where: str, at: str, old: dict, new: dict, sent: bool, stack: frozenset = frozenset()) -> None:
        """`sent`: the caller writes this value (request), else it reads it (response)."""
        a, b = Shape(self.base, old), Shape(self.head, new)
        if a.refs or b.refs:
            step = (tuple(a.refs), tuple(b.refs))
            if step in stack:
                return
            stack = stack | {step}
        label = f"{where} {at}" if at else where

        wide, narrow = (b.types, a.types) if sent else (a.types, b.types)
        if wide:
            accepted = wide | ({"integer"} if "number" in wide else set())
            if not narrow or not narrow <= accepted:
                self.breaks.append(f"{label}: type changed from {kinds(a.types)} to {kinds(b.types)}")
                return
        if b.enum is not None:
            if a.enum is not None:
                for value in sorted(a.enum - b.enum):
                    self.breaks.append(f"{label}: enum value {value} removed")
            elif sent:
                self.breaks.append(f"{label}: now limited to a list of values")

        for name, prop in sorted(a.properties.items()):
            if name not in b.properties:
                self.breaks.append(f"{where} {at}.{name}: field removed or renamed")
                continue
            if not sent and name in a.required and name not in b.required:
                self.breaks.append(f"{where} {at}.{name}: response field may now be absent")
            self.compare(where, f"{at}.{name}", prop, b.properties[name], sent, stack)
        if sent:
            for name in sorted(b.required - a.required):
                self.breaks.append(f"{where} {at}.{name}: new required field")
        for suffix, x, y in (("[]", a.items, b.items), ("{}", a.values, b.values)):
            if x is not None and y is not None:
                self.compare(where, at + suffix, x, y, sent, stack)
            elif x is not None and b.types:
                self.breaks.append(f"{where} {at}{suffix}: content schema removed")


def kinds(types: set[str]) -> str:
    return "|".join(sorted(types)) or "any"


def operations(spec: dict) -> dict[tuple[str, str], tuple[str, dict, list]]:
    """(path without parameter names, method) -> (path, operation, parameters)."""
    found = {}
    for path, item in spec["paths"].items():
        if UNREAD_PATHS.search(path):
            continue
        for method in METHODS:
            if method not in item:
                continue
            shared = [resolve(spec, p) for p in item.get("parameters") or []]
            own = [resolve(spec, p) for p in item[method].get("parameters") or []]
            found[(re.sub(r"\{[^}]*\}", "{}", path), method)] = (path, item[method], shared + own)
    return found


def parameters(path: str, declared: list) -> dict[tuple[str, str], dict]:
    """Path parameters are matched by their place in the address, the others by name."""
    order = re.findall(r"\{([^}]*)\}", path)
    found = {}
    for p in declared:
        name = p["name"].lower() if p["in"] == "header" else p["name"]
        if p["in"] == "path" and name in order:
            name = str(order.index(name) + 1)
        found[(p["in"], name)] = p
    return found


def diff_openapi(base: dict, head: dict) -> list[str]:
    diff = SchemaDiff(base, head)
    old_ops, new_ops = operations(base), operations(head)
    for key, (path, old, old_params) in sorted(old_ops.items()):
        where = f"{key[1].upper()} {path}"
        if key not in new_ops:
            diff.breaks.append(f"{where}: operation removed or renamed")
            continue
        new_path, new, new_params = new_ops[key]
        diff_parameters(diff, where, parameters(path, old_params), parameters(new_path, new_params))
        diff_request(diff, where, old.get("requestBody"), new.get("requestBody"))
        diff_responses(diff, where, old.get("responses") or {}, new.get("responses") or {})
    return diff.breaks


def diff_parameters(diff: SchemaDiff, where: str, old: dict, new: dict) -> None:
    for key, p in sorted(old.items()):
        label = f"{where} {key[0]} parameter {p['name']}"
        if key not in new:
            diff.breaks.append(f"{label}: removed or renamed")
            continue
        if new[key].get("required") and not p.get("required"):
            diff.breaks.append(f"{label}: now required")
        diff.compare(label, "", p.get("schema") or {}, new[key].get("schema") or {}, sent=True)
    for key, p in sorted(new.items()):
        if key not in old and p.get("required"):
            diff.breaks.append(f"{where} {key[0]} parameter {p['name']}: new required parameter")


def diff_request(diff: SchemaDiff, where: str, old: dict | None, new: dict | None) -> None:
    old = resolve(diff.base, old) if old else {}
    new = resolve(diff.head, new) if new else {}
    if new.get("required") and not old.get("required"):
        diff.breaks.append(f"{where}: request body now required")
    for media, content in sorted((old.get("content") or {}).items()):
        other = (new.get("content") or {}).get(media)
        if other is None:
            diff.breaks.append(f"{where}: request body {media} no longer accepted")
        else:
            diff.compare(f"{where} request", "", content.get("schema") or {}, other.get("schema") or {}, sent=True)


def diff_responses(diff: SchemaDiff, where: str, old: dict, new: dict) -> None:
    old = {str(code): value for code, value in old.items()}
    new = {str(code): value for code, value in new.items()}
    for code, answer in sorted(old.items()):
        if code not in new:
            diff.breaks.append(f"{where}: response {code} removed")
            continue
        other = resolve(diff.head, new[code]).get("content") or {}
        for media, content in sorted((resolve(diff.base, answer).get("content") or {}).items()):
            if media not in other:
                diff.breaks.append(f"{where}: response {code} no longer answers {media}")
            else:
                diff.compare(f"{where} response {code}", "", content.get("schema") or {},
                             other[media].get("schema") or {}, sent=False)


# The files up to 1.1 use French keys and hold the English name in `en*`.
TYPES = {"texte": "string", "entier": "int", "choix": "choice", "drapeau": "flag"}
TEXTS = {"requis": "required", "facultatif": "optional"}


def words(*lists) -> set[str]:
    return {word for values in lists for word in values or []}


def arg_of(raw: dict) -> dict:
    """A positional or an option, the same for both formats. `names`: what a caller may type."""
    french = "nom" in raw
    kind = raw.get("type", "")
    if french:
        flags = raw.get("en_drapeaux") or raw.get("drapeaux") or []
        return {
            "name": raw.get("en") or raw["nom"],
            "flags": words(raw.get("drapeaux"), raw.get("en_drapeaux")),
            "shown": flags,
            "type": TYPES.get(kind, kind),
            "choices": words(raw.get("choix"), raw.get("en_choix")),
            "optional": raw.get("facultatif", False),
            "required": raw.get("requis", False),
            "multiple": raw.get("multiple", False),
            "rest": raw.get("reste", False),
            "max": raw.get("max", 0),
            "max_count": raw.get("nombre_max", 0),
            "truncates": raw.get("tronquer", False),
        }
    return {
        "name": raw["name"],
        "flags": words(raw.get("flags"), raw.get("former_flags")),
        "shown": raw.get("flags") or [],
        "type": kind,
        "choices": words(raw.get("choices"), raw.get("former_choices")),
        "optional": raw.get("optional", False),
        "required": raw.get("required", False),
        "multiple": raw.get("multiple", False),
        "rest": raw.get("rest", False),
        "max": raw.get("max", 0),
        "max_count": raw.get("max_count", 0),
        "truncates": raw.get("truncates", False),
    }


def command_of(raw: dict) -> dict:
    french = "nom" in raw
    name = (raw.get("en") or raw["nom"]) if french else raw["name"]
    aliases = words(raw.get("alias")) if french else {a["from"] for a in raw.get("former_aliases") or []}
    text = raw.get("texte" if french else "text", "")
    return {
        "name": name,
        "names": {name, raw.get("nom" if french else "former") or name},
        "args": [arg_of(a) for a in raw.get("args") or []],
        "opts": [arg_of(o) for o in raw.get("opts") or []],
        "text": TEXTS.get(text, text),
        "aliases": aliases,
    }


def grammar_of(tree: Tree) -> dict:
    single = tree.read(GRAMMAR_FILE)
    texts = [single] if single is not None else [tree.read(n) for n in tree.names(GRAMMAR_DIR) if n.endswith(".json")]
    if not texts:
        raise Unreadable(f"no grammar at {GRAMMAR_FILE} nor in {GRAMMAR_DIR}")
    grammar = {"commands": {}, "global": [], "topics": set(), "codes": set()}
    for data in (json.loads(t) for t in texts):
        for raw in data.get("commands", data.get("commandes")) or []:
            command = command_of(raw)
            grammar["commands"][command["name"]] = command
        grammar["global"] += [arg_of(o) for o in data.get("global", data.get("globales")) or []]
        for topic in data.get("topics", data.get("sujets")) or []:
            grammar["topics"] |= {topic[k] for k in ("name", "former", "nom", "en") if topic.get(k)}
        grammar["codes"] |= set((data.get("codes") or {}).values())
    if not grammar["commands"]:
        raise Unreadable("grammar without a command")
    for synonym, name in synonyms(tree.read(ALIASES)).items():
        if name in grammar["commands"]:
            grammar["commands"][name]["names"].add(synonym)
    return grammar


def synonyms(source: str | None) -> dict[str, str]:
    found: dict[str, str] = {}
    for table in re.findall(r"(?:EnglishAliases|FormerNames) = map\[string\]string\{(.*?)\n\}", source or "", re.S):
        found.update(re.findall(r'^\s*"([^"]+)":\s*"([^"]+)"', table, re.M))
    return found


def diff_value(breaks: list[str], label: str, old: dict, new: dict) -> None:
    """What a positional and an option share."""
    widened = old["type"] in ("int", "choice") and new["type"] == "string"
    if old["type"] != new["type"] and not widened:
        breaks.append(f"{label}: type changed from {old['type']} to {new['type']}")
    if new["type"] == "choice":
        for choice in sorted(old["choices"] - new["choices"]):
            breaks.append(f"{label}: choice {choice!r} removed")
    for key, meaning in (("multiple", "repeatable"), ("rest", "taking all remaining words"),
                         ("truncates", "cut when too long (now refused)")):
        if old[key] and not new[key]:
            breaks.append(f"{label}: no longer {meaning}")
    for key, meaning in (("max", "length"), ("max_count", "count")):
        if new[key] and (not old[key] or new[key] < old[key]):
            breaks.append(f"{label}: maximum {meaning} lowered to {new[key]}")


def diff_options(breaks: list[str], where: str, old: list[dict], new: list[dict], shared: list[dict]) -> None:
    by_flag = {flag: o for o in shared + new for flag in o["flags"]}
    for option in old:
        missing = sorted(option["flags"] - set(by_flag))
        for flag in missing:
            breaks.append(f"{where} {flag}: option removed or renamed")
        kept = [by_flag[f] for f in sorted(option["flags"]) if f in by_flag]
        if not kept:
            continue
        label = f"{where} {(option['shown'] or sorted(option['flags']))[0]}"
        if any(k["name"] != kept[0]["name"] for k in kept):
            breaks.append(f"{label}: its names now lead to different options")
        if option["shown"] and option["shown"][0] not in missing and option["shown"][0] not in kept[0]["shown"]:
            breaks.append(f"{label}: renamed, the former flag is only an alias now")
        if kept[0]["required"] and not option["required"]:
            breaks.append(f"{label}: now required")
        diff_value(breaks, label, option, kept[0])
    known = words(*(o["flags"] for o in old))
    for option in new:
        if option["required"] and not option["flags"] & known:
            breaks.append(f"{where} {option['shown'][0]}: new required option")


def diff_grammar(base: dict, head: dict) -> list[str]:
    breaks: list[str] = []
    by_name = {word: c for c in head["commands"].values() for word in c["names"]}
    for name, old in sorted(base["commands"].items()):
        where = f"odea {name}"
        new = by_name.get(name)
        if new is None:
            breaks.append(f"{where}: command removed or renamed")
            continue
        if new["name"] != name:
            breaks.append(f"{where}: command renamed to {new['name']}")
        for word in sorted(old["names"] - {name}):
            if by_name.get(word) is not new:
                breaks.append(f"{where}: command alias {word!r} removed")
        for word in sorted(old["aliases"] - new["aliases"]):
            breaks.append(f"{where}: word alias {word!r} removed")
        for place, arg in enumerate(old["args"]):
            label = f"{where} <{arg['name']}>"
            if place >= len(new["args"]):
                breaks.append(f"{label}: argument removed")
                continue
            other = new["args"][place]
            if other["name"] != arg["name"] and any(a["name"] == arg["name"] for a in new["args"]):
                breaks.append(f"{label}: argument moved")
                continue
            if arg["optional"] and not other["optional"]:
                breaks.append(f"{label}: now required")
            diff_value(breaks, label, arg, other)
        for other in new["args"][len(old["args"]):]:
            if not other["optional"]:
                breaks.append(f"{where} <{other['name']}>: new required argument")
        diff_options(breaks, where, old["opts"], new["opts"], head["global"])
        if old["text"] != new["text"] and (new["text"] == "required" or not new["text"]):
            breaks.append(f"{where}: standard input changed from {old['text'] or 'none'} to {new['text'] or 'none'}")
    diff_options(breaks, "odea", base["global"], head["global"], [])
    for topic in sorted(base["topics"] - head["topics"] - set(by_name)):
        breaks.append(f"odea help {topic}: help topic removed")
    for code in sorted(base["codes"] - head["codes"]):
        breaks.append(f"odea: exit code {code} removed")
    return breaks


def settings_of(tree: Tree) -> set[str]:
    sources = [n for n in tree.names(SERVER_CMD) if n.endswith(".go") and not n.endswith("_test.go")]
    found = set().union(*(SETTING.findall(tree.read(n)) for n in sources))
    if not found:
        raise Unreadable(f"no ODEA_ setting found in {SERVER_CMD}")
    return found


def contract_of(tree: Tree) -> dict:
    spec = tree.read(OPENAPI)
    if spec is None:
        raise Unreadable(f"{OPENAPI} is missing")
    return {"openapi": load_openapi(spec), "grammar": grammar_of(tree), "settings": settings_of(tree)}


def diff_contract(base: dict, head: dict) -> list[str]:
    breaks = diff_openapi(base["openapi"], head["openapi"])
    breaks += diff_grammar(base["grammar"], head["grammar"])
    breaks += [f"{name}: setting no longer read by odea-server" for name in sorted(base["settings"] - head["settings"])]
    return list(dict.fromkeys(breaks))


def is_breaking(title: str) -> bool:
    parsed = pr_title.parse_title(title.strip())
    return parsed is not None and parsed.breaking


def report(tag: str, new: list[str], accepted: list[str], excepted: list[str], allowed: bool) -> str:
    lines = [f"## Public contract since {tag}", ""]
    if not new:
        lines.append("No new break.")
    else:
        lines.append(f"{len(new)} break(s), " + ("accepted by a `!` title:" if allowed else "refused:"))
        lines += [""] + [f"- {b}" for b in new]
        if not allowed:
            lines += ["", ADVICE]
    if excepted:
        lines += ["", f"Accepted exceptions, listed in this check ({len(excepted)}):", ""] + [f"- {b}" for b in excepted]
    if accepted:
        lines += ["", f"Already on the base branch ({len(accepted)}):", ""] + [f"- {b}" for b in accepted]
    return "\n".join(lines) + "\n"


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Refuse a break of the public contract (ADR 0002).")
    parser.add_argument("--tag", help="reference (default: the last stable tag reachable from HEAD)")
    parser.add_argument("--accepted", help="base revision of the change: its breaks do not fail again")
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parent.parent)
    args = parser.parse_args(argv)
    try:
        tag = args.tag or last_stable_tag(args.root)
        reference = contract_of(Tree(args.root, tag))
        found = diff_contract(reference, contract_of(Tree(args.root)))
        before = set(diff_contract(reference, contract_of(Tree(args.root, args.accepted)))) if args.accepted else set()
        title = os.environ.get("PR_TITLE", "")
        titles = [title] if title else git(
            "log", "--format=%s", f"{args.accepted}..HEAD" if args.accepted else "-1", root=args.root).splitlines()
    except (Unreadable, ValueError, KeyError) as err:
        print(f"ERROR: the public contract could not be checked: {err}", file=sys.stderr)
        return 2
    excepted = [b for b in found if b in EXCEPTIONS and b not in before]
    new = [b for b in found if b not in before and b not in EXCEPTIONS]
    allowed = any(is_breaking(t) for t in titles)
    text = report(tag, new, [b for b in found if b in before], excepted, allowed)
    print(text, end="")
    summary = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary:
        with open(summary, "a", encoding="utf-8") as out:
            out.write(text)
    return 1 if new and not allowed else 0


if __name__ == "__main__":
    raise SystemExit(main())
