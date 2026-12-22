import { test } from 'node:test';
import assert from 'node:assert/strict';
import { pendingRemarkIds, pendingRemarkCount, roundAfterRemark, roundAfterGesture } from '../../../web/js/decks/decks-round-pure.js';

test('pendingRemarkIds reads the server list, empty when absent', () => {
  assert.deepEqual([...pendingRemarkIds({ pending_remark_ids: [3, 5] })], [3, 5]);
  assert.deepEqual([...pendingRemarkIds({})], []);
  assert.deepEqual([...pendingRemarkIds(null)], []);
});

test('pendingRemarkCount reads the server count, zero for a missing or negative value', () => {
  assert.equal(pendingRemarkCount({ pending_remarks: 2 }), 2);
  assert.equal(pendingRemarkCount({}), 0);
  assert.equal(pendingRemarkCount({ pending_remarks: -1 }), 0);
  assert.equal(pendingRemarkCount(undefined), 0);
});

test('roundAfterRemark appends the confirmed remark once', () => {
  const doc = { id: 1, pending_remark_ids: [3], pending_remarks: 1 };
  const once = roundAfterRemark(doc, 7);
  assert.deepEqual(once.pending_remark_ids, [3, 7]);
  assert.equal(once.pending_remarks, 2);
  assert.equal(roundAfterRemark(once, 7), once);
});

test('roundAfterRemark starts the round from an empty deck', () => {
  const next = roundAfterRemark({}, 4);
  assert.deepEqual(next.pending_remark_ids, [4]);
  assert.equal(next.pending_remarks, 1);
});

test('roundAfterGesture closes the round without touching the rest of the deck', () => {
  const doc = { id: 9, title: 'x', pending_remark_ids: [3, 7], pending_remarks: 2 };
  const closed = roundAfterGesture(doc);
  assert.deepEqual(closed.pending_remark_ids, []);
  assert.equal(closed.pending_remarks, 0);
  assert.equal(closed.title, 'x');
  assert.equal(doc.pending_remarks, 2);
});
