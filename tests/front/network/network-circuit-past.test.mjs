
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { blockOf, callsOf, lastCall, pastRead, readStillCurrent } from '../../../web/js/network/network-circuit-past-pure.ts';

const HOUR = 3_600_000;
const start = Date.parse('2026-12-23T12:00:00Z'), later = start + 48 * HOUR;

test('a block is read once, with the hours a cache remembers before it', () => {
  const at = start + HOUR;
  assert.equal(blockOf(at), start);
  assert.deepEqual(pastRead(undefined, at, later, 60), { start, until: start + 3 * HOUR, hours: 4 });
  assert.equal(pastRead({ to: start + 3 * HOUR, calls: new Map() }, at, later, 60), null);
  assert.equal(pastRead(undefined, at, later, 90).hours, 5);
  assert.equal(pastRead(undefined, at, later, 100 * 60).hours, 24);
});

test('the block still running is read again once the instant passes what was held', () => {
  const held = { to: start + HOUR, calls: new Map() };
  assert.equal(pastRead(held, start + HOUR + 1000, start + HOUR + 30_000, 60), null);
  assert.equal(pastRead(held, start + HOUR + 1000, start + 2 * HOUR, 60).until, start + 2 * HOUR);
});

test('the last call of a chain, at or before the instant', () => {
  const calls = callsOf({ since: '2026-12-23T12:00:00Z', step_s: 300,
    sessions: [{ session_code: 'old', slots: [0, 2] }, { session_code: 'new', slots: [4, 8] }] });
  assert.equal(lastCall(calls, ['new', 'old'], start + 25 * 60_000), start + 20 * 60_000);
  assert.equal(lastCall(calls, ['new', 'old'], start + 15 * 60_000), start + 10 * 60_000);
  assert.equal(lastCall(calls, ['new'], start), null);
  assert.equal(lastCall(callsOf(null), ['new', undefined], later), null);
});

test('a past read is stored only if the mode and the longest reach did not change while it was in flight', () => {
  const started = { mode: 'all', reach: 60 };
  assert.equal(readStillCurrent(started, { mode: 'all', reach: 60 }), true);
  assert.equal(readStillCurrent(started, { mode: 'all', reach: 300 }), false, 'a longer reach grew during the read');
  assert.equal(readStillCurrent(started, { mode: 'fils', reach: 60 }), false, 'the mode changed during the read');
});
