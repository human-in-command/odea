// Pure unit tests: commenting a selected passage in the single deck view — the
// offsets of a selection in the rendered text, the anchor sent with the remark, and the
// passages highlighted in a block card.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-passage-anchors.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const T = await import(fileURLToPath(new URL('../../../web/js/decks/decks-pure.js', import.meta.url)));

test('selection offsets: from its first touched node to its last', () => {
  // "Hello " (0..6) + "brave " (6..12) + "world" (12..17); "lo brave wor" is selected
  const nodes = [
    { start: 0, length: 6, touched: true, from: 3, to: null },
    { start: 6, length: 6, touched: true, from: null, to: null },
    { start: 12, length: 5, touched: true, from: null, to: 3 },
  ];
  assert.deepEqual(T.selectionOffsets(nodes), { start: 3, end: 15 });
  // inside a single node
  assert.deepEqual(T.selectionOffsets([{ start: 6, length: 6, touched: true, from: 1, to: 4 }]), { start: 7, end: 10 });
  // untouched nodes are skipped
  assert.deepEqual(T.selectionOffsets([{ start: 0, length: 6, touched: false }, { start: 6, length: 6, touched: true, from: 0, to: 6 }]), { start: 6, end: 12 });
});

test('selection offsets: an empty or collapsed selection gives nothing', () => {
  assert.equal(T.selectionOffsets([]), null);
  assert.equal(T.selectionOffsets(null), null);
  assert.equal(T.selectionOffsets([{ start: 4, length: 6, touched: true, from: 2, to: 2 }]), null);
});

test('the remark body carries the anchor of the selected passage', () => {
  const text = 'The deadline is three days. We could extend it to five.';
  const d = text.indexOf('three days');
  const a = T.anchorOf(text, d, d + 'three days'.length);
  const body = T.remarkBody('Too short.', a, { silent: true, auto_resume: true });
  assert.equal(body.body, 'Too short.');
  assert.equal(body.anchor.quote, 'three days');
  assert.ok(body.anchor.before.endsWith('deadline is '));
  assert.ok(body.anchor.after.startsWith('. We could'));
  assert.equal(body.silent, true);
  assert.equal(body.auto_resume, true);
  // a whole-block remark keeps no anchor
  assert.equal('anchor' in T.remarkBody('Global.', null), false);
});

test('passage marks: open anchored remarks found in the text, sorted', () => {
  const text = 'Alpha beta gamma. Delta epsilon zeta.';
  const remarks = [
    { id: 2, anchor: { quote: 'epsilon', before: 'Delta ', after: ' zeta' } },
    { id: 1, anchor: { quote: 'beta', before: 'Alpha ', after: ' gamma' } },
    { id: 3, anchor: null },
    { id: 4, anchor: { quote: 'gamma', before: '', after: '' }, resolved_at: '2026-12-09T10:00:00Z' },
    { id: 5, anchor: { quote: 'not in the text', before: '', after: '' } },
  ];
  const marks = T.passageMarks(text, remarks);
  assert.deepEqual(marks.map((m) => text.slice(m.start, m.end)), ['beta', 'epsilon']);
  assert.deepEqual(marks.map((m) => m.ids), [[1], [2]]);
});

test('passage marks: overlapping passages merge with their remarks', () => {
  const text = 'One two three four five.';
  const marks = T.passageMarks(text, [
    { id: 7, anchor: { quote: 'two three', before: 'One ', after: ' four' } },
    { id: 8, anchor: { quote: 'three four', before: 'two ', after: ' five' } },
    { id: 9, anchor: { quote: 'two three', before: 'One ', after: ' four' } },
  ]);
  assert.equal(marks.length, 1);
  assert.equal(text.slice(marks[0].start, marks[0].end), 'two three four');
  assert.deepEqual(marks[0].ids.sort(), [7, 8, 9]);
});

test('passage marks: spaces rendered differently still match', () => {
  const text = 'A  line\nbroken here.';
  const marks = T.passageMarks(text, [{ id: 1, anchor: { quote: 'line broken', before: 'A ', after: ' here' } }]);
  assert.equal(marks.length, 1);
  assert.equal(text.slice(marks[0].start, marks[0].end), 'line\nbroken');
});

test('node slice: the part of a text node a passage covers', () => {
  assert.deepEqual(T.nodeSlice(10, 5, 12, 20), { from: 2, to: 5 });
  assert.deepEqual(T.nodeSlice(10, 5, 0, 12), { from: 0, to: 2 });
  assert.deepEqual(T.nodeSlice(10, 5, 11, 13), { from: 1, to: 3 });
  assert.equal(T.nodeSlice(10, 5, 15, 20), null);
  assert.equal(T.nodeSlice(10, 5, 0, 10), null);
});
