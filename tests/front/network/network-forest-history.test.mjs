import { test } from 'node:test';
import assert from 'node:assert/strict';
import { HELD_MS, addContext, dropContext, heldAfter, nextRead, trimmed, retryDelay } from '../../../web/js/network/network-forest-history-pure.js';

const H = 3600000, now = 100 * H, reach = 8 * H;

test('the screen opens on the last hours, then reads back until the whole period is held', () => {
  assert.deepEqual(nextRead(null, now, now, reach), { until: null, hours: 2 });
  assert.deepEqual(nextRead({ from: now - 2 * H, to: now }, now, now, reach), { until: now - 2 * H, hours: 2 });
  assert.equal(nextRead({ from: now - reach, to: now }, now, now, reach), null);
  // the oldest hour slides out as time passes: no read for it
  assert.equal(nextRead({ from: now - reach, to: now }, now + 20000, now + 20000, reach), null);
});

test('the earlier slices are read never past the reach', () => {
  const held = { from: now - 2 * H, to: now };
  assert.deepEqual(nextRead(held, now - 1.5 * H, now, reach), { until: held.from, hours: 2 });
  assert.equal(nextRead({ from: now - reach, to: now - 6 * H }, now - 7.5 * H, now - 6 * H, 2 * H), null);
});

test('the present is read again once stale, and a jump far off starts a new span', () => {
  assert.deepEqual(nextRead({ from: now - reach, to: now - 60000 }, now, now, reach), { until: null, hours: 1 });
  assert.deepEqual(nextRead({ from: now - 2 * H, to: now }, now - 5 * H, now, reach), { until: now - 4 * H, hours: 2 });
});

test('a read cut short is held from where to resume; reads that touch join, others replace', () => {
  const first = heldAfter(null, { since: now - 2 * H, until: now, nextUntil: now - H });
  assert.deepEqual(first, { from: now - H, to: now });
  assert.deepEqual(heldAfter(first, { since: now - 3 * H, until: now - H, nextUntil: null }), { from: now - 3 * H, to: now });
  assert.deepEqual(heldAfter(first, { since: now - 9 * H, until: now - 7 * H, nextUntil: null }), { from: now - 9 * H, to: now - 7 * H });
});

test('what lies far from the instant looked at is let go', () => {
  assert.deepEqual(trimmed({ from: now - 30 * H, to: now }, now), { from: now - HELD_MS, to: now });
  assert.equal(trimmed({ from: now - H, to: now }, now - 30 * H), null);
});

test('the present is caught up before older slices', () => {
  assert.deepEqual(nextRead({ from: now - 2 * H, to: now - 60000 }, now, now, reach), { until: null, hours: 1 });
});

test('the context of the reads is added by session and instant, then let go', () => {
  const into = new Map(), since = new Date(now).toISOString();
  addContext(into, null);
  addContext(into, { since, step_s: 300, sessions: [{ session_code: 'a', slots: [0, 2], tokens: [10, 30] }] });
  assert.deepEqual([...into.get('a')], [[now, 10], [now + 600000, 30]]);
  dropContext(into, now + 1);
  assert.deepEqual([...into.get('a')], [[now + 600000, 30]]);
  dropContext(into, now + H);
  assert.equal(into.size, 0);
});

test('after failed reads the next one waits longer each time, ten minutes at most', () => {
  assert.equal(retryDelay(1), 30000);
  assert.equal(retryDelay(3), 120000);
  assert.equal(retryDelay(20), 600000);
});

test('the whole day of the bar is read and held, slice after slice, nothing cut after ten hours', () => {
  let held = null;
  for (let reads = 0; reads < 40; reads++) {
    const read = nextRead(held, now, now, 26 * H);
    if (!read) break;
    const until = read.until ?? now;
    held = trimmed(heldAfter(held, { since: until - read.hours * H, until, nextUntil: null }), now);
  }
  assert.ok(held && held.from <= now - 24 * H, 'held back a day at least');
});
