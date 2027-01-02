#!/usr/bin/env python3
"""Unit tests for tools/deadcode_test_only.py."""

from __future__ import annotations

import contextlib
import io
import json
from pathlib import Path
import stat
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import deadcode_test_only


class ParseAndIntersectionTests(unittest.TestCase):
    def test_parse_empty_and_null_outputs(self) -> None:
        self.assertEqual(deadcode_test_only.parse_deadcode_json(""), (set(), {}))
        self.assertEqual(deadcode_test_only.parse_deadcode_json("  null \n"), (set(), {}))
        self.assertEqual(deadcode_test_only.parse_deadcode_json("[]"), (set(), {}))

    def test_parse_deadcode_json_extracts_entries_and_positions(self) -> None:
        payload = json.dumps(
            [
                {
                    "Name": "domain",
                    "Path": "odea/server/internal/domain",
                    "Funcs": [
                        {
                            "Name": "LegacyHelper",
                            "Position": {"File": "internal/domain/legacy.go", "Line": 12, "Col": 6},
                            "Generated": False,
                            "Marker": False,
                        }
                    ],
                }
            ]
        )
        entries, positions = deadcode_test_only.parse_deadcode_json(payload)
        entry = deadcode_test_only.Entry("odea/server/internal/domain", "LegacyHelper")
        self.assertEqual(entries, {entry})
        self.assertEqual(
            positions[entry],
            deadcode_test_only.Position("internal/domain/legacy.go", 12, 6),
        )

    def test_intersects_three_oses_per_module(self) -> None:
        e_all = deadcode_test_only.Entry("odea/server/internal/a", "AllOS")
        e_unix = deadcode_test_only.Entry("odea/server/internal/a", "UnixOnly")
        e_conn = deadcode_test_only.Entry("odea/connector/internal/b", "ConnAllOS")
        e_mac = deadcode_test_only.Entry("odea/connector/internal/b", "DarwinOnly")

        fake_data = {
            ("server", "linux"): {e_all, e_unix},
            ("server", "darwin"): {e_all, e_unix},
            ("server", "windows"): {e_all},
            ("connector", "linux"): {e_conn},
            ("connector", "darwin"): {e_conn, e_mac},
            ("connector", "windows"): {e_conn},
        }

        def fake_runner(_root: Path, mod: str, target_os: str, _bin: str):
            return fake_data[(mod, target_os)], {}

        entries, _ = deadcode_test_only.scan_repo(Path("."), "deadcode", runner=fake_runner)
        self.assertEqual(entries, {e_all, e_conn})

    def test_excludes_only_explicit_test_only_packages(self) -> None:
        e_prod = deadcode_test_only.Entry("odea/server/internal/webcontract", "ReadSpec")
        e_unlisted_test_name = deadcode_test_only.Entry("odea/server/internal/testother", "KeepMe")
        e_test_srv = deadcode_test_only.Entry("odea/server/internal/testhttp", "NewTestHelper")
        e_test_conn = deadcode_test_only.Entry("odea/connector/internal/v3fake", "FakeReply")

        fake_data = {
            ("server", "linux"): {e_prod, e_unlisted_test_name, e_test_srv},
            ("server", "darwin"): {e_prod, e_unlisted_test_name, e_test_srv},
            ("server", "windows"): {e_prod, e_unlisted_test_name, e_test_srv},
            ("connector", "linux"): {e_test_conn},
            ("connector", "darwin"): {e_test_conn},
            ("connector", "windows"): {e_test_conn},
        }

        def fake_runner(_root: Path, mod: str, target_os: str, _bin: str):
            return fake_data[(mod, target_os)], {}

        entries, positions = deadcode_test_only.scan_repo(Path("."), "deadcode", runner=fake_runner)
        self.assertEqual(entries, {e_prod, e_unlisted_test_name})
        self.assertEqual(positions, {})


class FrozenListAndCheckTests(unittest.TestCase):
    def test_render_sorts_by_package_then_func_and_round_trips(self) -> None:
        entries = [
            deadcode_test_only.Entry("odea/server/internal/b", "Zeta"),
            deadcode_test_only.Entry("odea/connector/internal/a", "Beta"),
            deadcode_test_only.Entry("odea/server/internal/b", "Alpha"),
        ]
        rendered = deadcode_test_only.render_frozen_list(entries)
        self.assertEqual(
            rendered,
            "odea/connector/internal/a Beta\n"
            "odea/server/internal/b Alpha\n"
            "odea/server/internal/b Zeta\n",
        )
        self.assertEqual(deadcode_test_only.parse_frozen_list(rendered), set(entries))

    def test_parse_rejects_malformed_line(self) -> None:
        with self.assertRaises(ValueError):
            deadcode_test_only.parse_frozen_list("odea/server/internal/a\n")

    def test_matching_entries_pass(self) -> None:
        entry = deadcode_test_only.Entry("odea/server/internal/domain", "OnlyInTest")
        self.assertEqual(deadcode_test_only.check_entries({entry}, {entry}), [])

    def test_new_entry_fails_with_function_name_and_position(self) -> None:
        existing = deadcode_test_only.Entry("odea/server/internal/domain", "Existing")
        added = deadcode_test_only.Entry("odea/server/internal/domain", "NewTestOnly")
        pos = {added: deadcode_test_only.Position("internal/domain/new.go", 42, 6)}
        errors = deadcode_test_only.check_entries({existing, added}, {existing}, pos)
        self.assertEqual(len(errors), 1)
        self.assertIn("odea/server/internal/domain NewTestOnly", errors[0])
        self.assertIn("internal/domain/new.go:42:6", errors[0])

    def test_disappeared_entry_fails_and_requests_removal(self) -> None:
        existing = deadcode_test_only.Entry("odea/server/internal/domain", "Existing")
        gone = deadcode_test_only.Entry("odea/connector/internal/shim", "RemovedFunc")
        errors = deadcode_test_only.check_entries({existing}, {existing, gone})
        self.assertEqual(len(errors), 1)
        self.assertIn("odea/connector/internal/shim RemovedFunc", errors[0])
        self.assertIn("deadcode_test_only.py write", errors[0])


class CliIntegrationTests(unittest.TestCase):
    def test_write_and_check_with_fake_deadcode_binary(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "server").mkdir()
            (root / "connector").mkdir()
            log_file = root / "invocations.log"
            state_file = root / "mode.txt"
            state_file.write_text("baseline", encoding="utf-8")

            fake_bin = root / "fake-deadcode"
            fake_bin.write_text(
                f"""#!{sys.executable}
import json
import os
import pathlib
import sys

assert "-test" not in sys.argv, sys.argv
assert "-json" in sys.argv, sys.argv
assert os.environ.get("CGO_ENABLED") == "0", os.environ.get("CGO_ENABLED")

mod = pathlib.Path.cwd().name
target_os = os.environ.get("GOOS")
mode = pathlib.Path({str(state_file)!r}).read_text(encoding="utf-8").strip()

with open({str(log_file)!r}, "a", encoding="utf-8") as handle:
    handle.write(f"{{mod}} {{target_os}} {{' '.join(sys.argv[1:])}}\\n")

out = []
if mod == "server":
    funcs = [{{"Name": "ServerTestOnly", "Position": {{"File": "a.go", "Line": 10, "Col": 6}}}}]
    if target_os == "linux":
        funcs.append({{"Name": "LinuxOnly", "Position": {{"File": "a_linux.go", "Line": 5, "Col": 6}}}})
    if mode == "added":
        funcs.append({{"Name": "NewlyUnused", "Position": {{"File": "b.go", "Line": 20, "Col": 6}}}})
    if mode == "removed":
        funcs = []
    out = [
        {{"Name": "domain", "Path": "odea/server/internal/domain", "Funcs": funcs}},
        {{
            "Name": "testhttp",
            "Path": "odea/server/internal/testhttp",
            "Funcs": [{{"Name": "TestOnlyHelper", "Position": {{"File": "h.go", "Line": 4, "Col": 6}}}}],
        }},
    ]
elif mod == "connector":
    out = [
        {{
            "Name": "shim",
            "Path": "odea/connector/internal/shim",
            "Funcs": [{{"Name": "ConnTestOnly", "Position": {{"File": "c.go", "Line": 8, "Col": 6}}}}],
        }},
        {{
            "Name": "v3fake",
            "Path": "odea/connector/internal/v3fake",
            "Funcs": [{{"Name": "FakeCall", "Position": {{"File": "f.go", "Line": 9, "Col": 6}}}}],
        }},
    ]
print(json.dumps(out))
""",
                encoding="utf-8",
            )
            fake_bin.chmod(fake_bin.stat().st_mode | stat.S_IXUSR)

            list_path = root / "deadcode_test_only.txt"
            buf_out = io.StringIO()
            buf_err = io.StringIO()
            with contextlib.redirect_stdout(buf_out), contextlib.redirect_stderr(buf_err):
                rc = deadcode_test_only.main(
                    ["write", "--root", str(root), "--list", str(list_path), "--deadcode", str(fake_bin)]
                )
            self.assertEqual(rc, 0)
            self.assertEqual(
                list_path.read_text(encoding="utf-8"),
                "odea/connector/internal/shim ConnTestOnly\n"
                "odea/server/internal/domain ServerTestOnly\n",
            )

            with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                rc_ok = deadcode_test_only.main(
                    ["check", "--root", str(root), "--list", str(list_path), "--deadcode", str(fake_bin)]
                )
            self.assertEqual(rc_ok, 0)

            invocations = log_file.read_text(encoding="utf-8").splitlines()
            self.assertEqual(len(invocations), 12)

            state_file.write_text("added", encoding="utf-8")
            err_added = io.StringIO()
            with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(err_added):
                rc_added = deadcode_test_only.main(
                    ["check", "--root", str(root), "--list", str(list_path), "--deadcode", str(fake_bin)]
                )
            self.assertEqual(rc_added, 1)
            self.assertIn("NewlyUnused", err_added.getvalue())

            state_file.write_text("removed", encoding="utf-8")
            err_removed = io.StringIO()
            with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(err_removed):
                rc_removed = deadcode_test_only.main(
                    ["check", "--root", str(root), "--list", str(list_path), "--deadcode", str(fake_bin)]
                )
            self.assertEqual(rc_removed, 1)
            self.assertIn("ServerTestOnly", err_removed.getvalue())


if __name__ == "__main__":
    unittest.main()
