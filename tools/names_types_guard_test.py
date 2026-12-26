#!/usr/bin/env python3
"""Unit tests for tools/names_types_guard.py."""

from __future__ import annotations

from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import names_types_guard  # noqa: E402


class NamesTypesGuardTests(unittest.TestCase):
    def test_allows_idiomatic_short_names_and_exceptions(self) -> None:
        code = (
            "package sample\n\n"
            "type Service struct{}\n\n"
            "func (s *Service) Handle(id string, db int, ok bool) error {\n"
            "    tx := db + 1\n"
            "    for i, v := range []int{1, 2, 3} {\n"
            "        _ = i + v + tx\n"
            "    }\n"
            "    if ok {\n"
            "        x := 1\n"
            "        _ = x\n"
            "    }\n"
            "    ctx := id\n"
            "    err := ctx\n"
            "    _ = err\n"
            "    return nil\n"
            "}\n"
        )
        analysis = names_types_guard.analyze_file("server/internal/sample/service.go", code)
        self.assertEqual(analysis.short_names, [])
        self.assertEqual(analysis.extra_exported_types, 0)

    def test_allows_t_in_test_file_and_refuses_in_prod_file(self) -> None:
        code = (
            "package sample\n\n"
            "func Check(t int) int {\n"
            "    a := t + 1\n"
            "    b := a + 1\n"
            "    c := b + 1\n"
            "    d := c + 1\n"
            "    e := d + 1\n"
            "    f := e + 1\n"
            "    return f\n"
            "}\n"
        )
        test_analysis = names_types_guard.analyze_file("server/internal/sample/service_test.go", code)
        test_names = {f.name for f in test_analysis.short_names}
        self.assertNotIn("t", test_names)

        prod_analysis = names_types_guard.analyze_file("server/internal/sample/service.go", code)
        prod_names = {f.name for f in prod_analysis.short_names}
        self.assertIn("t", prod_names)

    def test_refuses_short_name_in_long_scope(self) -> None:
        code = (
            "package sample\n\n"
            "func Process(items []string) int {\n"
            "    n := len(items)\n"
            "    line2 := n\n"
            "    line3 := line2\n"
            "    line4 := line3\n"
            "    line5 := line4\n"
            "    line6 := line5\n"
            "    line7 := line6\n"
            "    return line7\n"
            "}\n"
        )
        analysis = names_types_guard.analyze_file("server/internal/sample/process.go", code)
        self.assertEqual([f.name for f in analysis.short_names], ["n"])

        counts, short_by_dir, types_by_dir = names_types_guard.analyze_repo(
            {"server/internal/sample/process.go": code}
        )
        errors, _ = names_types_guard.compare_ceilings(counts, {}, short_by_dir, types_by_dir)
        self.assertEqual(len(errors), 1)
        self.assertIn("short name 'n'", errors[0])
        self.assertIn("What is allowed:", errors[0])

    def test_counts_extra_exported_types_per_file(self) -> None:
        code = (
            "package sample\n\n"
            "type First struct{}\n"
            "type (\n"
            "    Second struct{}\n"
            "    unexported struct{}\n"
            "    Third int\n"
            ")\n\n"
            "func helper() {\n"
            "    type LocalExported struct{}\n"
            "    _ = LocalExported{}\n"
            "}\n"
        )
        analysis = names_types_guard.analyze_file("connector/internal/sample/types.go", code)
        self.assertEqual([t.name for t in analysis.exported_types], ["First", "Second", "Third"])
        self.assertEqual(analysis.extra_exported_types, 2)

        counts, short_by_dir, types_by_dir = names_types_guard.analyze_repo(
            {"connector/internal/sample/types.go": code}
        )
        errors, _ = names_types_guard.compare_ceilings(counts, {}, short_by_dir, types_by_dir)
        self.assertEqual(len(errors), 1)
        self.assertIn("2 extra exported type(s), ceiling 0", errors[0])
        self.assertIn("First, Second, Third", errors[0])

    def test_notes_when_directory_is_below_ceiling(self) -> None:
        _, notes = names_types_guard.compare_ceilings(
            {},
            {"server/internal/sample": {"short_names": 2, "extra_exported_types": 1}},
            {},
            {},
        )
        self.assertEqual(len(notes), 2)
        self.assertIn("tools/names_types_guard.py write", notes[0])


if __name__ == "__main__":
    unittest.main()
