#!/usr/bin/env python3
"""The merge queue and the push to main run the server tests with the race detector, in every shard."""

from __future__ import annotations

from pathlib import Path
import re
import unittest

CI = (Path(__file__).resolve().parent.parent / ".github/workflows/ci.yml").read_text(encoding="utf-8")
JOBS = {"go-server-core": ("[1,2]", "[1,2,3]"), "go-server-httpapi": ("[1]", "[1,2]")}

MAIN_PR = "github.event_name == 'pull_request' && github.base_ref == 'main'"


def job(name: str) -> str:
    return re.search(rf"^  {name}:\n(?:(?:    .*)?\n)+", CI, re.M).group(0)


class ServerRaceTest(unittest.TestCase):
    def test_only_a_pull_request_to_main_drops_the_race_detector(self) -> None:
        for name in JOBS:
            with self.subTest(job=name):
                self.assertIn("RACE_FLAG: ${{ (github.event_name != 'pull_request' || github.base_ref != 'main') "
                              "&& '-race' || '' }}\n", job(name))

    def test_every_go_test_takes_the_race_flag(self) -> None:
        for name in JOBS:
            commands = re.findall(r"^\s*go test .*$", job(name), re.M)
            self.assertEqual(len(commands), 2, name)
            for command in commands:
                self.assertIn("go test -json $RACE_FLAG ", command)

    def test_shard_total_follows_the_matrix(self) -> None:
        for name, (pull_request, full) in JOBS.items():
            with self.subTest(job=name):
                self.assertIn(
                    f"shard: ${{{{ fromJSON({MAIN_PR} && '{pull_request}' || '{full}') }}}}\n",
                    job(name))
                self.assertIn("SHARD_TOTAL: ${{ strategy.job-total }}\n", job(name))


if __name__ == "__main__":
    unittest.main()
