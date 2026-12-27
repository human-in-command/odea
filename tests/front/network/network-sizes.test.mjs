import { test } from 'node:test';
import assert from 'node:assert/strict';

import { CIRCUIT_HUMAN } from '../../../web/js/network/network-circuit-tracks-pure.js';
import {
  HUMAN_BASE_RADIUS,
  HUMAN_GUEST_BASE_RADIUS,
  HUMAN_MAX_RADIUS,
  humanRadius,
} from '../../../web/js/network/network-sizes-pure.js';

const RING_OUTER_FACTOR = 1.48 + 0.088;

test('humanRadius preserves mute and guest floors and grows monotonically with share', () => {
  assert.equal(humanRadius(0, false), HUMAN_BASE_RADIUS);
  assert.equal(humanRadius(0, true), HUMAN_GUEST_BASE_RADIUS);
  assert.ok(humanRadius(0.5, false) > humanRadius(0, false));
  assert.ok(humanRadius(1, false) > humanRadius(0.5, false));
  assert.equal(humanRadius(1, false), HUMAN_MAX_RADIUS);
  assert.equal(humanRadius(1, true), HUMAN_MAX_RADIUS);
});

test('humanRadius clamps out-of-range and non-finite shares', () => {
  assert.equal(humanRadius(-0.5, false), HUMAN_BASE_RADIUS);
  assert.equal(humanRadius(NaN, false), HUMAN_BASE_RADIUS);
  assert.equal(humanRadius(Infinity, false), HUMAN_BASE_RADIUS);
  assert.equal(humanRadius(2, false), HUMAN_MAX_RADIUS);
});

test('max human sphere and outer ring stay well inside the Circuit gold ground circle', () => {
  const footIn = CIRCUIT_HUMAN * 1.63;
  const maxOuterRing = humanRadius(1, false) * RING_OUTER_FACTOR;
  const maxGuestOuterRing = humanRadius(1, true) * RING_OUTER_FACTOR;
  assert.ok(maxOuterRing < footIn * 0.65, `outer ring ${maxOuterRing} too close to FOOT.in ${footIn}`);
  assert.ok(maxGuestOuterRing < footIn * 0.65, `guest outer ring ${maxGuestOuterRing} too close to FOOT.in ${footIn}`);
});
