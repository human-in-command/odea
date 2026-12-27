import { test } from 'node:test';
import assert from 'node:assert/strict';
import { heldAfter, retryDelay } from '../../../web/js/network/network-temporal-history-pure.js';

const H = 3600000, now = 100 * H;

test('a read cut short is held from where to resume; reads that touch join, others replace', () => {
  const first = heldAfter(null, { since: now - 2 * H, until: now, nextUntil: now - H });
  assert.deepEqual(first, { from: now - H, to: now });
  assert.deepEqual(heldAfter(first, { since: now - 3 * H, until: now - H, nextUntil: null }), { from: now - 3 * H, to: now });
  assert.deepEqual(heldAfter(first, { since: now - 9 * H, until: now - 7 * H, nextUntil: null }), { from: now - 9 * H, to: now - 7 * H });
});

test('after failed reads the next one waits longer each time, ten minutes at most', () => {
  assert.equal(retryDelay(1), 30000);
  assert.equal(retryDelay(3), 120000);
  assert.equal(retryDelay(20), 600000);
});
