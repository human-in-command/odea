// Pure unit tests: the single rule of "working" — a turn in progress, or a message
// written less than 3 min ago. activity-pure.js: neither DOM nor network.
//
// COMMAND (from the repository root):
//   node --test tests/front/activity/working-status-rule.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import * as A from '../../../web/js/activity/activity-pure.js';

const NOW = Date.parse('2026-11-14T10:00:00Z');
const ilYaS = (s) => new Date(NOW - s * 1000).toISOString();

test('turn in progress: working, even without message', () => {
  assert.equal(A.working({ in_turn: true, last_message_at: null }, NOW), true);
});

test('message 2 min 59 s ago: working', () => {
  assert.equal(A.working({ in_turn: false, last_message_at: ilYaS(179) }, NOW), true);
});

test('message 3 min 01 s ago: not working', () => {
  assert.equal(A.working({ in_turn: false, last_message_at: ilYaS(181) }, NOW), false);
});

test('nothing (neither turn nor message, or no session): not working', () => {
  assert.equal(A.working({}, NOW), false);
  assert.equal(A.working({ in_turn: false, last_message_at: 'illisible' }, NOW), false);
  assert.equal(A.working(null, NOW), false);
});

test('top summary counts the same sessions as workingIds', () => {
  const data = { machines: [{ machine: 'm', sessions: [
    { id: 1, in_turn: true },
    { id: 2, last_message_at: ilYaS(60) },
    { id: 3, last_message_at: ilYaS(600), activity: { state: 'waiting' } },
    { id: 4, last_message_at: ilYaS(30), activity: { state: 'waiting' } },
  ] }] };
  const r = A.topSummary(data, NOW);
  assert.deepEqual(new Set(r.working.map((s) => s.id)), A.workingIds(data, NOW));
  assert.deepEqual([...A.workingIds(data, NOW)].sort(), [1, 2, 4]);
  assert.deepEqual(r.waiting.map((s) => s.id), [3]);
  assert.equal(A.topText(r), '3 travaillent · 1 attend');
});
