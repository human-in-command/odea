import { test } from 'node:test';
import assert from 'node:assert/strict';
import { emptyNoteOf } from '../../../web/js/network/network-forest-empty-pure.js';

const ok = { sessions: 3, historyFailed: false };

test('nothing to say when the forest has sessions and its history reads', () => {
  assert.equal(emptyNoteOf(ok), null);
});

test('no session in the period: one sentence over the empty ground', () => {
  assert.equal(emptyNoteOf({ ...ok, sessions: 0 }), 'net.forest_empty_none');
});

test('a history never readable: the columns stay, one line says so', () => {
  assert.equal(emptyNoteOf({ ...ok, historyFailed: true }), 'net.forest_history_failed');
});

test('no session wins over an unreadable history', () => {
  assert.equal(emptyNoteOf({ sessions: 0, historyFailed: true }), 'net.forest_empty_none');
});
