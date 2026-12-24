import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  frameOfPoints, GLASS_BASE, messageOpacity, nodeOpacity, pickNearest, PICK_RADIUS, sideShade, signRadius, smoothstep, STRIPE_OPACITY, vividness,
} from '../../../web/js/network/network-forest-look-pure.js';
import {
  goldKind, participantsAt, threadAngle, threadNode, THREAD_OFFSET, TALK_MS,
} from '../../../web/js/network/network-forest-messages-pure.js';

test('the glass and its stripes keep the opacities of the approved page', () => {
  assert.equal(GLASS_BASE, 0.12);
  assert.equal(STRIPE_OPACITY, 0.3);
});

test('smoothstep is 0 below its edges, 1 above, and passes 0.5 in the middle', () => {
  assert.equal(smoothstep(27, 48, 0), 0);
  assert.equal(smoothstep(27, 48, 100), 1);
  assert.equal(smoothstep(0, 10, 5), 0.5);
});

test('the sign is between its two limits, and grows from near', () => {
  assert.equal(signRadius(true, 0), 7.5);
  assert.equal(signRadius(true, 1000), 18);
  assert.equal(signRadius(false, 0), 4);
  assert.equal(signRadius(false, 1000), 12);
  const near = signRadius(true, 0.5), far = signRadius(true, 0.2);
  assert.ok(near > far);
});

test('a side turned to the light is brighter than one turned away, and never below 0.3', () => {
  const lit = sideShade({ x: -1, y: 0 }, { x: -0.9, y: 0.4 });
  const dark = sideShade({ x: 1, y: 0 }, { x: 0.9, y: -0.4 });
  assert.ok(lit > dark);
  assert.ok(dark >= 0.3 - 1e-9 && lit <= 1 + 1e-9);
});

test('a message is vivid for half an hour, then pale, and never gone', () => {
  assert.equal(vividness(0), 1);
  assert.equal(vividness(10_000), 0);
  for (const age of [0, 10, 30, 60, 600]) {
    assert.ok(messageOpacity(age, true) > 0);
    assert.ok(messageOpacity(age, false) > 0);
  }
  assert.ok(messageOpacity(0, true) > messageOpacity(0, false), 'the line of the author is stronger');
  assert.ok(messageOpacity(0, false) > messageOpacity(120, false), 'the line fades with age');
});

test('a node is vivid, then pale, and never gone', () => {
  assert.ok(nodeOpacity(0) > nodeOpacity(600));
  assert.ok(nodeOpacity(600) > 0);
});

test('a pixel picks the nearest point within its radius, or nothing', () => {
  const points = [{ id: 'a', x: 10, y: 10 }, { id: 'b', x: 30, y: 10 }];
  assert.equal(pickNearest(points, 12, 11, PICK_RADIUS), 'a');
  assert.equal(pickNearest(points, 28, 10, PICK_RADIUS), 'b');
  assert.equal(pickNearest(points, 200, 200, PICK_RADIUS), null);
  assert.equal(pickNearest([], 0, 0, PICK_RADIUS), null);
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

test('the people of a message are those alive at its instant, not those who joined later', () => {
  const spans = new Map([
    ['early', { startMs: 0, endMs: 100 }],
    ['late', { startMs: 80, endMs: 200 }],
  ]);
  const spanOf = (/** @type {string} */ c) => spans.get(c);
  assert.deepEqual(participantsAt(['early', 'late', 'gone'], spanOf, 50), ['early']);
  assert.deepEqual(participantsAt(['early', 'late'], spanOf, 90), ['early', 'late']);
  assert.deepEqual(participantsAt(['early'], spanOf, 100), []);
});

test('the node of a discussion sits set off from the middle of its people, and is stable', () => {
  const places = [{ x: 0, z: 0 }, { x: 100, z: 0 }];
  const node = threadNode(places, 'thread-1');
  assert.ok(Math.abs(Math.hypot(node.x - 50, node.z) - THREAD_OFFSET) < 1e-6);
  assert.deepEqual(threadNode(places, 'thread-1'), node);
  assert.equal(threadNode([], 'thread-1'), null);
  assert.ok(threadAngle('a') !== threadAngle('b'));
});

test('only the human links are gold: full when present, pale when past, none for the others', () => {
  const now = Date.UTC(2026, 11, 24, 12, 0);
  assert.equal(goldKind({ human: false, at: now }, now), null);
  assert.equal(goldKind({ human: true, at: now - 60_000 }, now), 'present');
  assert.equal(goldKind({ human: true, at: now - TALK_MS - 60_000 }, now), 'past');
});
