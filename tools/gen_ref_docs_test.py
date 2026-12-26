#!/usr/bin/env python3
"""Unit tests for tools/gen_ref_docs.py.

Run: python3 -m unittest tools/gen_ref_docs_test.py
"""
from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from tools import gen_ref_docs

ROOT = Path(__file__).resolve().parent.parent


class GenRefDocsTest(unittest.TestCase):
    def test_generated_pages_are_up_to_date(self):
        self.assertEqual(gen_ref_docs.check_all(ROOT), [])

    def test_generated_pages_have_header_notice(self):
        pages = gen_ref_docs.build_all(ROOT)
        self.assertEqual(set(pages), set(gen_ref_docs.GENERATORS))
        for name, content in pages.items():
            self.assertTrue(
                content.startswith(gen_ref_docs.HEADER_COMMENT),
                f"{name} must start with generated comment",
            )
            self.assertIn(gen_ref_docs.HEADER_NOTE, content, f"{name} must carry generated notice")

    def test_expected_entries_present(self):
        pages = gen_ref_docs.build_all(ROOT)
        self.assertIn("`odea write`", pages["commands.md"])
        self.assertIn("`claude-code`", pages["models-catalog.md"])
        self.assertIn("`claude` | `Claude` | `2.1.224`", pages["tool-versions.md"])
        self.assertIn("`--bg`", pages["design-tokens.md"])
        self.assertIn("`internal_error`", pages["errors.md"])

    def test_manual_edit_fails_check(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp_root = Path(tmp)
            ref_dir = tmp_root / "docs" / "reference"
            ref_dir.mkdir(parents=True)
            for name, content in gen_ref_docs.build_all(ROOT).items():
                (ref_dir / name).write_text(content, encoding="utf-8")

            # Copy only the source trees needed by build_all? Better: monkeypatch build_all or point ROOT.
            # Here we verify check_all fails when a file in docs/reference is edited by hand.
            orig_build = gen_ref_docs.build_all
            try:
                expected = orig_build(ROOT)
                gen_ref_docs.build_all = lambda _root=ROOT: expected
                self.assertEqual(gen_ref_docs.check_all(tmp_root), [])

                (ref_dir / "errors.md").write_text(
                    expected["errors.md"] + "\nhand edit\n", encoding="utf-8"
                )
                problems = gen_ref_docs.check_all(tmp_root)
                self.assertEqual(len(problems), 1)
                self.assertIn("out-of-date generated file: docs/reference/errors.md", problems[0])

                (ref_dir / "errors.md").unlink()
                problems = gen_ref_docs.check_all(tmp_root)
                self.assertEqual(len(problems), 1)
                self.assertIn("missing generated file: docs/reference/errors.md", problems[0])
            finally:
                gen_ref_docs.build_all = orig_build


if __name__ == "__main__":
    unittest.main()
