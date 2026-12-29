import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import screens_typecheck as st  # noqa: E402


class ScreensTypecheckTest(unittest.TestCase):
    def test_ceiling_comments_are_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            js_dir = Path(tmp)
            (js_dir / "app.ts").write_text("// ok\n", encoding="utf-8")
            (js_dir / "shell").mkdir()
            (js_dir / "shell" / "screens.ts").write_text("// typecheck-ceiling: 4\n", encoding="utf-8")
            (js_dir / "shell" / "screens-pure.ts").write_text("// typecheck-ceiling: 0\n", encoding="utf-8")
            with mock.patch.object(st, "JS_DIR", js_dir):
                self.assertEqual(st.all_modules(), ["app.ts", "shell/screens-pure.ts", "shell/screens.ts"])
                problems = st.check_no_ceilings()
                self.assertEqual(len(problems), 2)
                self.assertIn("shell/screens-pure.ts", problems[0])
                self.assertIn("shell/screens.ts", problems[1])

    def test_error_line_and_count_errors_support_nested_subpaths(self):
        m = st.ERROR_LINE.match("web/js/shell/screens.ts(12,3): error TS2345: Argument of type")
        self.assertIsNotNone(m)
        self.assertEqual(m.group(1), "web/js/shell/screens.ts")

        done = mock.Mock(
            returncode=2,
            stderr="",
            stdout="web/js/a.ts(1,1): error TS1294: erasable only\n"
                   "web/js/a-pure.ts(1,1): error TS2322: no\n",
        )
        with mock.patch.object(st.shutil, "which", return_value="/usr/bin/npx"), \
                mock.patch.object(st.subprocess, "run", return_value=done):
            self.assertEqual(st.count_errors(), {"a.ts": 1})
            self.assertEqual(st.count_errors(pure_only=True), {"a-pure.ts": 1})
        self.assertEqual(st.format_errors({"a.ts": 1, "b.ts": 0}), ["a.ts: 1 errors"])

    def test_nonzero_tsc_without_web_js_errors_raises_system_exit(self):
        done = mock.Mock(
            returncode=2,
            stderr="",
            stdout="tests/front/types/pure-globals.d.ts(1,1): error TS2300: Duplicate identifier\n",
        )
        with mock.patch.object(st.shutil, "which", return_value="/usr/bin/npx"), \
                mock.patch.object(st.subprocess, "run", return_value=done):
            with self.assertRaises(SystemExit):
                st.count_errors("tests/front/tsconfig.check.json", pure_only=True)


class NpxResolutionTest(unittest.TestCase):
    def argv_of_tsc(self, found):
        done = mock.Mock(returncode=0, stdout="", stderr="")
        with mock.patch.object(st.shutil, "which", return_value=found), \
                mock.patch.object(st.subprocess, "run", return_value=done) as run:
            st.count_errors()
        return run.call_args.args[0]

    def test_accepts_rc1_without_strict_flags(self):
        done = mock.Mock(
            returncode=1,
            stdout="web/js/app.ts(1,1): error TS2345: Argument of type\n",
            stderr="",
        )
        with mock.patch.object(st.shutil, "which", return_value="/usr/bin/npx"), \
                mock.patch.object(st.subprocess, "run", return_value=done) as run:
            counts = st.count_errors("tests/front/tsconfig.screens.json")
        argv = run.call_args.args[0]
        self.assertNotIn("--noImplicitAny", argv)
        self.assertNotIn("--strictNullChecks", argv)
        self.assertEqual(counts, {"app.ts": 1})

    def test_npx_runs_from_its_resolved_path(self):
        self.assertEqual(self.argv_of_tsc("C:/node/npx.CMD")[0], "C:/node/npx.CMD")

    def test_unresolved_npx_keeps_its_name(self):
        self.assertEqual(self.argv_of_tsc(None)[0], "npx")


if __name__ == "__main__":
    unittest.main()
