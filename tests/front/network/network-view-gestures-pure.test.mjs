import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  DRAG_TURN_DEG_PER_PX, PINCH_ZOOM, WHEEL_ZOOM_PER_PX, ZOOM_EASE_MS, motionMs,
} from '../../../web/js/network/network-view-gestures-pure.js';

test('the gesture constants are the approved ones', () => {
  assert.equal(WHEEL_ZOOM_PER_PX, 0.0018);
  assert.equal(PINCH_ZOOM, 0.006);
  assert.equal(ZOOM_EASE_MS, 75);
  assert.equal(DRAG_TURN_DEG_PER_PX, 0.25);
});

test('reduced motion plays no movement, the state at once', () => {
  assert.equal(motionMs(true, 75), 0);
  assert.equal(motionMs(false, 75), 75);
});
