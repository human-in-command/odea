// Pure unit tests: session-values-pure.js — the values a connector tick pushes, applied in
// place, and the reads they still call for.

import test from 'node:test';
import assert from 'node:assert/strict';

const { applyForYouValues, applyThreadValues, concerns, forYouSessionIds } = await import(
  new URL('../../../web/js/core/session-values-pure.js', import.meta.url));
const { ALERT_THRESHOLD } = await import(
  new URL('../../../web/js/sessions/sessions-pure.js', import.meta.url));

const under = { state: 'ok', percent: ALERT_THRESHOLD - 10 };
const over = { state: 'ok', percent: ALERT_THRESHOLD + 5 };
const card = (id, metrics, compaction = null) => ({
  session_id: id, metrics, compaction_requested: compaction,
});
const pushed = card;

test('a pushed value under the threshold updates For You in place', () => {
  const data = { context_sessions: [card(1, under)], compactions: [] };
  const metrics = { state: 'ok', percent: under.percent + 1 };
  assert.deepEqual(applyForYouValues(data, [pushed(1, metrics)], new Set()),
    { reread: false, changed: true });
  assert.equal(data.context_sessions[0].metrics, metrics);
});

test('a session crossing the alert threshold, either way, asks For You to reread', () => {
  for (const [before, after] of [[under, over], [over, under]]) {
    const data = { context_sessions: [card(1, before)] };
    assert.equal(applyForYouValues(data, [pushed(1, after)], new Set()).reread, true);
  }
});

test('a compaction request that appears or goes away asks For You to reread', () => {
  for (const [before, after] of [[null, 9], [9, null]]) {
    const data = { context_sessions: [card(1, under, before)], compactions: [] };
    assert.equal(applyForYouValues(data, [pushed(1, under, after)], new Set()).reread, true);
  }
});

test('a compaction card takes the pushed measures', () => {
  const data = { context_sessions: [card(1, under, 9)], compactions: [{ id: 9, metrics: under }] };
  const metrics = { state: 'ok', percent: under.percent + 1 };
  applyForYouValues(data, [pushed(1, metrics, 9)], new Set());
  assert.equal(data.compactions[0].metrics, metrics);
});

test('a session beyond the threshold that no card holds asks for one read', () => {
  const data = { context_sessions: [] };
  const asked = new Set();
  assert.equal(applyForYouValues(data, [pushed(2, over)], asked).reread, true);
  assert.equal(applyForYouValues(data, [pushed(2, over)], asked).reread, false);
  assert.equal(applyForYouValues(data, [pushed(2, under)], asked).reread, false);
  assert.equal(applyForYouValues(data, [pushed(2, over)], asked).reread, true);
});

test('a session no view shows changes nothing', () => {
  const data = { context_sessions: [card(1, under)] };
  assert.deepEqual(applyForYouValues(data, [pushed(2, under)], new Set()),
    { reread: false, changed: false });
  const participants = [{ session_id: 1, metrics: under }];
  assert.deepEqual(applyThreadValues(participants, [pushed(2, over)]), []);
  assert.equal(participants[0].metrics, under);
});

test('the participants of the open thread take the pushed measures', () => {
  const participants = [{ session_id: 1, metrics: under }, { session_id: null, metrics: null }];
  assert.deepEqual(applyThreadValues(participants, [pushed(1, over)]), [participants[0]]);
  assert.equal(participants[0].metrics, over);
});

test('For You shows the sessions its cards name, and the measured ones it flags', () => {
  const ids = forYouSessionIds({
    questions: [{ session_id: 3 }],
    context_sessions: [card(1, under), card(2, over), card(4, under, 9)],
  });
  assert.deepEqual([...ids].sort(), [2, 3, 4]);
  assert.equal(forYouSessionIds(null), null);
});

test('a change naming its sessions concerns only the views that show one', () => {
  assert.equal(concerns({ only: [2] }, new Set([1])), false);
  assert.equal(concerns({ only: [2] }, new Set([2])), true);
  assert.equal(concerns({ only: [2] }, null), true);
  assert.equal(concerns({}, new Set()), true);
});
