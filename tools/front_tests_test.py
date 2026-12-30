import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import front_tests as ft  # noqa: E402


class SplitTest(unittest.TestCase):
    def test_folder_and_single_file_are_isolated(self):
        shared, isolated = ft.split_files([
            'tests/front/plans/a.test.mjs',
            'tests/front/for-you/x.test.mjs',
            'tests/front/machines/y.test.mjs',
            'tests/front/network/z.test.mjs',
            'tests/front/subscriptions/subscription-settings.test.mjs',
            'tests/front/subscriptions/subscriptions.test.mjs',
        ])
        self.assertEqual(shared, ['tests/front/plans/a.test.mjs', 'tests/front/subscriptions/subscriptions.test.mjs'])
        self.assertEqual(len(isolated), 4)

    def test_a_folder_name_prefix_is_not_a_match(self):
        self.assertFalse(ft.is_isolated('tests/front/for-youx/a.test.mjs'))
        self.assertFalse(ft.is_isolated('tests/front/networking/a.test.mjs'))

    def test_every_isolated_entry_has_a_reason(self):
        for key, reason in ft.ISOLATED.items():
            self.assertTrue(reason.strip(), key)


class ReportTest(unittest.TestCase):
    def test_reported_files_are_relative_to_root(self):
        root = Path('/work/odea')
        output = (
            'front-file /work/odea/tests/front/plans/a.test.mjs\n'
            'some test output\n'
            'front-file /work/odea/tests/front/plans/b.test.mjs\n'
            'front-fail /work/odea/tests/front/plans/b.test.mjs boom: bad value\n'
        )
        ran, failures = ft.parse_report(output, root)
        self.assertEqual(ran, {'tests/front/plans/a.test.mjs', 'tests/front/plans/b.test.mjs'})
        self.assertEqual(failures, ['/work/odea/tests/front/plans/b.test.mjs boom: bad value'])

    def test_a_file_that_did_not_report_is_missing(self):
        expected = ['tests/front/a.test.mjs', 'tests/front/b.test.mjs', 'tests/front/c.test.mjs']
        self.assertEqual(ft.missing_files(expected, {'tests/front/a.test.mjs'}),
                         ['tests/front/b.test.mjs', 'tests/front/c.test.mjs'])
        self.assertEqual(ft.missing_files(expected, set(expected)), [])


if __name__ == '__main__':
    unittest.main()
