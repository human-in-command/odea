import json
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import screens_typecheck as st  # noqa: E402


class ParseCeilingTest(unittest.TestCase):
    def test_absent_line_is_zero(self):
        self.assertEqual(st.parse_ceiling("/*\n"), 0)
        self.assertEqual(st.parse_ceiling(""), 0)
        self.assertEqual(st.parse_ceiling("// @ts-check\n"), 0)

    def test_valid_line(self):
        self.assertEqual(st.parse_ceiling("// typecheck-ceiling: 3\n"), 3)
        self.assertEqual(st.parse_ceiling("// typecheck-ceiling: 26\r\n"), 26)

    def test_malformed_line_is_refused(self):
        for bad in ("// typecheck-ceiling:3\n", "// typecheck-ceiling: x\n",
                    "// typecheck-ceiling: 3 extra\n", "// typecheck-ceiling: -1\n"):
            with self.assertRaises(ValueError, msg=bad):
                st.parse_ceiling(bad)

    def test_nul_ceiling_is_refused(self):
        with self.assertRaises(ValueError):
            st.parse_ceiling("// typecheck-ceiling: 0\n")


class CompareTest(unittest.TestCase):
    def test_within_ceiling(self):
        self.assertEqual(st.compare({"a.js": 2}, {"a.js": 2}), [])
        self.assertEqual(st.compare({}, {}), [])

    def test_over_and_under(self):
        out = st.compare({"a.js": 3, "b.js": 1, "c.js": 1}, {"a.js": 2, "b.js": 2})
        self.assertEqual(len(out), 3)
        self.assertIn("lower the ceiling to 1", out[1])
        self.assertIn("c.js: 1 errors, ceiling 0", out[2])


class StrictCeilingsTest(unittest.TestCase):
    def test_missing_file_is_reported(self):
        with tempfile.TemporaryDirectory() as tmp:
            ceilings, problems = st.read_strict_ceilings(Path(tmp) / "missing.json")
            self.assertEqual(ceilings, {})
            self.assertEqual(len(problems), 1)
            self.assertIn("missing strict ceilings file", problems[0])

    def test_write_and_read_roundtrip_drops_zero(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "ceilings.json"
            st.write_strict_ceilings({"b.js": 3, "a-pure.js": 0, "c.js": 1}, path)
            raw = json.loads(path.read_text(encoding="utf-8"))
            self.assertEqual(list(raw.keys()), ["b.js", "c.js"])
            ceilings, problems = st.read_strict_ceilings(path)
            self.assertEqual(problems, [])
            self.assertEqual(ceilings, {"b.js": 3, "c.js": 1})

    def test_invalid_entries_are_refused_and_subpaths_accepted(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "ceilings.json"
            path.write_text(json.dumps({
                "ok.js": 2,
                "shell/screens.js": 1,
                "zero.js": 0,
                "neg.js": -1,
                "flag.js": True,
                "/abs/bad.js": 1,
                "../escape.js": 1,
                "dir\\bad.js": 1,
            }), encoding="utf-8")
            ceilings, problems = st.read_strict_ceilings(path)
            self.assertEqual(ceilings, {"ok.js": 2, "shell/screens.js": 1})
            self.assertEqual(len(problems), 6)

    def test_error_line_and_display_modules_support_nested_subpaths(self):
        m = st.ERROR_LINE.match("web/js/shell/screens.js(12,3): error TS2345: Argument of type")
        self.assertIsNotNone(m)
        self.assertEqual(m.group(1), "web/js/shell/screens.js")

        with tempfile.TemporaryDirectory() as tmp:
            js_dir = Path(tmp)
            (js_dir / "app.js").write_text("// ok\n", encoding="utf-8")
            (js_dir / "shell").mkdir()
            (js_dir / "shell" / "screens.js").write_text("// typecheck-ceiling: 4\n", encoding="utf-8")
            (js_dir / "shell" / "screens-pure.js").write_text("// @ts-check\n", encoding="utf-8")
            prev = st.JS_DIR
            try:
                st.JS_DIR = js_dir
                self.assertEqual(st.display_modules(), ["app.js", "shell/screens.js"])
                ceilings, problems = st.read_ceilings()
                self.assertEqual(problems, [])
                self.assertEqual(ceilings, {"app.js": 0, "shell/screens.js": 4})
            finally:
                st.JS_DIR = prev

    def test_typescript_modules_are_listed_and_their_errors_counted(self):
        with tempfile.TemporaryDirectory() as tmp:
            js_dir = Path(tmp)
            for name in ("a.ts", "a-pure.ts", "b.js"):
                (js_dir / name).write_text("", encoding="utf-8")
            with mock.patch.object(st, "JS_DIR", js_dir):
                self.assertEqual(st.display_modules(), ["a.ts", "b.js"])
        done = mock.Mock(returncode=2, stderr="", stdout="web/js/a.ts(1,1): error TS1294: erasable only\n"
                                                        "web/js/a-pure.ts(1,1): error TS2322: no\n")
        with mock.patch.object(st.shutil, "which", return_value="/usr/bin/npx"), \
                mock.patch.object(st.subprocess, "run", return_value=done):
            self.assertEqual(st.count_errors(), {"a.ts": 1})
            self.assertEqual(st.count_errors(pure_only=True), {"a-pure.ts": 1})
        self.assertEqual(st.compare({"a.ts": 1}, {}), ["a.ts: 1 errors, ceiling 0"])
        self.assertTrue(st.is_valid_module_key("core/a.ts"))

    def test_new_module_requires_zero_and_regression_or_unreported_drop_fails(self):
        ceilings = {"existing-pure.js": 4, "improved.js": 5}
        counts = {"existing-pure.js": 6, "improved.js": 2, "new-module.js": 1}
        out = st.compare(counts, ceilings)
        self.assertEqual(out, [
            "existing-pure.js: 6 errors, ceiling 4",
            "improved.js: 2 errors, ceiling 5 — lower the ceiling to 2",
            "new-module.js: 1 errors, ceiling 0",
        ])


class NpxResolutionTest(unittest.TestCase):
    def argv_of_tsc(self, found):
        done = mock.Mock(returncode=0, stdout="", stderr="")
        with mock.patch.object(st.shutil, "which", return_value=found), \
                mock.patch.object(st.subprocess, "run", return_value=done) as run:
            st.count_errors()
        return run.call_args.args[0]

    def test_strict_uses_dedicated_tsbuildinfo_and_accepts_rc1(self):
        done = mock.Mock(
            returncode=1,
            stdout="web/js/app.js(1,1): error TS2345: Argument of type\n",
            stderr="",
        )
        with mock.patch.object(st.shutil, "which", return_value="/usr/bin/npx"), \
                mock.patch.object(st.subprocess, "run", return_value=done) as run:
            counts = st.count_errors("tests/front/tsconfig.screens.json", strict=True)
        argv = run.call_args.args[0]
        self.assertIn("--tsBuildInfoFile", argv)
        idx = argv.index("--tsBuildInfoFile")
        self.assertEqual(argv[idx + 1], "tests/front/tsconfig.screens.strict.tsbuildinfo")
        self.assertEqual(counts, {"app.js": 1})

    def test_npx_runs_from_its_resolved_path(self):
        self.assertEqual(self.argv_of_tsc("C:/node/npx.CMD")[0], "C:/node/npx.CMD")

    def test_unresolved_npx_keeps_its_name(self):
        self.assertEqual(self.argv_of_tsc(None)[0], "npx")


if __name__ == "__main__":
    unittest.main()
