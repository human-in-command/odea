"""Tests for tools/contract_break.py: fixtures of the three sources, in a throwaway repository."""

import contextlib
import copy
import io
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import contract_break as cb  # noqa: E402

ITEM = {"type": "object", "required": ["id"], "properties": {
    "id": {"type": "integer"},
    "title": {"type": "string"},
    "state": {"type": "string", "enum": ["open", "closed"]},
    "on": {"type": "boolean"},
}}
BODY = {"type": "object", "required": ["content"], "properties": {
    "content": {"type": "string"},
    "reply_to": {"anyOf": [{"type": "integer"}, {"type": "null"}]},
}}


def json_content(schema):
    return {"content": {"application/json": {"schema": schema}}}


def route():
    return {"post": {
        "parameters": [
            {"name": "thread_id", "in": "path", "required": True, "schema": {"type": "integer"}},
            {"name": "limit", "in": "query", "schema": {"type": "integer"}},
        ],
        "requestBody": json_content({"$ref": "#/components/schemas/Body"}),
        "responses": {"200": json_content({"type": "object", "properties": {
            "items": {"type": "array", "items": {"$ref": "#/components/schemas/Item"}}}})},
    }}


def spec():
    return {
        "openapi": "3.1.0",
        "paths": {
            "/api/v3/threads/{thread_id}": route(),
            "/api/v3/ui/threads/{thread_id}": route(),
            "/api/v3/connector/sync/{thread_id}": route(),
        },
        "components": {"schemas": {"Item": copy.deepcopy(ITEM), "Body": copy.deepcopy(BODY)}},
    }


def grammar():
    return {
        "codes": {"ok": 0, "refusal": 1},
        "global": [{"name": "json", "flags": ["--json"], "type": "flag"}],
        "topics": [{"name": "rendering", "former": "rendu"}],
        "commands": [{
            "name": "write", "former": "ecrire", "text": "required",
            "args": [{"name": "thread", "former": "fil", "type": "int"}],
            "opts": [{"name": "reply_to", "flags": ["--reply-to"], "former_flags": ["--repond"], "type": "int"},
                     {"name": "kind", "flags": ["--kind"], "type": "choice", "choices": ["note", "plan"]}],
        }],
    }


FRENCH = {
    "codes": {"ok": 0, "refus": 1},
    "globales": [{"nom": "json", "drapeaux": ["--json"], "type": "drapeau"}],
    "sujets": [{"nom": "rendu", "en": "rendering"}],
    "commandes": [{
        "nom": "ecrire", "en": "write", "texte": "requis", "alias": {},
        "args": [{"nom": "fil", "en": "thread", "type": "entier"}],
        "opts": [{"nom": "repond", "en": "reply_to", "drapeaux": ["--repond"], "en_drapeaux": ["--reply-to"],
                  "type": "entier"},
                 {"nom": "kind", "drapeaux": ["--kind"], "type": "choix", "choix": ["note", "plan"]}],
    }],
}
ALIASES = 'var EnglishAliases = map[string]string{\n\t"send": "write",\n}\n'
SETTINGS = 'a := getenv("ODEA_MODE")\nb := envDuration(getenv, "ODEA_SESSION_EXPIRY", 0)\n'


class Repo:
    """A repository holding the three sources, tagged v1.0.0 with the single grammar file."""

    def __init__(self, root: Path):
        self.root = root
        self.git("init", "-q", "-b", "main")
        self.write(cb.OPENAPI, json.dumps(spec()))
        self.write(cb.GRAMMAR_FILE, json.dumps(FRENCH))
        self.write(cb.ALIASES, ALIASES)
        self.write(cb.SERVER_CMD + "config.go", SETTINGS)
        self.commit("feat: first (#1)")
        self.git("tag", "v1.0.0")
        (root / cb.GRAMMAR_FILE).unlink()
        self.write(cb.GRAMMAR_DIR + "write.json", json.dumps(grammar()))
        self.commit("refactor: split the grammar")

    def git(self, *args):
        subprocess.run(["git", "-C", str(self.root), "-c", "user.name=t", "-c", "user.email=t@example.test",
                        "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false", *args],
                       check=True, capture_output=True)

    def write(self, path, text):
        target = self.root / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text, encoding="utf-8")

    def commit(self, subject):
        self.git("add", "-A")
        self.git("commit", "-q", "-m", subject)


class ContractBreakTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.repo = Repo(Path(folder.name))
        self.spec, self.grammar = spec(), grammar()

    def run_check(self, title="chore: change", accepted=None):
        self.repo.write(cb.OPENAPI, json.dumps(self.spec))
        self.repo.write(cb.GRAMMAR_DIR + "write.json", json.dumps(self.grammar))
        argv = ["--root", str(self.repo.root)] + (["--accepted", accepted] if accepted else [])
        out = io.StringIO()
        with mock.patch.dict(os.environ, {"PR_TITLE": title}), contextlib.redirect_stdout(out), \
                contextlib.redirect_stderr(out):
            os.environ.pop("GITHUB_STEP_SUMMARY", None)
            code = cb.main(argv)
        return code, out.getvalue()

    def refused(self, *expected):
        code, out = self.run_check()
        self.assertEqual(code, 1, out)
        for line in expected:
            self.assertIn(f"- {line}", out)

    def passes(self):
        code, out = self.run_check()
        self.assertEqual(code, 0, out)
        self.assertIn("No new break.", out)

    def item(self):
        return self.spec["components"]["schemas"]["Item"]["properties"]

    def body(self):
        return self.spec["components"]["schemas"]["Body"]

    def command(self):
        return self.grammar["commands"][0]


    def test_same_contract_passes_across_both_grammar_forms(self):
        self.passes()

    def test_additions_pass(self):
        self.item()["extra"] = {"type": "string"}
        self.item()["state"]["enum"].append("muted")
        self.body()["properties"]["summary"] = {"type": "string"}
        self.spec["paths"]["/api/v3/new"] = route()
        self.command()["opts"].append({"name": "quiet", "flags": ["--quiet"], "type": "flag"})
        self.command()["args"].append({"name": "note", "type": "string", "optional": True})
        self.grammar["commands"].append({"name": "hide"})
        self.repo.write(cb.SERVER_CMD + "more.go", 'getenv("ODEA_TIMEZONE")\n')
        self.passes()

    def test_removed_response_field_fails_outside_ui_only(self):
        for path in ("/api/v3/ui/threads/{thread_id}", "/api/v3/connector/sync/{thread_id}"):
            self.spec["paths"][path]["post"]["responses"] = {}
        self.passes()
        del self.item()["title"]
        self.refused("POST /api/v3/threads/{thread_id} response 200 .items[].title: field removed or renamed")

    def test_field_named_like_a_yaml_boolean_is_read_as_a_name(self):
        del self.item()["on"]
        self.refused("POST /api/v3/threads/{thread_id} response 200 .items[].on: field removed or renamed")

    def test_type_change_and_enum_removal(self):
        self.item()["title"] = {"anyOf": [{"type": "string"}, {"type": "null"}]}
        self.item()["state"]["enum"].remove("closed")
        self.body()["properties"]["content"] = {"type": "integer"}
        self.refused(
            "POST /api/v3/threads/{thread_id} response 200 .items[].title: type changed from string to null|string",
            'POST /api/v3/threads/{thread_id} response 200 .items[].state: enum value "closed" removed',
            "POST /api/v3/threads/{thread_id} request .content: type changed from string to integer")

    def test_a_wider_request_and_a_narrower_response_pass(self):
        self.body()["properties"]["content"] = {"anyOf": [{"type": "string"}, {"type": "null"}]}
        self.spec["components"]["schemas"]["Item"]["required"].append("title")
        self.passes()

    def test_new_required_inputs(self):
        self.body()["properties"]["kind"] = {"type": "string"}
        self.body()["required"] += ["kind", "reply_to"]
        self.spec["paths"]["/api/v3/threads/{thread_id}"]["post"]["parameters"].append(
            {"name": "since", "in": "query", "required": True, "schema": {"type": "integer"}})
        self.refused(
            "POST /api/v3/threads/{thread_id} request .kind: new required field",
            "POST /api/v3/threads/{thread_id} request .reply_to: new required field",
            "POST /api/v3/threads/{thread_id} query parameter since: new required parameter")

    def test_removed_route_and_parameter(self):
        post = self.spec["paths"]["/api/v3/threads/{thread_id}"]["post"]
        del post["parameters"][1]
        self.refused("POST /api/v3/threads/{thread_id} query parameter limit: removed or renamed")
        del self.spec["paths"]["/api/v3/threads/{thread_id}"]
        self.refused("POST /api/v3/threads/{thread_id}: operation removed or renamed")

    def test_renamed_path_parameter_keeps_the_address(self):
        renamed = self.spec["paths"].pop("/api/v3/threads/{thread_id}")
        renamed["post"]["parameters"][0]["name"] = "id"
        self.spec["paths"]["/api/v3/threads/{id}"] = renamed
        self.passes()


    def test_removed_option_alias_choice_and_synonym(self):
        options = self.command()["opts"]
        options[0]["former_flags"] = []
        options[1]["choices"] = ["note"]
        self.repo.write(cb.ALIASES, "var EnglishAliases = map[string]string{\n}\n")
        self.refused("odea write --repond: option removed or renamed",
                     "odea write --kind: choice 'plan' removed",
                     "odea write: command alias 'send' removed")
        del options[0]
        self.refused("odea write --reply-to: option removed or renamed")

    def test_renamed_command_and_new_required_argument(self):
        self.command()["name"] = "post"
        self.command()["args"].append({"name": "note", "type": "string"})
        self.refused("odea write: command removed or renamed")
        self.command().update(name="write", former="ecrire")
        self.refused("odea write <note>: new required argument")

    def test_removed_setting(self):
        self.repo.write(cb.SERVER_CMD + "config.go", 'getenv("ODEA_MODE")\n')
        self.refused("ODEA_SESSION_EXPIRY: setting no longer read by odea-server")


    def test_breaking_title_passes_and_lists_the_breaks(self):
        del self.item()["title"]
        code, out = self.run_check(title="feat!: drop the title (#2)")
        self.assertEqual(code, 0, out)
        self.assertIn(".items[].title: field removed or renamed", out)

    def test_without_a_pr_title_the_added_commits_decide(self):
        del self.item()["title"]
        self.repo.write(cb.OPENAPI, json.dumps(self.spec))
        self.repo.commit("fix!: drop the title (#2) (#3)")
        self.assertEqual(self.run_check(title="", accepted="HEAD~1")[0], 0)

    def test_break_already_on_the_base_does_not_fail_the_next_change(self):
        del self.item()["title"]
        self.repo.write(cb.OPENAPI, json.dumps(self.spec))
        self.repo.commit("fix!: drop the title (#2)")
        code, out = self.run_check(accepted="HEAD")
        self.assertEqual(code, 0, out)
        self.assertIn("Already on the base branch (1)", out)
        del self.item()["state"]
        code, out = self.run_check(accepted="HEAD")
        self.assertEqual(code, 1, out)
        self.assertIn("1 break(s), refused", out)

    def test_only_the_listed_exceptions_pass_on_the_proposal_route(self):
        path = "/api/v3/threads/{thread_id}/blocks/{block_id}/proposals"
        text = {"type": "string"}
        created = {"type": "object", "properties": {"woken": text, "proposal": {
            "type": "object", "properties": {"id": text}}}}
        corrected = {"type": "object", "properties": {"block": text, "woken": text, "proposal": {
            "type": "object",
            "properties": {name: text for name in ("id", "block_version", "decided_by", "diff", "stale")}}}}
        self.spec["paths"][path] = {"post": {"responses": {"201": json_content({"oneOf": [corrected, created]})}}}
        self.repo.write(cb.OPENAPI, json.dumps(self.spec))
        self.repo.commit("feat: proposals (#2)")
        self.repo.git("tag", "v1.1.0")
        answer = self.spec["paths"][path]["post"]["responses"]["201"]["content"]["application/json"]
        answer["schema"] = created
        code, out = self.run_check()
        self.assertEqual(code, 0, out)
        self.assertIn("Accepted exceptions, listed in this check (5)", out)
        del created["properties"]["woken"]
        code, out = self.run_check()
        self.assertEqual(code, 1, out)
        self.assertIn("1 break(s), refused", out)
        self.assertIn(f"- POST {path} response 201 .woken: field removed or renamed", out)

    def test_unreadable_source_fails_the_check(self):
        (self.repo.root / cb.SERVER_CMD / "config.go").unlink()
        code, out = self.run_check()
        self.assertEqual(code, 2, out)


if __name__ == "__main__":
    unittest.main()
