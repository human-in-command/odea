// the instant the forest looks at (network-forest-time-pure.js)
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { backed, barPart, played } from '../../../web/js/network/network-forest-time-pure.js';

const HOUR = 36e5, now = 1000 * HOUR;

test('going back stops at the reach, and coming forward stops at now', () => {
  assert.equal(backed(null, now, 60000, HOUR), now - 60000);
  assert.equal(backed(now - 60000, now, -120000, HOUR), null);
  assert.equal(backed(null, now, 9 * HOUR, 8 * HOUR), now - 8 * HOUR);
  assert.equal(backed(null, now, 500, HOUR), null, 'a hair from now is now');
});

test('play runs on to now, where it stops', () => {
  assert.deepEqual(played(now - 5000, now, 2000), { viewed: now - 3000, upTo: now - 3000 });
  assert.deepEqual(played(now - 5000, now, 60000), { viewed: null, upTo: now });
});

test('the cursor of the bar stands at the instant looked at', () => {
  assert.equal(barPart(now, now - HOUR, 4 * HOUR), 0.75);
  assert.equal(barPart(now, now - 9 * HOUR, 4 * HOUR), 0);
});


test('beyond eight hours, a turn goes further back or forward, as far as the bar', () => {
  const at = now - 12 * HOUR, turn = HOUR / 4;
  assert.equal(backed(at, now, turn, 24 * HOUR), at - turn);
  assert.equal(backed(at, now, -turn, 24 * HOUR), at + turn);
  assert.equal(backed(at, now, 20 * HOUR, 24 * HOUR), now - 24 * HOUR);
  assert.equal(backed(at, now, turn, 8 * HOUR), at, 'beyond the reach, a turn to the past never comes forward');
});
