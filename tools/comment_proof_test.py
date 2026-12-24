"""Tests of tools/comment_proof.py: the comparison rules, on Python and synthetic scans.

The Go and TypeScript scanners need their toolchains: they are exercised by the proof run on each
cleanup pull request, not here.
"""

from __future__ import annotations

import contextlib
import io
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import comment_proof  # noqa: E402


def python_problems(before: str, after: str) -> list[str]:
    path = "tools/sample.py"
    return comment_proof.compare_scans("python", path, comment_proof.scan_python(before),
                                       comment_proof.scan_python(after))


class PythonProofTests(unittest.TestCase):
    def test_removing_a_prose_comment_keeps_the_code(self):
        self.assertEqual(python_problems("x = 1  # note\n", "x = 1\n"), [])

    def test_removing_a_whole_comment_line_keeps_the_code(self):
        self.assertEqual(python_problems("a = 1\n# note\nb = 2\n", "a = 1\nb = 2\n"), [])

    def test_a_changed_token_is_reported(self):
        problems = python_problems("x = 1  # note\n", "x = 2\n")
        self.assertEqual(len(problems), 1)
        self.assertIn("code tokens change", problems[0])

    def test_a_removed_directive_is_reported(self):
        problems = python_problems("# type: ignore\nx = 1\n", "x = 1\n")
        self.assertEqual(len(problems), 1)
        self.assertIn("kept comment lines differ", problems[0])

    def test_a_directive_that_loses_its_blank_line_gap_is_reported(self):
        problems = python_problems("# type: ignore\n\nx = 1\n", "# type: ignore\nx = 1\n")
        self.assertEqual(len(problems), 1)
        self.assertIn("kept comment lines differ", problems[0])

    def test_a_directive_kept_with_its_blank_line_passes(self):
        self.assertEqual(python_problems("# type: ignore\n\nx = 1\n",
                                         "# type: ignore\n\nx = 1  # prose\n"), [])


class SyntheticProofTests(unittest.TestCase):
    """Scans built by hand: what a JavaScript or Go helper would return."""

    def scan(self, tokens, comments):
        return comment_proof.Scan(tokens, comments)

    def test_jsdoc_sentence_may_go_its_type_line_may_not(self):
        before = self.scan([("id", "x", False)], [
            ("/**\n * Explains the function.\n * @returns {number} the count\n */", 0, False)])
        after = self.scan([("id", "x", False)], [
            ("/**\n * @returns {number}\n */", 0, False)])
        self.assertEqual(comment_proof.compare_scans("js", "web/js/a.js", before, after), [])
        changed = self.scan([("id", "x", False)], [
            ("/**\n * @returns {string}\n */", 0, False)])
        self.assertEqual(len(comment_proof.compare_scans("js", "web/js/a.js", before, changed)), 1)

    def test_a_param_description_may_go_its_name_may_not(self):
        before = self.scan([], [("/** @param {string} name - the display name */", 0, False)])
        after = self.scan([], [("/** @param {string} name */", 0, False)])
        self.assertEqual(comment_proof.compare_scans("js", "web/js/a.js", before, after), [])
        renamed = self.scan([], [("/** @param {string} label */", 0, False)])
        self.assertEqual(len(comment_proof.compare_scans("js", "web/js/a.js", before, renamed)), 1)

    def test_ts_check_directive_must_stay_on_its_token(self):
        before = self.scan([], [("// @ts-check", 0, False)])
        moved = self.scan([], [("// @ts-check", 1, False)])
        self.assertEqual(len(comment_proof.compare_scans("js", "web/js/a.js", before, moved)), 1)

    def test_go_build_directive_keeps_its_blank_line(self):
        before = self.scan([], [("//go:build linux", 0, True)])
        after = self.scan([], [("//go:build linux", 0, False)])
        self.assertEqual(len(comment_proof.compare_scans("go", "a/b.go", before, after)), 1)

    def test_line_break_tokens_are_compared(self):
        before = self.scan([("return", "return", False), ("x", "x", True)], [])
        after = self.scan([("return", "return", False), ("x", "x", False)], [])
        self.assertEqual(len(comment_proof.compare_scans("js", "web/js/a.js", before, after)), 1)

    def test_block_comment_gap_is_not_compared(self):
        before = self.scan([], [("/*! licence */", 0, True)])
        after = self.scan([], [("/*! licence */", 0, False)])
        self.assertEqual(comment_proof.compare_scans("css", "web/css/a.css", before, after), [])


class CssProofTests(unittest.TestCase):
    def test_comment_between_declarations_keeps_the_chunks(self):
        before = comment_proof.scan_css("a { color: red; } /* note */\n")
        after = comment_proof.scan_css("a { color: red; }\n")
        self.assertEqual(comment_proof.compare_scans("css", "web/css/a.css", before, after), [])


class ChangedFilesTests(unittest.TestCase):
    """A real git repository in a temporary folder, with the proof pointed at it."""

    def setUp(self):
        self.folder = tempfile.TemporaryDirectory()
        self.addCleanup(self.folder.cleanup)
        self.root = Path(self.folder.name)
        self.git("init", "-q")
        self.write("a.py", "x = 1  # note\n")
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "base")
        patcher = mock.patch.object(comment_proof, "ROOT", self.root)
        patcher.start()
        self.addCleanup(patcher.stop)

    def git(self, *args):
        return subprocess.run(["git", "-C", str(self.root), "-c", "user.name=test",
                               "-c", "user.email=test@example.invalid", *args],
                              check=True, capture_output=True, text=True).stdout

    def write(self, path, text):
        (self.root / path).write_text(text, encoding="utf-8")

    def proof(self):
        with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            return comment_proof.check("HEAD")

    def test_a_modified_code_file_is_compared(self):
        self.write("a.py", "x = 1\n")
        self.git("add", "-A")
        self.assertEqual(self.proof(), 0)

    def test_a_renamed_and_changed_file_is_not_a_rename(self):
        self.git("mv", "a.py", "b.py")
        self.write("b.py", "x = 2\n")
        self.git("add", "-A")
        self.assertEqual(comment_proof.changed_files("HEAD"), [("D", "a.py"), ("A", "b.py")])
        self.assertEqual(self.proof(), 1)

    def test_an_added_code_file_fails(self):
        self.write("new.py", "y = 1\n")
        self.git("add", "-A")
        self.assertEqual(self.proof(), 1)

    def test_a_deleted_code_file_fails(self):
        self.git("rm", "-q", "a.py")
        self.assertEqual(self.proof(), 1)

    def test_a_renamed_file_without_change_fails(self):
        self.git("mv", "a.py", "b.py")
        self.git("add", "-A")
        self.assertEqual(self.proof(), 1)

    def test_a_non_code_change_is_not_a_code_change(self):
        self.write("notes.md", "text\n")
        self.git("add", "-A")
        self.assertEqual(comment_proof.changed_files("HEAD"), [])
        self.assertEqual(self.proof(), 0)


if __name__ == "__main__":
    unittest.main()
