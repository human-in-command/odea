import { test } from 'node:test';
import assert from 'node:assert/strict';
import { lensDepth } from '../../../web/js/network/network-forest-pure.js';

const H = 3600000, now = 100 * H, reach = 8 * H;
const room = (at, from) => Math.abs(lensDepth(from, at, now, reach) - lensDepth(from + H / 2, at, now, reach));

test('everything shown stays in view: the present at the top, the far end at the bottom', () => {
  for (const at of [now, now - 3 * H, now - reach]) {
    assert.equal(lensDepth(now, at, now, reach), 0);
    assert.equal(lensDepth(now - reach, at, now, reach), 1);
  }
});

test('the half hour looked at is larger than the same half hour far from the lens', () => {
  assert.ok(room(now - 3 * H, now - 3.25 * H) > 2 * room(now - 3 * H, now - 7 * H));
  assert.ok(room(now - 3 * H, now - 3.25 * H) > 2 * room(now - 3 * H, now - 0.5 * H));
});
