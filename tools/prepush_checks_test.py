import re
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import prepush_checks as pc  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
HEAD = "a" * 40
OTHER = "b" * 40
ZERO = "0" * 40


def names(changed):
    return [c.name for c in pc.select_checks(changed)]


class SelectionTest(unittest.TestCase):
    def test_nothing_changed_runs_nothing(self):
        self.assertEqual(pc.select_checks([]), [])

    def test_docs_only_runs_the_tool_name_guard(self):
        self.assertEqual(names(["AGENT_GUIDES/testing.md"]), ["tool name guard"])

    def test_code_change_runs_the_comment_ceilings(self):
        self.assertEqual(names(["tools/comment_guard.py"]), ["tool name guard", "comment ceilings"])

    def test_one_go_module(self):
        self.assertEqual(names(["connector/cmd/x.go"]), [
            "tool name guard", "comment ceilings", "Go architecture and file length",
            "golangci-lint (connector)"])

    def test_shared_and_lint_config_lint_every_module(self):
        for path in ("shared/x.go", ".golangci.yml", "go.work"):
            self.assertEqual([n for n in names([path]) if n.startswith("golangci")],
                             [f"golangci-lint ({m})" for m in pc.GO_MODULES], path)

    def test_screens(self):
        for path in ("web/js/a.js", "web/js/a.ts", "web/guest/a.ts", "tests/front/a.test.mjs"):
            self.assertEqual(names([path]), [
                "tool name guard", "comment ceilings", "screen architecture and file length",
                "pure module typing", "screen typing"], path)


class OneSourceTest(unittest.TestCase):
    """The hook runs command lines of ci.yml: one that leaves ci.yml fails here."""

    def test_every_command_is_in_ci(self):
        ci = (ROOT / ".github/workflows/ci.yml").read_text(encoding="utf-8")
        every = pc.select_checks(["server/a.go", "shared/a.go", "web/a.js"])
        for check in every:
            if check is pc.SCREEN_GATE:  # CI runs the file within the whole front suite
                self.assertIn("node --test 'tests/front/**/*.test.*'", ci)
                self.assertTrue((ROOT / check.command.split()[-1]).is_file())
                continue
            self.assertIn(check.command.replace("{base}", '"$BASE_REV"'), ci, check.name)

    def test_lint_runs_in_each_module_ci_lints(self):
        ci = (ROOT / ".github/workflows/ci.yml").read_text(encoding="utf-8")
        for module in pc.GO_MODULES:
            self.assertIn(f"working-directory: {module}\n        run: golangci-lint run", ci)

    def test_area_filter_exact_paths_exist(self):
        ci = (ROOT / ".github/workflows/ci.yml").read_text(encoding="utf-8")
        exact_paths = set()
        for group in re.findall(r"match '\^\(([^']+)\)'", ci):
            for alt in re.split(r"\|(?![^()]*\))", group):
                if not alt.endswith("$"):
                    continue
                candidate = alt[:-1].replace(r"\.", ".")
                if any(ch in candidate for ch in "*?+[]{}^\\"):
                    continue
                m = re.fullmatch(r"([^()]*)\(([^()]+)\)([^()]*)", candidate)
                if m:
                    for opt in m.group(2).split("|"):
                        exact_paths.add(f"{m.group(1)}{opt}{m.group(3)}")
                elif "(" not in candidate and ")" not in candidate:
                    exact_paths.add(candidate)
        self.assertTrue(exact_paths, "no exact file paths extracted from ci.yml area filters")
        for path in sorted(exact_paths):
            self.assertTrue((ROOT / path).is_file(), path)


class PushedCommitTest(unittest.TestCase):
    def test_refs_without_deletions(self):
        text = f"refs/heads/x {HEAD} refs/heads/x {ZERO}\n(delete) {ZERO} refs/heads/y {OTHER}\n\n"
        self.assertEqual(pc.parse_refs(text), [HEAD])

    def test_clean_head_is_checked(self):
        self.assertEqual(pc.skip_reason([OTHER, HEAD], HEAD, False), "")

    def test_another_commit_or_a_dirty_folder_is_not(self):
        self.assertIn("not the HEAD", pc.skip_reason([OTHER], HEAD, False))
        self.assertIn("uncommitted", pc.skip_reason([HEAD], HEAD, True))


def fake_git(status="", base="base000", changed="tools/x.py"):
    def git(_root, *args):
        if args[0] == "status":
            return status
        if args[0] == "rev-parse":
            return HEAD if args[1] == "HEAD" else args[1].removesuffix("^{commit}")
        if args[0] == "merge-base":
            return base
        return changed if args[0] == "diff" else ""
    return git


class RunTest(unittest.TestCase):
    def run_with(self, pushed, **repo):
        said, ran = [], []

        def execute(argv, cwd):
            ran.append(argv)
            return 0, ""

        code = pc.run(".", "origin", pushed, said.append, git=fake_git(**repo), execute=execute)
        return code, said, ran

    def test_skipped_push_says_one_line_and_runs_nothing(self):
        for pushed, repo in (([OTHER], {}), ([HEAD], {"status": "?? new.go"})):
            code, said, ran = self.run_with(pushed, **repo)
            self.assertEqual((code, len(said), ran), (0, 1, []), said)

    def test_deletion_only_push_is_silent(self):
        self.assertEqual(self.run_with([]), (0, [], []))

    def test_pushed_head_is_checked(self):
        code, _, ran = self.run_with([HEAD])
        self.assertEqual((code, len(ran)), (0, 2))  # the tool name guard and the comment ceilings

    def test_by_hand_checks_a_dirty_folder(self):
        _, _, ran = self.run_with(None, status=" M web/x.js")
        self.assertEqual(len(ran), 2)  # the tool name guard and the comment ceilings

    def test_no_main_to_compare_with(self):
        code, said, ran = self.run_with([HEAD], base=None)
        self.assertEqual((code, len(said), ran), (0, 1, []))

    def test_compares_with_main_of_the_pushed_remote_first(self):
        self.assertEqual(pc.base_candidates("fork")[0], "refs/remotes/fork/main")
        self.assertEqual(pc.base_candidates(None)[0], "refs/remotes/origin/main")


class MainTest(unittest.TestCase):
    def call(self, argv):
        with mock.patch.object(pc, "git", return_value="root"), \
                mock.patch.object(pc, "run", return_value=0) as run, \
                mock.patch.object(pc.sys, "stdin") as stdin, \
                mock.patch.object(pc.sys, "stderr"):
            stdin.read.return_value = f"r {HEAD} r {ZERO}\n"
            pc.main(argv)
        return run.call_args.args[1:3]

    def test_by_hand_reads_no_refs(self):
        self.assertEqual(self.call([]), (None, None))

    def test_from_the_hook_reads_them(self):
        self.assertEqual(self.call(["origin", "url"]), ("origin", [HEAD]))


class RunChecksTest(unittest.TestCase):
    CHECK = pc.Check("lint", "lint --from={base} ./...", "server", "fix the line")

    def run_checks(self, checks, code=0, output="", found=True):
        said, ran = [], []

        def execute(argv, cwd):
            ran.append((argv, cwd))
            return code, output

        result = pc.run_checks(checks, "abc", execute, said.append,
                               which=lambda name: f"/bin/{name}" if found else None, clock=lambda: 0.0)
        return result, said, ran

    def test_success(self):
        code, _, ran = self.run_checks([self.CHECK])
        self.assertEqual((code, ran), (0, [(["/bin/lint", "--from=abc", "./..."], "server")]))

    def test_refusal_names_the_file_the_rule_and_what_to_do(self):
        code, said, _ = self.run_checks([self.CHECK], code=1, output="a.go:3: too long (funlen)\n")
        text = "\n".join(said)
        self.assertEqual(code, 1)
        self.assertIn("a.go:3: too long (funlen)", text)
        self.assertIn("lint: what to do: fix the line.", text)

    def test_missing_tool_says_one_line_and_passes(self):
        code, said, ran = self.run_checks([self.CHECK], found=False)
        self.assertEqual((code, len(said), ran), (0, 1, []))
        self.assertIn("lint is not available", said[0])

    def test_failing_probe_is_a_missing_tool_and_runs_once(self):
        probed = [pc.PURE_TYPES, pc.SCREEN_TYPES]
        code, said, ran = self.run_checks(probed, code=1)
        self.assertEqual((code, len(said), len(ran)), (0, 2, 1))

    def test_every_check_runs_and_reports_in_order(self):
        checks = [pc.TOOL_NAMES, pc.lint_check("server"), pc.lint_check("shared")]
        code, said, ran = self.run_checks(checks)
        self.assertEqual((code, len(ran)), (0, 3))
        self.assertEqual([line.split(" ok ")[0] for line in said],
                         [f"shape checks: {c.name}" for c in checks])
        self.assertEqual([cwd for argv, cwd in ran if argv[0] == "/bin/golangci-lint"], ["server", "shared"])

    def test_python3_is_the_running_interpreter(self):
        self.assertEqual(pc.resolve("python3 a.py", which=lambda _: None), [sys.executable, "a.py"])


class EnvironmentTest(unittest.TestCase):
    def test_hook_git_variables_do_not_reach_the_tools(self):
        done = mock.Mock(returncode=0, stdout="")
        with mock.patch.object(pc.subprocess, "run", return_value=done) as run:
            pc.execute_in("root", {"GIT_DIR": "x", "PATH": "p"})(["t"], ".")
        self.assertEqual(run.call_args.kwargs["env"], {"PATH": "p", "GOMAXPROCS": "2"})

    def test_gomaxprocs_is_overridable(self):
        done = mock.Mock(returncode=0, stdout="")
        with mock.patch.object(pc.subprocess, "run", return_value=done) as run:
            pc.execute_in("root", {"PATH": "p", "GOMAXPROCS": "4"})(["t"], ".")
        self.assertEqual(run.call_args.kwargs["env"], {"PATH": "p", "GOMAXPROCS": "4"})


class HookTest(unittest.TestCase):
    HOOK = (ROOT / ".githooks/pre-push").read_text(encoding="utf-8")

    def test_a_branch_without_the_script_still_pushes(self):
        guard = 'if [ -f "$ROOT/tools/prepush_checks.py" ]; then'
        self.assertIn(guard, self.HOOK)
        self.assertLess(self.HOOK.index(guard), self.HOOK.index('"$PY" "$ROOT/tools/prepush_checks.py"'))

    def test_leak_gate_runs_first_whatever_the_folder_holds(self):
        leak = self.HOOK.index('"$PY" "$ROOT/tools/leak_gate.py" pre-push "$@"')
        self.assertLess(leak, self.HOOK.index("prepush_checks.py\" ]"))


if __name__ == "__main__":
    unittest.main()
