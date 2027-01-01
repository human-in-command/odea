import assert from 'node:assert/strict';
import { test } from 'node:test';
import { parseDiff } from '../../../web/js/readers/readers-pure.ts';

const read = (...lines) => parseDiff(lines.join('\n') + '\n');
const rows = (file) => file.lignes.map(({ type, ancien, nouveau, texte }) => [type, ancien, nouveau, texte]);
const changes = (file) => rows(file).filter(([type]) => ['ctx', 'add', 'del'].includes(type));
const stats = (files) => files.map(({ fichier, ajouts, retraits }) => [fichier, ajouts, retraits]);

test('changed lines resembling file headers stay in the hunk', () => {
  const files = read('diff --git a/q.sql b/q.sql', '--- a/q.sql', '+++ b/q.sql',
    '@@ -1,3 +1,3 @@', ' select 1;', '--- old comment', '+++ counter', ' select 2;');
  assert.deepEqual(stats(files), [['q.sql', 1, 1]]);
  assert.deepEqual(changes(files[0]), [
    ['ctx', '1', '1', 'select 1;'],
    ['del', '2', '', '-- old comment'],
    ['add', '', '2', '++ counter'],
    ['ctx', '3', '3', 'select 2;'],
  ]);
});

test('no newline markers do not consume either line number', () => {
  const marker = '\\ No newline at end of file';
  const files = read('--- old.txt', '+++ new.txt', '@@ -8 +9 @@', '-old', marker, '+new', marker);
  assert.deepEqual(stats(files), [['new.txt', 1, 1]]);
  assert.deepEqual(rows(files[0]).slice(3), [
    ['del', '8', '', 'old'], ['meta', '', '', marker],
    ['add', '', '9', 'new'], ['meta', '', '', marker],
  ]);
});

test('a new Git file has unnumbered metadata and independent hunk positions', () => {
  const files = read('diff --git a/a.txt b/a.txt', '--- a/a.txt', '+++ b/a.txt',
    '@@ -12 +22 @@', '-old', '+new', 'diff --git a/b.txt b/b.txt',
    'index 1234567..7654321 100644', '--- a/b.txt', '+++ b/b.txt',
    '@@ -2,2 +3,2 @@', ' same', '-before', '+after');
  assert.deepEqual(stats(files), [['a.txt', 1, 1], ['b.txt', 1, 1]]);
  assert.deepEqual(rows(files[1])[0], ['meta', '', '', 'index 1234567..7654321 100644']);
  assert.deepEqual(changes(files[1]), [
    ['ctx', '2', '3', 'same'], ['del', '3', '', 'before'], ['add', '', '4', 'after'],
  ]);
});

test('plain unified diffs split at each new file header', () => {
  const files = read('--- old-one.txt\t2026-01-01', '+++ one.txt\t2026-01-02',
    '@@ -4,1 +6,1 @@', '--- one', '+++ one', '--- old-two.txt', '+++ two.txt',
    '@@ -2 +2 @@', '-two', '+two');
  assert.deepEqual(stats(files), [['one.txt', 1, 1], ['two.txt', 1, 1]]);
  assert.deepEqual(changes(files[0]), [['del', '4', '', '-- one'], ['add', '', '6', '++ one']]);
  assert.deepEqual(changes(files[1]), [['del', '2', '', 'two'], ['add', '', '2', 'two']]);
});

test('zero-length ranges, omitted counts, and /dev/null file headers', () => {
  const files = read('--- /dev/null', '+++ added.txt', '@@ -0,0 +1 @@', '+++ content',
    '--- removed.txt', '+++ /dev/null', '@@ -1 +0,0 @@', '--- content');
  assert.deepEqual(stats(files), [['added.txt', 1, 0], ['removed.txt', 0, 1]]);
  assert.deepEqual(changes(files[0]), [['add', '', '1', '++ content']]);
  assert.deepEqual(changes(files[1]), [['del', '1', '', '-- content']]);
});

test('context, blank context, and later hunks retain their exact line numbers', () => {
  const files = read('--- before.txt', '+++ after.txt', '@@ -2,2 +5,2 @@', ' --- text', ' ',
    '@@ -20 +30 @@', '-x', '+y');
  assert.deepEqual(stats(files), [['after.txt', 1, 1]]);
  assert.deepEqual(changes(files[0]), [
    ['ctx', '2', '5', '--- text'], ['ctx', '3', '6', ''],
    ['del', '20', '', 'x'], ['add', '', '30', 'y'],
  ]);
});

test('Git suppressed blank context consumes both ranges before the next plain file', () => {
  const files = read('--- old.sql', '+++ new.sql', '@@ -1,3 +1,3 @@', ' select 1;', '',
    '--- old comment', '+++ counter', '--- old-two.sql', '+++ new-two.sql', '@@ -4 +5 @@', '-old', '+new');
  assert.deepEqual(stats(files), [['new.sql', 1, 1], ['new-two.sql', 1, 1]]);
  assert.deepEqual(changes(files[0]), [
    ['ctx', '1', '1', 'select 1;'], ['ctx', '2', '2', ''],
    ['del', '3', '', '-- old comment'], ['add', '', '3', '++ counter'],
  ]);
  assert.deepEqual(changes(files[1]), [['del', '4', '', 'old'], ['add', '', '5', 'new']]);
});
