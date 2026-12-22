// New-question notifications of "For you": a quiet read (first read, or the first one after a
// Work / Personal filter change) marks questions seen without notifying (agora#111).
// COMMAND: node --test tests/front/for-you/for-you-quiet-read.test.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import { newQuestionsToNotify, waitingQuestionCount } from '../../../web/js/for-you/for-you-pure.js';

const q = (id) => ({ request_id: id });

test('newQuestionsToNotify: only never-seen questions, none on a quiet read', () => {
  const seen = new Set();
  assert.deepEqual(newQuestionsToNotify([q(1), q(2)], seen, true), [], 'first read: quiet');
  assert.deepEqual([...seen], [1, 2]);
  assert.deepEqual(newQuestionsToNotify([q(1), q(2), q(3)], seen, false).map((x) => x.request_id), [3]);
  // A filter change brings the other context's questions at once: the quiet read marks them.
  assert.deepEqual(newQuestionsToNotify([q(1), q(4), q(5)], seen, true), []);
  assert.deepEqual(newQuestionsToNotify([q(4), q(5), q(6)], seen, false).map((x) => x.request_id), [6]);
  assert.deepEqual(newQuestionsToNotify(null, seen, false), []);
});

test('a question about to be answered automatically neither counts nor notifies', () => {
  const departing = { request_id: 7, auto_departs_at: '2026-12-22T10:02:00Z' };
  const seen = new Set();
  assert.deepEqual(newQuestionsToNotify([departing], seen, false), []);
  assert.equal(waitingQuestionCount([departing, q(8), q(9)], new Set([9])), 1);
  // Taken back (no departure any more), it notifies then.
  assert.deepEqual(newQuestionsToNotify([q(7)], seen, false).map((x) => x.request_id), [7]);
});
