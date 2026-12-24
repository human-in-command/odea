import { test } from 'node:test';
import assert from 'node:assert/strict';
import { livesOf, lifeOf } from '../../../web/js/network/network-forest-model-pure.js';

const READERS = {
  contextOf: () => [],
  activityOf: () => [],
  lifetimeOf: () => 60,
  worksOf: () => false,
};

test('a session without a history record takes its own start and end, nothing is invented', () => {
  const life = lifeOf({ code: 'a', session_id: 1, started_at: '2026-12-24T08:00:00Z', ended_at: null, state: 'busy' }, undefined, READERS);
  assert.equal(life?.startMs, Date.UTC(2026, 11, 24, 8));
  assert.equal(life?.endMs, Infinity);
  assert.equal(life?.hibernatedMs, null);
  assert.equal(life?.successorCode, null);
  assert.deepEqual(life?.efforts, []);
});

test('the history gives the successor, the hibernation and the efforts in time order', () => {
  const record = {
    started_at: '2026-12-24T08:00:00Z', ended_at: '2026-12-24T09:00:00Z', successor_code: 'b', succession: 'handoff',
    hibernated_at: null, woken_at: null,
    efforts: [{ at: '2026-12-24T08:30:00Z', effort: 'max' }, { at: '2026-12-24T08:10:00Z', effort: 'standard' }],
  };
  const life = lifeOf({ code: 'a', session_id: 1, started_at: '2026-12-24T08:00:00Z', state: 'ended' }, record, READERS);
  assert.equal(life?.successorCode, 'b');
  assert.equal(life?.succession, 'handoff');
  assert.equal(life?.endMs, Date.UTC(2026, 11, 24, 9));
  assert.deepEqual(life?.efforts.map((e) => e.effort), ['standard', 'max']);
});

test('guests and other users are not drawn', () => {
  const lives = livesOf([
    { code: 'mine', session_id: 1, started_at: '2026-12-24T08:00:00Z', is_mine: true },
    { code: 'theirs', session_id: 2, started_at: '2026-12-24T08:00:00Z', is_mine: false },
    { session_id: 3, started_at: '2026-12-24T08:00:00Z' },
  ], new Map(), READERS);
  assert.deepEqual(lives.map((l) => l.code), ['mine']);
});
