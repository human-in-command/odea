import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  addZoom, approachInstant, bandShift, dragTurn, easeToFrame, easeToward, eyeOf, flyStep, HOME, hourCandidates, hourStep, hourTicks,
  levelOf, playedTo, rayToPlane, skyTarget, slideBy, wheelZoom, zoomAround, zoomStep,
} from '../../../web/js/network/network-forest-camera-pure.js';
import { PINCH_ZOOM, WHEEL_ZOOM_PER_PX } from '../../../web/js/network/network-view-gestures-pure.js';

const near = (a, b, eps = 1e-9) => assert.ok(Math.abs(a - b) <= eps, `${a} != ${b}`);
const camera = { az: 0, el: 19, d: 5700, x: 0, y: 1960, z: 0 };

test('the wheel zooms by the shared rate, clamped, and the trackpad pinch by its own', () => {
  near(wheelZoom(100, 0, false), 100 * WHEEL_ZOOM_PER_PX);
  near(wheelZoom(1000, 0, false), 240 * WHEEL_ZOOM_PER_PX);
  near(wheelZoom(3, 1, false), 96 * WHEEL_ZOOM_PER_PX);
  near(wheelZoom(10, 0, true), 10 * PINCH_ZOOM);
  near(wheelZoom(100, 0, true), 100 * WHEEL_ZOOM_PER_PX);
});

test('the zoom still to play is limited on both sides', () => {
  assert.equal(addZoom(1.5, 1), 1.6);
  assert.equal(addZoom(-1.5, -1), -1.6);
});

test('zoom stays between the nearest and the farthest distance', () => {
  assert.equal(zoomStep(420, 0, 16, 75).distance, 420);
  assert.equal(zoomStep(14000, 5, 16, 75).distance, 15000);
  assert.equal(zoomStep(1000, -5, 16, 75).distance, 420);
  assert.equal(zoomStep(1000, -5, 16, 75).left, 0);
});

test('zoom eases over its time and jumps when the motion is reduced', () => {
  const step = zoomStep(5000, 1, 16, 75);
  assert.ok(step.left > 0 && step.left < 1);
  assert.ok(step.distance > 5000, 'a positive zoom moves away');
  const jump = zoomStep(5000, 1, 16, 0);
  assert.equal(jump.left, 0);
  near(jump.distance, 5000 * Math.E, 1e-6);
});

test('a zoom toward a point keeps that point on the line of sight', () => {
  const pivot = { x: 1000, y: 2640, z: 0 };
  const next = zoomAround(camera, pivot, 0.5, levelOf(0));
  near(next.x - pivot.x, (camera.x - pivot.x) * 0.5);
  near(next.y - pivot.y, (camera.y - pivot.y) * 0.5);
  near(next.z - pivot.z, (camera.z - pivot.z) * 0.5);
});

test('a drag turns the view and keeps the tilt between its limits', () => {
  assert.equal(dragTurn(camera, 40, 0).az, -10);
  assert.equal(dragTurn(camera, 0, 1000).el, 85);
  assert.equal(dragTurn(camera, 0, -1000).el, 1);
});

test('a slide moves the view along the screen, not along the sight', () => {
  const moved = slideBy(camera, 100, 0, 1000);
  near(moved.x, -100 * (5700 / 1000) * 0.65);
  near(moved.z, 0);
  const up = slideBy(camera, 0, 100, 1000);
  near(up.y - camera.y, 100 * (5700 / 1000) * 0.65);
});

test('the eye sits at the distance of the target', () => {
  const e = eyeOf({ ...camera, az: 37, el: 50 });
  near(Math.hypot(e.x - camera.x, e.y - camera.y, e.z - camera.z), camera.d, 1e-6);
});

test('the focus is held in its band of the screen', () => {
  assert.equal(bandShift(0.5), 0);
  near(bandShift(0.05), 0.14 - 0.05);
  near(bandShift(0.9), 0.62 - 0.9);
});

test('a ray meets the plane ahead only', () => {
  assert.deepEqual(rayToPlane({ x: 0, y: 10, z: 0 }, { x: 0, y: -1, z: 0 }, 0), { x: 0, y: 0, z: 0 });
  assert.equal(rayToPlane({ x: 0, y: 10, z: 0 }, { x: 0, y: 1, z: 0 }, 0), null);
  assert.equal(rayToPlane({ x: 0, y: 10, z: 0 }, { x: 1, y: 0, z: 0 }, 0), null);
});

test('from above lifts the view, and a second press brings it back to the usual tilt', () => {
  const up = skyTarget(camera, 2640);
  assert.equal(up.el, 80);
  assert.equal(up.d, 5700);
  const back = skyTarget({ ...camera, el: 80 }, 2640);
  assert.equal(back.el, HOME.el);
});

test('the fly arrives on its target, at once with reduced motion', () => {
  const target = { el: 80, d: 2600, y: 2640 };
  const jump = flyStep(camera, target, 16, 0);
  assert.equal(jump.arrived, true);
  assert.equal(jump.camera.el, 80);
  const eased = flyStep(camera, target, 16, 130);
  assert.equal(eased.arrived, false);
  assert.ok(eased.camera.el > camera.el);
});

test('easing moves toward its target and jumps without a time constant', () => {
  assert.equal(easeToward(0, 10, 16, 0), 10);
  const next = easeToward(0, 10, 16, 70);
  assert.ok(next > 0 && next < 10);
});

test('the instant snaps onto its goal when it is near', () => {
  assert.equal(approachInstant(-100, -99.99, 16, 70), -99.99);
  assert.ok(approachInstant(-100, 0, 16, 70) > -100);
});

test('playing goes on to now and never past it', () => {
  near(playedTo(-1, 1000), -1 + 60 * 0.012);
  assert.equal(playedTo(-0.1, 1000), 0);
});

test('the hours are a step of minutes that makes room for their text', () => {
  assert.equal(hourStep(10), 5);
  assert.equal(hourStep(0.1), 120);
});

test('the hours to write run from before the bar to the instant', () => {
  const list = hourCandidates(-840, 0, 60);
  assert.equal(list[0], -1560);
  assert.equal(list.at(-1), 0);
});

test('the hours written on the left fall on the clock: at 18:01, 18:00 and then 17:30, never 18:01 nor 17:31', () => {
  const now = Date.UTC(2026, 11, 24, 18, 1);
  const list = hourCandidates(-840, 0, 30, now, 0);
  assert.equal(list.at(-1), -1);
  assert.equal(list.at(-2), -31);
  for (const t of list) assert.equal((now + t * 60000) % (30 * 60000), 0);
  const zoned = hourCandidates(-840, 0, 60, now, 3600000);
  assert.equal(zoned.at(-1), -1);
  for (const t of zoned) assert.equal((now + 3600000 + t * 60000) % 3600000, 0);
});

test('an hour that falls on the instant or on another is not written', () => {
  const screen = (minute) => 500 - minute;
  assert.deepEqual(hourTicks([-100, -60, -30, 0], screen, 500, 1000).map((t) => t.minute), [-100, -60, -30]);
  assert.deepEqual(hourTicks([-30, -25, -10], screen, 500, 1000).map((t) => t.minute), [-30]);
  assert.deepEqual(hourTicks([450], screen, 500, 1000), []);
});

test('a framing reaches its view, and the band moves the frame rather than fighting it', () => {
  const k = 0.001;
  const frame = { x: 10, y: 1000, z: -4, d: 2000 };
  const cam = { ...camera, x: 0, y: 3000, z: 0, d: 5700 };
  const at = 9000;
  let done = false;
  for (let i = 0; i < 4000 && !done; i++) {
    done = easeToFrame(cam, frame, 16, 130);
    const p = 0.5 - (at - cam.y) * k;
    const shift = bandShift(p);
    if (shift !== 0) {
      const dy = shift / k;
      if (done) cam.y += dy;
      else frame.y = cam.y + dy;
    }
  }
  assert.equal(done, true);
  const p = 0.5 - (at - cam.y) * k;
  assert.equal(bandShift(p), 0);
  near(cam.x, 10, 1);
  near(cam.d, 2000, 5);
});
