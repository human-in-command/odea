#!/usr/bin/env python3
"""Unit tests for tools/ci_reuse.py."""

from __future__ import annotations

import contextlib
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import ci_reuse  # noqa: E402

SHA = "a" * 40
OTHER_SHA = "b" * 40
GREEN = {
    "id": 4242,
    "name": "CI",
    "path": ".github/workflows/ci.yml",
    "event": "merge_group",
    "head_sha": SHA,
    "status": "completed",
    "conclusion": "success",
}
DOCS = ["docs/reference/architecture.md"]


def answer(*runs: object) -> str:
    """The shape of GET repos/{repo}/actions/runs: the runs sit under `workflow_runs`."""
    return json.dumps({"total_count": len(runs), "workflow_runs": list(runs)})


def run(**changes: object) -> dict:
    entry = dict(GREEN)
    entry.update(changes)
    return entry


class DecideTests(unittest.TestCase):
    def test_green_merge_queue_run_of_the_same_commit_is_reused(self) -> None:
        mode, reason = ci_reuse.decide("push", SHA, DOCS, answer(GREEN))
        self.assertEqual(mode, ci_reuse.REUSE)
        self.assertIn("4242", reason)

    def test_answer_shape_of_the_real_api_is_read(self) -> None:
        # Trimmed from `gh api repos/<repo>/actions/runs?event=merge_group&head_sha=<sha>` on main:
        # the `No Bypass` run is skipped, the `CI` run succeeded.
        real = json.dumps({
            "total_count": 2,
            "workflow_runs": [
                {"id": 51124643231, "name": "No Bypass", "path": ".github/workflows/no-bypass.yml",
                 "event": "merge_group", "head_sha": SHA, "status": "completed", "conclusion": "skipped"},
                {"id": 51124643221, "name": "CI", "path": ".github/workflows/ci.yml",
                 "event": "merge_group", "head_sha": SHA, "status": "completed", "conclusion": "success"},
            ],
        })
        mode, reason = ci_reuse.decide("push", SHA, DOCS, real)
        self.assertEqual(mode, ci_reuse.REUSE)
        self.assertIn("51124643221", reason)

    def test_already_green_commit_with_server_changes_is_still_reused(self) -> None:
        mode, _ = ci_reuse.decide("push", SHA, ["server/internal/app/x.go"], answer(GREEN))
        self.assertEqual(mode, ci_reuse.REUSE)

    def test_api_error_runs_every_job(self) -> None:
        for text in (None, "", "   \n"):
            with self.subTest(text=text):
                self.assertEqual(ci_reuse.decide("push", SHA, DOCS, text)[0], ci_reuse.ALL)

    def test_answer_that_is_not_json_runs_every_job(self) -> None:
        self.assertEqual(ci_reuse.decide("push", SHA, DOCS, "<html>502</html>")[0], ci_reuse.ALL)

    def test_unexpected_answer_shapes_run_every_job(self) -> None:
        shapes = (
            json.dumps([GREEN]),
            json.dumps({"runs": [GREEN]}),
            json.dumps({"workflow_runs": "none"}),
            json.dumps({"message": "Not Found"}),
            json.dumps({"workflow_runs": [GREEN, "garbage"]}),
            json.dumps({"workflow_runs": [None]}),
        )
        for text in shapes:
            with self.subTest(text=text):
                self.assertEqual(ci_reuse.decide("push", SHA, DOCS, text)[0], ci_reuse.ALL)

    def test_empty_answer_without_run_runs_every_job(self) -> None:
        mode, reason = ci_reuse.decide("push", SHA, DOCS, answer())
        self.assertEqual(mode, ci_reuse.ALL)
        self.assertIn("no green merge queue run", reason)

    def test_go_sum_changed_runs_every_job_even_when_green(self) -> None:
        for path in ("go.work.sum", "server/go.sum", "connector/go.sum", "shared/go.sum", "go.sum"):
            with self.subTest(path=path):
                mode, _ = ci_reuse.decide("push", SHA, ["web/js/app.js", path], answer(GREEN))
                self.assertEqual(mode, ci_reuse.ALL)

    def test_workflow_file_changed_runs_every_job_even_when_green(self) -> None:
        for path in (".github/workflows/ci.yml", ".github/workflows/release.yml"):
            with self.subTest(path=path):
                mode, _ = ci_reuse.decide("push", SHA, DOCS + [path], answer(GREEN))
                self.assertEqual(mode, ci_reuse.ALL)

    def test_names_that_only_look_like_checksums_do_not_force_a_full_run(self) -> None:
        mode, _ = ci_reuse.decide("push", SHA, ["server/mygo.sum", "docs/go.sum.md", "x/notgo.work.sum"],
                                  answer(GREEN))
        self.assertEqual(mode, ci_reuse.REUSE)

    def test_run_not_green_runs_every_job(self) -> None:
        for changes in ({"conclusion": "failure"}, {"conclusion": None}, {"status": "in_progress"},
                        {"conclusion": "cancelled"}):
            with self.subTest(changes=changes):
                self.assertEqual(ci_reuse.decide("push", SHA, DOCS, answer(run(**changes)))[0], ci_reuse.ALL)

    def test_run_of_another_commit_runs_every_job(self) -> None:
        self.assertEqual(ci_reuse.decide("push", SHA, DOCS, answer(run(head_sha=OTHER_SHA)))[0], ci_reuse.ALL)

    def test_run_of_another_event_or_workflow_runs_every_job(self) -> None:
        for changes in ({"event": "push"}, {"event": "pull_request"}, {"name": "Release"},
                        {"path": ".github/workflows/release.yml"}):
            with self.subTest(changes=changes):
                self.assertEqual(ci_reuse.decide("push", SHA, DOCS, answer(run(**changes)))[0], ci_reuse.ALL)

    def test_green_run_found_among_other_runs_is_reused(self) -> None:
        other = run(conclusion="failure", id=1)
        mode, _ = ci_reuse.decide("push", SHA, DOCS, answer(other, run(head_sha=OTHER_SHA), GREEN))
        self.assertEqual(mode, ci_reuse.REUSE)

    def test_no_changed_file_or_no_sha_runs_every_job(self) -> None:
        self.assertEqual(ci_reuse.decide("push", SHA, [""], answer(GREEN))[0], ci_reuse.ALL)
        self.assertEqual(ci_reuse.decide("push", "", DOCS, answer(GREEN))[0], ci_reuse.ALL)

    def test_other_events_keep_the_path_filters(self) -> None:
        for event in ("pull_request", "merge_group", "workflow_dispatch"):
            with self.subTest(event=event):
                self.assertEqual(ci_reuse.decide(event, SHA, DOCS, "garbage")[0], ci_reuse.NORMAL)


class MainTests(unittest.TestCase):
    def run_main(self, argv: list[str], stdin: str = "") -> tuple[int, str]:
        out = io.StringIO()
        with mock.patch("sys.stdin", io.StringIO(stdin)), contextlib.redirect_stdout(out), \
                contextlib.redirect_stderr(io.StringIO()):
            code = ci_reuse.main(argv)
        return code, out.getvalue()

    def test_cli_prints_reuse_for_a_green_run_read_from_file(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            runs = Path(tmp) / "runs.json"
            runs.write_text(answer(GREEN), encoding="utf-8")
            code, out = self.run_main(["decide", "--event", "push", "--sha", SHA, "--runs-file", str(runs)],
                                      stdin="docs/x.md\n")
        self.assertEqual((code, out), (0, "reuse\n"))

    def test_cli_prints_all_when_the_file_is_missing(self) -> None:
        code, out = self.run_main(["decide", "--event", "push", "--sha", SHA, "--runs-file", "/no/such/file.json"],
                                  stdin="docs/x.md\n")
        self.assertEqual((code, out), (0, "all\n"))

    def test_cli_prints_normal_for_a_pull_request_without_reading_input(self) -> None:
        code, out = self.run_main(["decide", "--event", "pull_request", "--sha", SHA])
        self.assertEqual((code, out), (0, "normal\n"))


if __name__ == "__main__":
    unittest.main()
