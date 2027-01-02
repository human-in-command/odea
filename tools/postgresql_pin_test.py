#!/usr/bin/env python3
"""Unit tests for tools/postgresql_pin.py."""

from __future__ import annotations

import copy
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import postgresql_pin  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
PIN_PATH = ROOT / "deploy" / "postgresql-pin.json"


def _sample_digest(seed: str) -> str:
    return (seed * 64)[:64]


def _sample_published_pin() -> dict:
    pin = json.loads(PIN_PATH.read_text(encoding="utf-8"))
    for idx, target in enumerate(postgresql_pin.TARGETS):
        pin["targets"][target]["sha256"] = _sample_digest(f"{idx:x}")
    return pin


class PostgresqlPinTest(unittest.TestCase):
    def test_repo_pin_file_is_valid_published(self) -> None:
        data = json.loads(PIN_PATH.read_text(encoding="utf-8"))
        validated = postgresql_pin.validate_pin(data, require_published=True)
        self.assertEqual(validated["version"], "17.12")
        self.assertEqual(validated["release_tag"], "postgresql-17.12-1")
        self.assertEqual(set(validated["targets"].keys()), set(postgresql_pin.TARGETS))

    def test_require_published_rejects_empty_target_sha256(self) -> None:
        data = json.loads(PIN_PATH.read_text(encoding="utf-8"))
        data["targets"]["linux-amd64"]["sha256"] = ""
        validated = postgresql_pin.validate_pin(data, require_published=False)
        self.assertEqual(validated["targets"]["linux-amd64"]["sha256"], "")
        with self.assertRaises(postgresql_pin.PinError) as ctx:
            postgresql_pin.validate_pin(data, require_published=True)
        self.assertIn("is empty", str(ctx.exception))

    def test_require_published_accepts_populated_pin(self) -> None:
        pin = _sample_published_pin()
        validated = postgresql_pin.validate_pin(pin, require_published=True)
        self.assertEqual(validated["version"], "17.12")

    def test_rejects_wrong_major_version_or_mismatched_tag(self) -> None:
        bad_ver = _sample_published_pin()
        bad_ver["version"] = "16.8"
        with self.assertRaises(postgresql_pin.PinError):
            postgresql_pin.validate_pin(bad_ver)

        bad_tag = _sample_published_pin()
        bad_tag["release_tag"] = "postgresql-17.11-1"
        with self.assertRaises(postgresql_pin.PinError):
            postgresql_pin.validate_pin(bad_tag)

    def test_rejects_boolean_format(self) -> None:
        bad_fmt = _sample_published_pin()
        bad_fmt["format"] = True
        with self.assertRaises(postgresql_pin.PinError):
            postgresql_pin.validate_pin(bad_fmt)

    def test_rejects_non_official_source_url_and_bad_sha(self) -> None:
        bad_url = _sample_published_pin()
        bad_url["source"]["url"] = "https://example.invalid/postgresql-17.12.tar.bz2"
        with self.assertRaises(postgresql_pin.PinError):
            postgresql_pin.validate_pin(bad_url)

        bad_sha = _sample_published_pin()
        bad_sha["targets"]["linux-amd64"]["sha256"] = "not-a-sha"
        with self.assertRaises(postgresql_pin.PinError):
            postgresql_pin.validate_pin(bad_sha)

    def test_rejects_missing_target_or_wrong_archive_name(self) -> None:
        missing = _sample_published_pin()
        del missing["targets"]["windows-arm64"]
        with self.assertRaises(postgresql_pin.PinError):
            postgresql_pin.validate_pin(missing)

        wrong_ext = _sample_published_pin()
        wrong_ext["targets"]["windows-amd64"]["archive"] = "odea-pg-17.12-windows-amd64.tar.gz"
        with self.assertRaises(postgresql_pin.PinError):
            postgresql_pin.validate_pin(wrong_ext)

    def test_apply_manifest_to_pin_populates_all_six_targets(self) -> None:
        pin = json.loads(PIN_PATH.read_text(encoding="utf-8"))
        manifest = {
            "kind": "postgresql",
            "release_tag": pin["release_tag"],
            "postgresql": {
                "version": pin["version"],
                "source_sha256": pin["source"]["sha256"],
            },
            "artifacts": {
                target: {
                    "filename": postgresql_pin.archive_name_for(pin["version"], target),
                    "sha256": _sample_digest(chr(ord("a") + idx)),
                    "size": 1000 + idx,
                }
                for idx, target in enumerate(postgresql_pin.TARGETS)
            },
        }
        updated = postgresql_pin.apply_manifest_to_pin(pin, manifest)
        self.assertEqual(updated["targets"]["linux-amd64"]["sha256"], _sample_digest("a"))
        self.assertEqual(updated["targets"]["windows-arm64"]["sha256"], _sample_digest("f"))

        bad_manifest = copy.deepcopy(manifest)
        bad_manifest["release_tag"] = "postgresql-17.12-2"
        with self.assertRaises(postgresql_pin.PinError):
            postgresql_pin.apply_manifest_to_pin(pin, bad_manifest)

    def test_github_outputs_and_cli(self) -> None:
        pin = json.loads(PIN_PATH.read_text(encoding="utf-8"))
        outputs = postgresql_pin.github_outputs_for_pin(pin)
        self.assertEqual(outputs["pg_version"], "17.12")
        self.assertEqual(outputs["release_tag"], "postgresql-17.12-1")
        self.assertEqual(outputs["zlib_version"], "1.4")
        self.assertEqual(outputs["winflexbison_version"], "2.5.24")

        with tempfile.TemporaryDirectory() as tmpdir:
            out_file = Path(tmpdir) / "github_output.txt"
            code = postgresql_pin.main(
                ["github-outputs", str(PIN_PATH), "--expect-tag", "postgresql-17.12-1", "--output-file", str(out_file)]
            )
            self.assertEqual(code, 0)
            content = out_file.read_text(encoding="utf-8")
            self.assertIn("pg_version=17.12\n", content)
            self.assertIn("release_tag=postgresql-17.12-1\n", content)

            bad_code = postgresql_pin.main(
                ["validate", str(PIN_PATH), "--expect-tag", "postgresql-17.12-9"]
            )
            self.assertEqual(bad_code, 1)


if __name__ == "__main__":
    unittest.main()
