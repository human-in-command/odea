import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  frameOfPoints, GLASS_BASE, pickNearest, PICK_RADIUS, sideShade, smoothstep, STRIPE_OPACITY,
} from '../../../web/js/network/network-forest-look-pure.js';

test('the glass and its stripes keep the opacities of the approved page', () => {
  assert.equal(GLASS_BASE, 0.12);
  assert.equal(STRIPE_OPACITY, 0.3);
});

test('smoothstep is 0 below its edges, 1 above, and passes 0.5 in the middle', () => {
  assert.equal(smoothstep(27, 48, 0), 0);
  assert.equal(smoothstep(27, 48, 100), 1);
  assert.equal(smoothstep(0, 10, 5), 0.5);
});

test('a side turned to the light is brighter than one turned away, and never below 0.3', () => {
  const lit = sideShade({ x: -1, y: 0 }, { x: -0.9, y: 0.4 });
  const dark = sideShade({ x: 1, y: 0 }, { x: 0.9, y: -0.4 });
  assert.ok(lit > dark);
  assert.ok(dark >= 0.3 - 1e-9 && lit <= 1 + 1e-9);
});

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
