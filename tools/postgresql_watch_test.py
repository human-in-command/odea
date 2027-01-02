#!/usr/bin/env python3
"""Unit tests for tools/postgresql_watch.py."""

from __future__ import annotations

import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import postgresql_watch  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
PIN_PATH = ROOT / "packaging" / "postgresql-pin.json"

SAMPLE_INDEX_HTML = """<!doctype html>
<html><body>
<a href="v16.14/">v16.14/</a>
<a href="v17.0/">v17.0/</a>
<a href="v17.9/">v17.9/</a>
<a href="v17.10/">v17.10/</a>
<a href="v17.12/">v17.12/</a>
<a href="v17.13/">v17.13/</a>
<a href="v17beta3/">v17beta3/</a>
<a href="v17rc1/">v17rc1/</a>
<a href="v18.1/">v18.1/</a>
</body></html>
"""


class PostgresqlWatchTest(unittest.TestCase):
    def test_parses_numeric_pg17_versions_and_ignores_prereleases(self) -> None:
        versions = postgresql_watch.parse_pg17_versions_from_index(SAMPLE_INDEX_HTML)
        self.assertEqual(versions, ["17.0", "17.9", "17.10", "17.12", "17.13"])
        self.assertEqual(postgresql_watch.latest_pg17_version(SAMPLE_INDEX_HTML), "17.13")

    def test_numeric_version_comparison(self) -> None:
        self.assertTrue(postgresql_watch.is_newer_version("17.9", "17.10"))
        self.assertTrue(postgresql_watch.is_newer_version("17.12", "17.13"))
        self.assertFalse(postgresql_watch.is_newer_version("17.12", "17.12"))
        self.assertFalse(postgresql_watch.is_newer_version("17.12", "17.11"))

    def test_parse_official_sha256(self) -> None:
        digest = "a" * 64
        text = f"{digest}  postgresql-17.13.tar.bz2\n"
        self.assertEqual(
            postgresql_watch.parse_official_sha256(text, "postgresql-17.13.tar.bz2"),
            digest,
        )
        with self.assertRaises(postgresql_watch.WatchError):
            postgresql_watch.parse_official_sha256(text, "postgresql-17.14.tar.bz2")

    def test_decide_alert_action_create_noop_and_update(self) -> None:
        sha13 = "b" * 64
        sha14 = "c" * 64
        src13, sha_url13 = postgresql_watch.postgresql_pin.expected_source_urls("17.13")
        src14, sha_url14 = postgresql_watch.postgresql_pin.expected_source_urls("17.14")

        up_to_date = postgresql_watch.decide_alert_action(
            existing_issues=[],
            pinned_version="17.12",
            pinned_tag="postgresql-17.12-1",
            latest_version="17.12",
            source_url=src13,
            sha256_url=sha_url13,
            source_sha256=sha13,
        )
        self.assertEqual(up_to_date["action"], "noop")

        created = postgresql_watch.decide_alert_action(
            existing_issues=[],
            pinned_version="17.12",
            pinned_tag="postgresql-17.12-1",
            latest_version="17.13",
            source_url=src13,
            sha256_url=sha_url13,
            source_sha256=sha13,
        )
        self.assertEqual(created["action"], "create")
        self.assertIn("[postgresql-watch]", created["title"])
        self.assertIn("odea-postgresql-watch:latest=17.13", created["body"])
        self.assertIn("### Does it change a screen?\n\nNo\n\n", created["body"])
        self.assertIn("No example: scheduled upstream PostgreSQL version alert, no UI screen change.", created["body"])
        self.assertIn("```bash\npython3 tools/postgresql_pin.py apply-manifest", created["body"])

        existing = [{"number": 4001, "title": created["title"], "body": created["body"]}]
        deduped = postgresql_watch.decide_alert_action(
            existing_issues=existing,
            pinned_version="17.12",
            pinned_tag="postgresql-17.12-1",
            latest_version="17.13",
            source_url=src13,
            sha256_url=sha_url13,
            source_sha256=sha13,
        )
        self.assertEqual(deduped["action"], "noop")
        self.assertEqual(deduped["issue_number"], 4001)

        bumped = postgresql_watch.decide_alert_action(
            existing_issues=existing,
            pinned_version="17.12",
            pinned_tag="postgresql-17.12-1",
            latest_version="17.14",
            source_url=src14,
            sha256_url=sha_url14,
            source_sha256=sha14,
        )
        self.assertEqual(bumped["action"], "update")
        self.assertEqual(bumped["issue_number"], 4001)
        self.assertIn("17.14", bumped["comment"])

    def test_cli_check_and_plan_alert(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            index_file = tmp / "index.html"
            index_file.write_text(SAMPLE_INDEX_HTML, encoding="utf-8")
            gh_out = tmp / "gh_out.txt"
            code = postgresql_watch.main(
                ["check", "--pin", str(PIN_PATH), "--index-file", str(index_file), "--github-output", str(gh_out)]
            )
            self.assertEqual(code, 0)
            out_text = gh_out.read_text(encoding="utf-8")
            self.assertIn("latest_version=17.13\n", out_text)
            self.assertIn("update_available=true\n", out_text)

            existing_file = tmp / "issues.json"
            existing_file.write_text("[]", encoding="utf-8")
            plan_file = tmp / "plan.json"
            plan_code = postgresql_watch.main(
                [
                    "plan-alert",
                    "--pin",
                    str(PIN_PATH),
                    "--latest",
                    "17.13",
                    "--source-sha256",
                    "d" * 64,
                    "--existing-issues-json",
                    str(existing_file),
                    "--output-json",
                    str(plan_file),
                ]
            )
            self.assertEqual(plan_code, 0)
            plan = json.loads(plan_file.read_text(encoding="utf-8"))
            self.assertEqual(plan["action"], "create")


if __name__ == "__main__":
    unittest.main()
