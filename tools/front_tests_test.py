import contextlib
import io
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import front_tests as ft  # noqa: E402

REPO = Path(__file__).resolve().parent.parent


def node_major():
    try:
        out = subprocess.run(['node', '--version'], capture_output=True, text=True, check=True).stdout
    except (OSError, subprocess.CalledProcessError):
        return 0
    return int(out.strip().lstrip('v').split('.')[0])


class PlanTest(unittest.TestCase):
    def test_isolated_folder_and_single_file(self):
        self.assertFalse(ft.is_isolated('tests/front/network/x.test.mjs'))
        with mock.patch.dict(ft.ISOLATED, {'tests/front/plans/': 'reason'}):
            self.assertTrue(ft.is_isolated('tests/front/plans/a.test.mjs'))
        self.assertFalse(ft.is_isolated('tests/front/subscriptions/subscription-settings.test.mjs'))
        self.assertFalse(ft.is_isolated('tests/front/plans/a.test.mjs'))
        with mock.patch.dict(ft.ISOLATED, {'tests/front/subscriptions/one.test.mjs': 'reason'}):
            self.assertTrue(ft.is_isolated('tests/front/subscriptions/one.test.mjs'))
            self.assertFalse(ft.is_isolated('tests/front/subscriptions/other.test.mjs'))

    def test_a_folder_name_prefix_is_not_a_match(self):
        self.assertFalse(ft.is_isolated('tests/front/networking/a.test.mjs'))

    def test_every_isolated_entry_has_a_reason(self):
        for key, reason in ft.ISOLATED.items():
            self.assertTrue(reason.strip(), key)

    def test_one_group_per_folder_and_root_files_form_their_own(self):
        files = [
            'tests/front/a.test.mjs',
            'tests/front/plans/p1.test.mjs',
            'tests/front/plans/p2.test.mjs',
            'tests/front/network/x.test.mjs',
            'tests/front/subscriptions/subscription-settings.test.mjs',
            'tests/front/subscriptions/subscriptions.test.mjs',
        ]
        with mock.patch.dict(ft.ISOLATED, {'tests/front/subscriptions/subscription-settings.test.mjs': 'reason',
                                           'tests/front/network/': 'reason'}):
            folders, isolated = ft.plan(files, reverse=False)
        self.assertEqual(folders, [
            ('tests/front', ['tests/front/a.test.mjs']),
            ('tests/front/plans', ['tests/front/plans/p1.test.mjs', 'tests/front/plans/p2.test.mjs']),
            ('tests/front/subscriptions', ['tests/front/subscriptions/subscriptions.test.mjs']),
        ])
        self.assertEqual(isolated, ['tests/front/network/x.test.mjs',
                                    'tests/front/subscriptions/subscription-settings.test.mjs'])

    def test_reverse_reverses_the_files_of_each_folder(self):
        files = ['tests/front/plans/p1.test.mjs', 'tests/front/plans/p2.test.mjs', 'tests/front/network/x.test.mjs',
                 'tests/front/network/y.test.mjs']
        with mock.patch.dict(ft.ISOLATED, {'tests/front/network/': 'reason'}):
            folders, isolated = ft.plan(files, reverse=True)
        self.assertEqual(folders, [('tests/front/plans', ['tests/front/plans/p2.test.mjs', 'tests/front/plans/p1.test.mjs'])])
        self.assertEqual(isolated, ['tests/front/network/y.test.mjs', 'tests/front/network/x.test.mjs'])

    def test_the_command_is_one_process_per_call_with_the_end_reporter(self):
        cmd = ft.node_command(REPO, ['tests/front/plans/a.test.mjs'])
        self.assertIn('--experimental-test-isolation=none', cmd)
        self.assertIn('--test-reporter=spec', cmd)
        self.assertIn('--test-reporter-destination=stdout', cmd)
        self.assertTrue(any(arg.startswith('--test-reporter=') and arg.endswith('front_tests_reporter.mjs') for arg in cmd))
        self.assertIn('--test-reporter-destination=stderr', cmd)
        self.assertEqual(cmd[-1], 'tests/front/plans/a.test.mjs')

    def test_schedule_order_starts_largest_folders_first_and_keeps_ties_stable(self):
        jobs = [
            ('folder tests/front/alpha', ['a.test.mjs'], False),
            ('folder tests/front/beta', ['b1.test.mjs', 'b2.test.mjs', 'b3.test.mjs'], False),
            ('folder tests/front/gamma', ['g1.test.mjs', 'g2.test.mjs'], False),
            ('isolated tests/front/z.test.mjs', ['z.test.mjs'], False),
        ]
        self.assertEqual(ft.schedule_order(jobs), [1, 2, 0, 3])

    def test_worlds_folder_shards_interleaved_when_large_and_stays_single_when_small(self):
        small = [('tests/front/network', ['tests/front/network/a.test.mjs', 'tests/front/network/b.test.mjs'])]
        jobs, folder_procs = ft.build_jobs(small, [], False, workers=4)
        self.assertEqual(folder_procs, 1)
        self.assertEqual(jobs, [('folder tests/front/network', small[0][1], False)])

        many_files = [f'tests/front/network/f{i:03d}.test.mjs' for i in range(64)]
        jobs, folder_procs = ft.build_jobs([('tests/front/network', many_files)], [], False, workers=8)
        self.assertEqual(folder_procs, ft.WORLDS_MAX_SHARDS)
        self.assertEqual(sorted(f for _label, chunk, _rev in jobs for f in chunk), many_files)
        self.assertEqual([chunk[0] for _label, chunk, _rev in jobs], many_files[:ft.WORLDS_MAX_SHARDS])
        self.assertEqual([label for label, _chunk, _rev in jobs],
                         ['folder tests/front/network (1/4)', 'folder tests/front/network (2/4)',
                          'folder tests/front/network (3/4)', 'folder tests/front/network (4/4)'])

        jobs_single_cpu, folder_procs_single = ft.build_jobs([('tests/front/network', many_files)], [], False, workers=1)
        self.assertEqual(folder_procs_single, 1)
        self.assertEqual(len(jobs_single_cpu), 1)


class ParseTest(unittest.TestCase):
    def test_the_end_marker_is_required_and_failures_are_listed(self):
        finished, failures, _counts = ft.parse_output('front-fail /x/a.test.mjs: t: boom\nfront-end\n')
        self.assertTrue(finished)
        self.assertEqual(failures, ['/x/a.test.mjs: t: boom'])

    def test_no_marker_means_the_process_did_not_reach_its_end(self):
        finished, failures, counts = ft.parse_output('some output\n')
        self.assertFalse(finished)
        self.assertEqual(failures, [])
        self.assertEqual(counts, {'tests': 0, 'pass': 0, 'fail': 0, 'skipped': 0, 'todo': 0})

    def test_the_count_line_is_read(self):
        finished, _failures, counts = ft.parse_output(
            'front-count tests=4 pass=1 fail=1 skipped=1 todo=1\nfront-end\n')
        self.assertTrue(finished)
        self.assertEqual(counts, {'tests': 4, 'pass': 1, 'fail': 1, 'skipped': 1, 'todo': 1})


class RealProcessTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        if node_major() >= 22:
            return
        message = 'needs Node 22 for the single-process runner'
        if os.environ.get('CI'):
            raise AssertionError(message)
        raise unittest.SkipTest(message)

    def tree(self, files):
        root = Path(tempfile.mkdtemp(prefix='front-tests-'))
        self.addCleanup(shutil.rmtree, root, True)
        (root / 'tools').mkdir()
        (root / 'tests/front').mkdir(parents=True)
        shutil.copy(REPO / 'tools/front_tests_reporter.mjs', root / 'tools/')
        for setup in (REPO / 'tests/front').glob('setup-*.mjs'):
            shutil.copy(setup, root / 'tests/front/')
        for rel, text in files.items():
            path = root / rel
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text, encoding='utf-8')
        return root

    def run_runner(self, root, *extra):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            status = ft.main(['--root', str(root), *extra])
        return status, out.getvalue() + err.getvalue()

    def test_a_late_process_exit_fails_the_run_and_names_the_folder(self):
        root = self.tree({'tests/front/plans/late.test.mjs':
                          "import test from 'node:test';\ntest('a', () => {});\nsetTimeout(() => process.exit(0), 500);\n"})
        status, output = self.run_runner(root)
        self.assertEqual(status, 1, output)
        self.assertIn('folder tests/front/plans did not reach its end', output)

    def test_a_late_process_exit_in_an_isolated_file_fails_the_run(self):
        root = self.tree({'tests/front/network/late.test.mjs':
                          "import test from 'node:test';\ntest('a', () => {});\nsetTimeout(() => process.exit(0), 500);\n"})
        with mock.patch.dict(ft.ISOLATED, {'tests/front/network/': 'reason'}):
            status, output = self.run_runner(root)
        self.assertEqual(status, 1, output)
        self.assertIn('isolated tests/front/network/late.test.mjs did not reach its end', output)

    def test_isolated_files_run_side_by_side_and_print_in_order(self):
        if (os.cpu_count() or 1) < 3:
            self.skipTest('needs three CPUs')
        files = {}
        for name in ('a', 'b', 'c'):
            files[f'tests/front/network/{name}.test.mjs'] = (
                "import test from 'node:test';\nimport { appendFileSync } from 'node:fs';\n"
                "const log = new URL('../../../parallel.txt', import.meta.url);\n"
                f"appendFileSync(log, 'start {name}\\n');\n"
                f"test('order {name}', async () => {{\n"
                "  await new Promise((resolve) => setTimeout(resolve, 2000));\n"
                f"  appendFileSync(log, 'end {name}\\n');\n"
                "});\n")
        root = self.tree(files)
        status, output = self.run_runner(root)
        self.assertEqual(status, 0, output)
        lines = (root / 'parallel.txt').read_text(encoding='utf-8').split('\n')
        starts = [i for i, line in enumerate(lines) if line.startswith('start ')]
        ends = [i for i, line in enumerate(lines) if line.startswith('end ')]
        self.assertEqual(len(starts), 3, lines)
        self.assertLess(max(starts), min(ends), lines)
        self.assertIn('3 tests: 3 passed', output)
        positions = [output.index(f'order {name} (') for name in ('a', 'b', 'c')]
        self.assertEqual(positions, sorted(positions), output)

    def test_folders_run_side_by_side_and_print_in_order(self):
        files = {}
        for folder in ('alpha', 'beta', 'gamma'):
            files[f'tests/front/{folder}/{folder}.test.mjs'] = (
                "import test from 'node:test';\nimport { appendFileSync } from 'node:fs';\n"
                "const log = new URL('../../../parallel-folders.txt', import.meta.url);\n"
                f"test('folder {folder}', async () => {{\n"
                f"  appendFileSync(log, 'start {folder}\\n');\n"
                "  await new Promise((resolve) => setTimeout(resolve, 1000));\n"
                f"  appendFileSync(log, 'end {folder}\\n');\n"
                "});\n")
        files['tests/front/gamma/extra.test.mjs'] = "import test from 'node:test';\ntest('gamma extra', () => {});\n"
        root = self.tree(files)
        with mock.patch('os.cpu_count', return_value=3):
            status, output = self.run_runner(root)
        self.assertEqual(status, 0, output)
        lines = (root / 'parallel-folders.txt').read_text(encoding='utf-8').splitlines()
        starts = [i for i, line in enumerate(lines) if line.startswith('start ')]
        ends = [i for i, line in enumerate(lines) if line.startswith('end ')]
        self.assertEqual(len(starts), 3, lines)
        self.assertLess(max(starts), min(ends), lines)
        self.assertIn('4 files in 3 folder processes and 0 isolated processes; 4 tests: 4 passed', output)
        positions = [output.index(f'folder {folder} (') for folder in ('alpha', 'beta', 'gamma')]
        self.assertEqual(positions, sorted(positions), output)

    def test_reverse_keeps_deterministic_folder_order_in_parallel(self):
        files = {
            'tests/front/alpha/a1.test.mjs': "import test from 'node:test';\ntest('alpha a1', () => {});\n",
            'tests/front/alpha/a2.test.mjs': "import test from 'node:test';\ntest('alpha a2', () => {});\n",
            'tests/front/beta/b1.test.mjs': "import test from 'node:test';\ntest('beta b1', () => {});\n",
            'tests/front/beta/b2.test.mjs': "import test from 'node:test';\ntest('beta b2', () => {});\n",
            'tests/front/beta/b3.test.mjs': "import test from 'node:test';\ntest('beta b3', () => {});\n",
        }
        root = self.tree(files)
        status, output = self.run_runner(root, '--reverse')
        self.assertEqual(status, 0, output)
        self.assertIn('5 files in 2 folder processes and 0 isolated processes; 5 tests: 5 passed', output)
        positions = [output.index(f'{name} (') for name in ('alpha a2', 'alpha a1', 'beta b3', 'beta b2', 'beta b1')]
        self.assertEqual(positions, sorted(positions), output)

    def test_worlds_shards_run_in_parallel_and_keep_order_including_reverse(self):
        files = {
            f'tests/front/network/f{i:02d}.test.mjs':
                f"import test from 'node:test';\ntest('net f{i:02d}', () => {{}});\n"
            for i in range(6)
        }
        root = self.tree(files)
        with mock.patch.object(ft, 'WORLDS_MIN_FILES_PER_SHARD', 2), mock.patch('os.cpu_count', return_value=3):
            for extra, expected in (
                ((), ['net f00', 'net f03', 'net f01', 'net f04', 'net f02', 'net f05']),
                (('--reverse',), ['net f05', 'net f02', 'net f04', 'net f01', 'net f03', 'net f00']),
            ):
                status, output = self.run_runner(root, *extra)
                self.assertEqual(status, 0, output)
                self.assertIn('6 files in 3 folder processes and 0 isolated processes; 6 tests: 6 passed', output)
                positions = [output.index(f'{name} (') for name in expected]
                self.assertEqual(positions, sorted(positions), output)

    def test_a_file_without_node_test_counts_as_run(self):
        root = self.tree({'tests/front/plans/module-only.test.mjs':
                          "import assert from 'node:assert';\nassert.equal(1, 1);\n"})
        status, output = self.run_runner(root)
        self.assertEqual(status, 0, output)
        self.assertIn('1 files in 1 folder processes and 0 isolated processes; 1 tests: 1 passed, 0 failed, 0 skipped, 0 todo', output)

    def test_an_import_that_throws_fails_the_run(self):
        root = self.tree({'tests/front/plans/throws.test.mjs': "throw new Error('boom at import');\n"})
        status, output = self.run_runner(root)
        self.assertEqual(status, 1, output)

    def test_a_failing_test_fails_the_run_and_is_counted(self):
        root = self.tree({'tests/front/plans/bad.test.mjs':
                          "import test from 'node:test';\nimport assert from 'node:assert';\n"
                          "test('good', () => {});\ntest('bad', () => assert.equal(1, 2, 'boom'));\n"})
        status, output = self.run_runner(root)
        self.assertEqual(status, 1, output)
        self.assertIn('2 tests: 1 passed, 1 failed, 0 skipped, 0 todo', output)
        self.assertIn('bad: boom', output)

    def test_skipped_and_todo_tests_are_counted_apart(self):
        root = self.tree({'tests/front/plans/a.test.mjs':
                          "import test from 'node:test';\ntest('a', { skip: 'later' }, () => {});\n"
                          "test.todo('b');\ntest('c', () => {});\n"})
        status, output = self.run_runner(root)
        self.assertEqual(status, 0, output)
        self.assertIn('3 tests: 1 passed, 0 failed, 1 skipped, 1 todo', output)

    def test_reverse_runs_with_the_same_outcome(self):
        root = self.tree({'tests/front/plans/a.test.mjs': "import test from 'node:test';\ntest('a', () => {});\n",
                          'tests/front/plans/b.test.mjs': "import test from 'node:test';\ntest('b', () => {});\n"})
        status, output = self.run_runner(root, '--reverse')
        self.assertEqual(status, 0, output)
        self.assertIn('2 tests: 2 passed, 0 failed, 0 skipped, 0 todo', output)

    def test_reverse_really_runs_the_files_of_a_folder_in_reverse_order(self):
        files = {}
        for name in ('a', 'b', 'c'):
            files[f'tests/front/plans/{name}.test.mjs'] = (
                "import test from 'node:test';\nimport { appendFileSync } from 'node:fs';\n"
                f"test('{name}', () => appendFileSync(new URL('../../../order.txt', import.meta.url), '{name}\\n'));\n")
        root = self.tree(files)
        status, output = self.run_runner(root, '--reverse')
        self.assertEqual(status, 0, output)
        self.assertEqual((root / 'order.txt').read_text(encoding='utf-8').split(), ['c', 'b', 'a'])

    def test_reverse_runs_the_files_after_one_that_throws_at_import(self):
        root = self.tree({
            'tests/front/plans/a.test.mjs':
                "import test from 'node:test';\ntest('one', () => {});\ntest('two', () => {});\n",
            'tests/front/plans/throws.test.mjs': "throw new Error('boom at import');\n",
        })
        status, output = self.run_runner(root, '--reverse')
        self.assertEqual(status, 1, output)
        finished, failures, counts = ft.parse_output(output)
        self.assertTrue(finished, output)
        self.assertEqual(counts, {'tests': 3, 'pass': 2, 'fail': 1, 'skipped': 0, 'todo': 0})
        self.assertIn('one', output)
        self.assertIn('two', output)
        self.assertTrue(any('throws.test.mjs' in failure for failure in failures), failures)
        self.assertFalse(any('a.test.mjs' in failure for failure in failures), failures)

    def test_reverse_counts_a_module_only_file_as_one_test(self):
        root = self.tree({
            'tests/front/plans/a.test.mjs': "import test from 'node:test';\ntest('a', () => {});\n",
            'tests/front/plans/module.test.mjs':
                "import assert from 'node:assert';\nassert.equal(1, 1);\n",
        })
        status, output = self.run_runner(root, '--reverse')
        self.assertEqual(status, 0, output)
        finished, failures, counts = ft.parse_output(output)
        self.assertTrue(finished, output)
        self.assertEqual(failures, [])
        self.assertEqual(counts, {'tests': 2, 'pass': 2, 'fail': 0, 'skipped': 0, 'todo': 0})

    def test_each_network_file_finds_its_own_globals_and_modules(self):
        files = {'web/js/state.ts': 'export const seen: string[] = [];\n'}
        for name in ('a', 'b'):
            files[f'tests/front/network/{name}.test.mjs'] = (
                "import test from 'node:test';\nimport assert from 'node:assert/strict';\n"
                "import { seen } from '../../../web/js/state.ts';\n"
                f"globalThis.owner = '{name}';\nglobalThis.performance = {{ now: () => '{name}' }};\n"
                f"seen.push('{name}');\n"
                f"test('{name}', async () => {{\n"
                f"  assert.deepEqual([owner, performance.now(), ...seen], ['{name}', '{name}', '{name}']);\n"
                "  setTimeout(() => assert.equal(owner, seen[0]), 30);\n"
                "  await new Promise((done) => setTimeout(done, 20));\n"
                f"  assert.equal(owner, '{name}');\n}});\n")
        root = self.tree(files)
        for extra in ((), ('--reverse',)):
            status, output = self.run_runner(root, *extra)
            self.assertEqual(status, 0, output)
            self.assertIn('2 tests: 2 passed, 0 failed', output)


if __name__ == '__main__':
    unittest.main()
