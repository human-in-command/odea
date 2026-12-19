"""Unit tests for tools/events_corpus.py (pure transforms, no database)."""
from __future__ import annotations

import importlib.util
import json
import os
import tempfile
import unittest
from pathlib import Path

TOOLS_DIR = Path(__file__).resolve().parent
_spec = importlib.util.spec_from_file_location("events_corpus", TOOLS_DIR / "events_corpus.py")
assert _spec is not None and _spec.loader is not None
ec = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ec)


class TestAnonymise(unittest.TestCase):
    def test_address_mapping_is_consistent(self) -> None:
        rows = [
            {"id": 1, "event": "document", "event_data": {"qui": "api-core-claude@host-a"},
             "content": "Document \"Spec\" deposited by api-core-claude@host-a", "caused_by": ""},
            {"id": 2, "event": "left", "event_data": {"qui": "api-core-claude@host-a « Expert UX »"},
             "content": "api-core-claude@host-a left the thread", "caused_by": "api-core-claude@host-a"},
        ]
        out = ec.anonymise_rows(rows)
        self.assertEqual(out[0]["event_data"]["qui"], "agent-1@machine-1")
        self.assertEqual(out[1]["caused_by"], "agent-1@machine-1")
        self.assertTrue(out[1]["event_data"]["qui"].startswith("agent-1@machine-1"))
        self.assertIn("agent-1@machine-1", out[0]["content"])
        self.assertNotIn("api-core-claude", json.dumps(out))
        self.assertNotIn("host-a", json.dumps(out))

    def test_code_suffix_becomes_token(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "removed",
            "event_data": {"retire": "demo-ops-claude@host#Expert Odea"},
            "content": "demo-ops-claude@host#Expert Odea left the thread",
            "caused_by": "",
        }])
        self.assertEqual(out[0]["event_data"]["retire"], "agent-1@machine-1#C1")
        self.assertNotIn("Expert", json.dumps(out))

    def test_free_text_token_masks_digits_in_mixed_tokens(self) -> None:
        original = (
            "ghp_" + "abc123def456" + " "
            + "sk-" + "ABC123xyz789" + " "
            + "MYKEY" + "123ABC456DEF789" + " "
            + "password=" + "hunter2" + " 14"
        )
        out = ec.anonymise_rows([{
            "id": 1, "event": "goal",
            "event_data": {"quoi": original},
            "content": "x", "caused_by": "",
        }])
        quoi = out[0]["event_data"]["quoi"]
        self.assertEqual(len(quoi), len(original))
        # mixed letter/digit tokens are masked entirely
        self.assertNotIn("ghp", quoi)
        self.assertNotIn("abc123def456", quoi)
        self.assertNotIn("ABC", quoi)
        self.assertNotIn("xyz789", quoi)
        self.assertNotIn("MYKEY", quoi)
        self.assertNotIn("hunter", quoi)
        # standalone numbers are kept
        self.assertIn("14", quoi)
        self.assertEqual(quoi.count("14"), 1)

    def test_content_keeps_structural_words(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "document", "event_data": None,
            "content": "Document \"Secret title\" deposited by api-core-claude@host-a",
            "caused_by": "",
        }])
        content = out[0]["content"]
        self.assertIn("Document", content)
        self.assertIn("deposited by", content)
        self.assertNotIn("Secret", content)
        self.assertIn('"', content)

    def test_closed_list_values_untouched(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "removed",
            "event_data": {"par": "passerelle", "etape": "expiree", "qui": "guest-1"},
            "content": "Guest gateway expired", "caused_by": "",
        }])
        self.assertEqual(out[0]["event_data"]["par"], "passerelle")
        self.assertEqual(out[0]["event_data"]["etape"], "expiree")

    def test_plain_name_qui_is_tokenised(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "opened",
            "event_data": {"qui": "Emma Dupont"},
            "content": "x", "caused_by": "",
        }])
        qui = out[0]["event_data"]["qui"]
        self.assertNotIn("Emma", qui)
        self.assertNotIn("Dupont", qui)
        self.assertEqual(len(qui), len("Emma Dupont"))

    def test_non_latin_and_accented_names_are_masked(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "opened",
            "event_data": {"qui": "Алиса wrote", "content": "Élodie wrote"},
            "content": "x", "caused_by": "",
        }])
        blob = json.dumps(out, ensure_ascii=False)
        self.assertNotIn("Алиса", blob)
        self.assertNotIn("Élodie", blob)
        # whole mixed token is masked, standalone number kept
        out2 = ec.anonymise_rows([{
            "id": 2, "event": "goal",
            "event_data": {"quoi": "Élodie 14"},
            "content": "x", "caused_by": "",
        }])
        quoi = out2[0]["event_data"]["quoi"]
        self.assertNotIn("Élodie", quoi)
        self.assertIn("14", quoi)

    def test_unknown_key_is_tokenised_by_default(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "invited",
            "event_data": {"mystery_key": "some private note", "provider": "anthropic"},
            "content": "x", "caused_by": "",
        }])
        self.assertNotIn("private", json.dumps(out))
        self.assertNotIn("anthropic", json.dumps(out))

    def test_dotted_domain_is_mapped_without_suffix_leak(self) -> None:
        out = ec.anonymise_rows([
            {"id": 1, "event": "left",
             "event_data": {"qui": "worker-claude@box.lan"},
             "content": "worker-claude@box.lan left the thread.", "caused_by": ""},
            {"id": 2, "event": "left",
             "event_data": {"qui": "worker-claude@box.lan.fr"},
             "content": "x", "caused_by": ""},
        ])
        self.assertEqual(out[0]["event_data"]["qui"], "agent-1@machine-1")
        self.assertIn("agent-1@machine-1 left", out[0]["content"])
        blob = json.dumps(out)
        self.assertNotIn("box", blob)
        self.assertNotIn(".lan", blob)
        self.assertNotIn("machine-2.xxx", blob)

    def test_ip_and_url_are_masked(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "launch_failed",
            "event_data": {"mystery_key": "see 203.0.113.7 and https://internal.example/secret"},
            "content": "failed on 198.51.100.9 yesterday", "caused_by": "",
        }])
        blob = json.dumps(out)
        self.assertNotIn("203.0.113.7", blob)
        self.assertNotIn("198.51.100.9", blob)
        self.assertNotIn("internal.example", blob)
        self.assertNotIn("https://", blob)

    def test_machine_field_mapped(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "launch_failed",
            "event_data": {"machine": "host-a", "raison": "timeout"},
            "content": "Spawn failed", "caused_by": "",
        }])
        self.assertEqual(out[0]["event_data"]["machine"], "machine-1")

    def test_address_key_embedded_at_is_fully_rewritten(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "removed",
            "event_data": {"qui": "Alice Martin <alice@box.lan>",
                           "who": "bob, alice@box.lan"},
            "content": "who: bob, alice@box.lan", "caused_by": "",
        }])
        blob = json.dumps(out)
        self.assertNotIn("Alice Martin", blob)
        self.assertNotIn("alice@box.lan", blob)
        self.assertNotIn("bob", blob)
        self.assertIn("agent-1@machine-1", blob)

    def test_dict_keys_outside_closed_set_are_kept(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "invited",
            "event_data": {"titre": "Spec", "travail": True, "notes": [{"by": "gateway"}]},
            "content": "x", "caused_by": "",
        }])
        blob = json.dumps(out)
        self.assertIn("titre", blob)
        self.assertIn("travail", blob)
        self.assertIn("notes", blob)
        self.assertIn("by", blob)
        self.assertEqual(out[0]["event_data"]["titre"], "xxxx")
        self.assertEqual(out[0]["event_data"]["travail"], True)
        self.assertNotIn("Spec", blob)

    def test_keep_key_with_address_is_tokenised(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "removed",
            "event_data": {"by": "alice@box.lan", "state": "Alice private"},
            "content": "x", "caused_by": "",
        }])
        blob = json.dumps(out)
        self.assertNotIn("alice@box.lan", blob)
        self.assertNotIn("Alice private", blob)

    def test_top_level_extra_field_is_anonymised(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "document", "custom_field": "leak this text",
            "content": "x", "caused_by": "",
        }])
        blob = json.dumps(out)
        self.assertNotIn("leak this text", blob)
        self.assertIn("custom_field", blob)

    def test_ipv6_is_masked(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "launch_failed",
            "event_data": {"mystery_key": "see 2001:db8::1 and ::1"},
            "content": "x", "caused_by": "",
        }])
        blob = json.dumps(out)
        self.assertNotIn("2001:db8::1", blob)
        self.assertNotIn("::1", blob)

    def test_ipv6_all_digit_groups_and_mapped(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "launch_failed",
            "event_data": {"mystery_key": "2600:1700:1:2:3:4:5:6 and ::ffff:a.b.c.d"},
            "content": "x", "caused_by": "",
        }])
        blob = json.dumps(out)
        self.assertNotIn("2600:1700:1:2:3:4:5:6", blob)
        self.assertNotIn("::ffff", blob)

    def test_ipv6_partial_prefixes_and_times(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "launch_failed",
            "event_data": {"mystery_key": "fe80::1 and 2001:db8::/32 at 12:30:45"},
            "content": "x", "caused_by": "",
        }])
        blob = json.dumps(out)
        self.assertNotIn("fe80", blob)
        self.assertNotIn("2001:db8", blob)
        self.assertIn("12:30:45", blob)

    def test_keep_key_only_real_enum_values(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "removed",
            "event_data": {"by": "jean_dupont", "par": "availability",
                           "stage": "expiree"},
            "content": "x", "caused_by": "",
        }])
        self.assertNotIn("jean_dupont", json.dumps(out))
        self.assertEqual(out[0]["event_data"]["par"], "availability")
        self.assertEqual(out[0]["event_data"]["stage"], "expiree")

    def test_handover_keeps_par_relais(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "invited",
            "event_data": {"par": "relais", "qui": "agent-9@host-b « Role C »",
                           "releve": "agent-9@host-b#code-a", "auto": True},
            "content": "Session handover", "caused_by": "",
        }])
        self.assertEqual(out[0]["event_data"]["par"], "relais")
        releve = out[0]["event_data"]["releve"]
        self.assertNotIn("agent-9@host-b", releve)
        self.assertRegex(releve, r"^agent-\d+@machine-\d+#C\d+$")

    def test_credit_exhausted_keeps_par_and_fenetre(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "invited",
            "event_data": {"par": "credit_epuise", "session": "agent-7@host-a « Role A »",
                           "provider": "anthropic", "utilisation": 100, "fenetre": "week"},
            "content": "Session blocked on exhausted credit", "caused_by": "",
        }])
        self.assertEqual(out[0]["event_data"]["par"], "credit_epuise")
        self.assertEqual(out[0]["event_data"]["fenetre"], "week")

    def test_wakeup_keeps_iso_date(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "wake",
            "event_data": {"quoi": "pose", "qui": "operator@host-a",
                           "texte": "Check the CI", "date": "2026-12-04T14:07:21Z"},
            "content": "Wake-up scheduled for 2026-12-04T14:07:21Z.", "caused_by": "",
        }])
        self.assertEqual(out[0]["event_data"]["date"], "2026-12-04T14:07:21Z")
        self.assertIn("2026-12-04T14:07:21Z", out[0]["content"])

    def test_wakeup_keeps_bare_date(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "wake",
            "event_data": {"quoi": "pose", "date": "2026-12-04"},
            "content": "Wake-up on 2026-12-04.", "caused_by": "",
        }])
        self.assertEqual(out[0]["event_data"]["date"], "2026-12-04")
        self.assertIn("2026-12-04", out[0]["content"])

    def test_document_update_keeps_its_version_marker(self) -> None:
        out = ec.anonymise_rows([{
            "id": 1, "event": "document", "event_data": None,
            "content": 'agent-9@host-a updated "Quarterly plan v2" (v12)', "caused_by": "",
        }])
        self.assertRegex(out[0]["content"], r'^agent-1@machine-1 updated "x+ x+ xx" \(v12\)$')


class TestCollectSql(unittest.TestCase):
    def test_sql_is_read_only_representatives_plus_no_data(self) -> None:
        self.assertIn("BEGIN TRANSACTION READ ONLY", ec.COLLECT_SQL)
        self.assertIn("DISTINCT ON (event, form)", ec.COLLECT_SQL)
        self.assertIn("event_data IS NULL OR event IS NULL", ec.COLLECT_SQL)
        self.assertIn("m.kind = 'system'", ec.COLLECT_SQL)
        for key in ("by", "par", "etape", "quoi", "stage"):
            self.assertIn("event_data->>'%s'" % key, ec.COLLECT_SQL)


class TestCompare(unittest.TestCase):
    def _golden(self, text: str) -> list[dict]:
        return [
            {"id": 1, "event": "opened", "locale": "fr", "family": "thread",
             "tone": None, "who": "Emma", "text": text},
            {"id": 1, "event": "opened", "locale": "en", "family": "thread",
             "tone": None, "who": "Emma", "text": "Emma opened the thread"},
        ]

    def test_identical_has_no_difference(self) -> None:
        self.assertEqual(ec.compare_golden(self._golden("Emma opened the thread"), self._golden("Emma opened the thread")), [])

    def test_changed_text_is_reported(self) -> None:
        diffs = ec.compare_golden(self._golden("Emma opened the thread"), self._golden("Another text"))
        self.assertEqual(len(diffs), 1)
        self.assertEqual(diffs[0]["field"], "text")
        self.assertEqual(diffs[0]["locale"], "fr")

    def test_missing_row_is_reported(self) -> None:
        diffs = ec.compare_golden(self._golden("x"), self._golden("x")[:1])
        self.assertEqual(len(diffs), 1)
        self.assertEqual(diffs[0]["field"], "row")


class TestSyntheticCorpus(unittest.TestCase):
    def test_fixture_loads_and_covers_core_events(self) -> None:
        rows = ec.read_jsonl(TOOLS_DIR / "testdata" / "events_synthetic_corpus.jsonl")
        self.assertGreaterEqual(len(rows), 40)
        events = {row["event"] for row in rows if row["event"]}
        for expected in ("document", "opened", "goal", "renamed", "reopened",
                         "left", "invited", "joined", "removed", "wake",
                         "block_status", "question_closed", "request_withdrawn",
                         "launch_failed", "closed", "closed_cold", "launch",
                         "launch_done", "end_requested", "end_failed",
                         "mandate", "block_remark", "document_remarque",
                         "fermeture", "renommage", "mandat",
                         "end_warned", "closed_no_agent", "invite_pending",
                         "invite_approved", "gateway_proposal",
                         "gateway_proposal_decided"):
            self.assertIn(expected if expected != "mandate" else "mandat", events)
        # Anonymising the fixture must keep it renderable in shape: ids and
        # event names survive, and no fixture handle leaks through.
        out = ec.anonymise_rows(rows)
        ids = [row["id"] for row in out]
        self.assertEqual(ids, sorted(ids))
        blob = json.dumps(out, ensure_ascii=False)
        self.assertNotIn("api-core-claude@host-a", blob)


class TestMainExitCodes(unittest.TestCase):
    def _write_tmp(self, rows: list[dict]) -> str:
        fd, path = tempfile.mkstemp(suffix=".jsonl")
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            for row in rows:
                fh.write(json.dumps(row) + "\n")
        return path

    def test_missing_input_exit_2(self) -> None:
        fd, out = tempfile.mkstemp(suffix=".jsonl")
        os.close(fd)
        os.unlink(out)
        try:
            self.assertEqual(ec.main(["anonymise", "--input", "/nonexistent.jsonl",
                                      "--out", out]), 2)
        finally:
            if os.path.exists(out):
                os.unlink(out)

    def test_bad_json_exit_2(self) -> None:
        fd, path = tempfile.mkstemp(suffix=".jsonl")
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write("{not json}\n")
        try:
            self.assertEqual(ec.main(["anonymise", "--input", path,
                                      "--out", "/tmp/does-not-matter.jsonl"]), 2)
        finally:
            os.unlink(path)

    def test_compare_identical_exit_0(self) -> None:
        row = {"id": 1, "event": "opened", "locale": "fr", "family": "thread",
               "tone": None, "who": "a", "text": "t"}
        before = self._write_tmp([row])
        after = self._write_tmp([row])
        try:
            self.assertEqual(ec.main(["compare", "--before", before, "--after", after]), 0)
        finally:
            os.unlink(before)
            os.unlink(after)

    def test_compare_different_exit_1(self) -> None:
        before = self._write_tmp([{"id": 1, "event": "opened", "locale": "fr",
                                   "family": "thread", "tone": None, "who": "a",
                                   "text": "t"}])
        after = self._write_tmp([{"id": 1, "event": "opened", "locale": "fr",
                                  "family": "thread", "tone": None, "who": "a",
                                  "text": "u"}])
        try:
            self.assertEqual(ec.main(["compare", "--before", before, "--after", after]), 1)
        finally:
            os.unlink(before)
            os.unlink(after)

    def test_anonymise_non_dict_row_exit_2(self) -> None:
        fd, path = tempfile.mkstemp(suffix=".jsonl")
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write("[1, 2]\n")
        try:
            self.assertEqual(ec.main(["anonymise", "--input", path,
                                      "--out", "/tmp/does-not-matter.jsonl"]), 2)
        finally:
            os.unlink(path)

    def test_compare_non_hashable_id_exit_2(self) -> None:
        row = {"id": [1], "event": "opened", "locale": "fr", "family": "thread",
               "tone": None, "who": "a", "text": "t"}
        before = self._write_tmp([row])
        after = self._write_tmp([row])
        try:
            self.assertEqual(ec.main(["compare", "--before", before, "--after", after]), 2)
        finally:
            os.unlink(before)
            os.unlink(after)

    def test_deeply_nested_row_exit_2(self) -> None:
        node: dict = {}
        cur = node
        for _ in range(2000):
            cur["k"] = {}
            cur = cur["k"]
        fd, path = tempfile.mkstemp(suffix=".jsonl")
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(json.dumps({"event_data": node}) + "\n")
        try:
            self.assertEqual(ec.main(["anonymise", "--input", path,
                                      "--out", "/tmp/does-not-matter.jsonl"]), 2)
        finally:
            os.unlink(path)

    def test_collect_uses_pgdatabase_env_not_dbname_argv(self) -> None:
        captured: dict = {}
        orig_run = ec.subprocess.run
        orig_which = ec.shutil.which

        def fake_which(cmd):
            return "/usr/bin/psql" if cmd == "psql" else None

        def fake_run(cmd, **kwargs):
            captured["cmd"] = list(cmd)
            captured["env"] = kwargs.get("env", {})

            class Proc:
                returncode = 0
                stdout = ""
                stderr = ""

            return Proc()

        ec.shutil.which = fake_which
        ec.subprocess.run = fake_run
        try:
            ec.run_collect("postgresql://op:secret@dbhost:5432/corpus_test?sslmode=disable")
            self.assertNotIn("--dbname", captured["cmd"])
            env = captured["env"]
            self.assertEqual(env.get("PGHOST"), "dbhost")
            self.assertEqual(env.get("PGPORT"), "5432")
            self.assertEqual(env.get("PGUSER"), "op")
            self.assertEqual(env.get("PGPASSWORD"), "secret")
            self.assertEqual(env.get("PGDATABASE"), "corpus_test")
            self.assertNotEqual(env.get("PGDATABASE"), "postgresql://op:secret@dbhost:5432/corpus_test?sslmode=disable")
            self.assertIn("default_transaction_read_only=on", env.get("PGOPTIONS", ""))
        finally:
            ec.shutil.which = orig_which
            ec.subprocess.run = orig_run


if __name__ == "__main__":
    unittest.main()
