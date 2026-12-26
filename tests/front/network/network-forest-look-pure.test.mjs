import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  focusStep, forestStepActive, frameOfPoints, pickNearest, PICK_RADIUS, viewShown,
} from '../../../web/js/network/network-forest-look-pure.js';

test('a pixel picks the nearest point within its radius, or nothing', () => {
  const points = [{ id: 'a', x: 10, y: 10 }, { id: 'b', x: 30, y: 10 }];
  assert.equal(pickNearest(points, 12, 11, PICK_RADIUS), 'a');
  assert.equal(pickNearest(points, 28, 10, PICK_RADIUS), 'b');
  assert.equal(pickNearest(points, 200, 200, PICK_RADIUS), null);
});

test('a frame centres the places and keeps the distance inside its limits', () => {
  assert.equal(frameOfPoints([]), null);
  const one = frameOfPoints([{ x: 100, z: -50 }]);
  assert.deepEqual([one.x, one.z], [100, -50]);
  assert.equal(one.d, 1300);
  const wide = frameOfPoints([{ x: -20000, z: 0 }, { x: 20000, z: 0 }]);
  assert.equal(wide.x, 0);
  assert.equal(wide.d, 7000);
});

test('the view draws and takes keys only while it is in the document and shown', () => {
  assert.equal(viewShown({ isConnected: true, offsetParent: {} }), true);
  assert.equal(viewShown({ isConnected: true, offsetParent: null }), false, 'hidden with its screen');
  assert.equal(viewShown({ isConnected: false, offsetParent: null }), false, 'detached from the page');
});

test('the focus eases toward its choice, and under less motion it is at its target at once', () => {
  assert.equal(focusStep(0, 1, 16, true), 1);
  assert.equal(focusStep(1, 0, 16, true), 0);
  const eased = focusStep(0, 1, 16, false);
  assert.ok(eased > 0 && eased < 1);
  assert.equal(focusStep(1, 1, 16, false), 1);
});

test('the render loop goes idle once all animations, camera motion, and updates settle', () => {
  const idle = { flying: false, framing: false, zooming: false, instantMoving: false, focusMoving: false, dosageMoving: false, dirty: false };
  assert.equal(forestStepActive(idle), false);
  for (const key of Object.keys(idle)) {
    assert.equal(forestStepActive({ ...idle, [key]: true }), true, `${key} keeps loop active`);
  }
});
