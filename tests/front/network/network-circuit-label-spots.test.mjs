
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { TEAM_SPOTS, CIRCUIT_CLOSE_PX, HEAD_PX, airOf, boxesMeet, stemBox, towerBox, circuitSlot, headLevel, headNear, headScale, zoomedIn, TIE_PX, shiftInside, stepAside, tieOf, labelRankG5, platesLift } from '../../../web/js/network/network-labels-pure.ts';

const far = CIRCUIT_CLOSE_PX - 1;

test('a name keeps its place while a rule allows it, and takes a looser rule before none', () => {
  const free = (...places) => (i) => places.includes(i);
  assert.equal(circuitSlot(4, null, [free(1, 2)]), 1);
  assert.equal(circuitSlot(4, 2, [free(1, 2)]), 2);
  assert.equal(circuitSlot(4, 3, [free(1, 2)]), 1);
  assert.equal(circuitSlot(4, 3, [free(), free(0, 3)]), 3);
  assert.equal(circuitSlot(4, 0, [free()]), -1);
});

test('a plate goes up over the one it would lie on, and the nearest keeps its place', () => {
  const at = (g, b) => ({ g, d: g + 100, h2: b - 20, b });
  assert.deepEqual(platesLift([at(0, 100), at(200, 100)]), [0, 0]);
  const plates = [at(0, 100), at(50, 110), at(20, 95)];
  const lifts = platesLift(plates);
  assert.equal(lifts[1], 0);
  const rects = plates.map((r, i) => ({ h2: r.h2 - lifts[i], b: r.b - lifts[i] })).sort((a, b) => a.b - b.b);
  for (let i = 1; i < rects.length; i++) assert.ok(rects[i - 1].b <= rects[i].h2);
  const [up, down] = platesLift([at(20, 79), at(0, 100)]);
  assert.deepEqual([Math.round(up), down], [7, 0]);
  assert.deepEqual(platesLift([at(20, 72), at(0, 100)]), [0, 0]);
  const mixed = [at(0, 100), at(10, 96), at(10, 92)];
  assert.deepEqual(platesLift(mixed, 8, [false, true, false]), [0, 0, 20]);
});

test('the name of a team tries the middle of its arc, then both sides, and never the very ends', () => {
  assert.equal(TEAM_SPOTS[0], 0.5);
  assert.ok(TEAM_SPOTS.every((share, i) => share > 0 && share < 1 && (!i || Math.abs(share - 0.5) >= Math.abs(TEAM_SPOTS[i - 1] - 0.5) - 1e-9)));
});

test('the ornaments of a head come from close, leave a little further, and fade', () => {
  assert.equal(headNear(false, CIRCUIT_CLOSE_PX - 1), false);
  assert.equal(headNear(true, CIRCUIT_CLOSE_PX - 1), true);
  assert.equal(headNear(false, CIRCUIT_CLOSE_PX), true);
  assert.equal(headNear(true, CIRCUIT_CLOSE_PX - 2), false);
  assert.equal(headLevel(0, 1, 100), 0.5);
  assert.equal(headLevel(0.5, 1, 500), 1);
  assert.equal(headLevel(1, 0, 100), 0.5);
  assert.equal(headLevel(0.2, 0, 100), 0);
});

test('a head stays between its floor and its cap on screen', () => {
  assert.equal(2 * headScale(2), HEAD_PX.min);
  assert.equal(headScale(CIRCUIT_CLOSE_PX), 1);
  assert.equal(60 * headScale(60), HEAD_PX.max);
  assert.equal(headScale(60, Infinity), 1);
  assert.ok(HEAD_PX.max > CIRCUIT_CLOSE_PX);
});

test('the framing itself is never close; one notch nearer is', () => {
  assert.equal(zoomedIn(1000, 1000), false);
  assert.equal(zoomedIn(1000, 900), false);
  assert.equal(zoomedIn(1000, 800), true);
  assert.equal(zoomedIn(undefined, 800), true);
});

test('a stem leaves the name on the side of its column, longer for a name a row higher', () => {
  assert.deepEqual([0, 1, 2, 3].map((i) => tieOf(i, 20).side), ['down', 'left', 'right', 'up']);
  assert.equal(tieOf(0, 20).length, TIE_PX);
  assert.equal(tieOf(6, 20).length, TIE_PX + 22);
});

test('a label pushed out of the frame comes back against its edge', () => {
  assert.deepEqual(shiftInside({ g: -10, d: 50, h2: 0, b: 20 }, 4, 200, 40, 300), { dx: 14, dy: 40 });
  assert.deepEqual(shiftInside({ g: 180, d: 240, h2: 290, b: 310 }, 4, 200, 40, 300), { dx: -40, dy: -10 });
});

test('a label on a taken place steps under or over it', () => {
  const box = { g: 0, d: 10, h2: 100, b: 120 };
  assert.equal(stepAside(box, () => true).h2, 100);
  assert.equal(stepAside(box, (q) => q.h2 !== 100).h2, 122);
  assert.equal(stepAside(box, (q) => q.h2 < 100).h2, 78);
  assert.equal(stepAside(box, () => false), box);
  assert.equal(stepAside(box, (q) => q.g !== 0).g, 14);
});

test('the stem of a name runs from its side to its column, and is as real as the name', () => {
  const box = { g: 0, d: 100, h2: 50, b: 70 };
  assert.deepEqual(stemBox(box, tieOf(0, 20)), { g: 50, d: 50, h2: 70, b: 70 + TIE_PX });
  assert.deepEqual(stemBox(box, tieOf(1, 20)), { g: -TIE_PX, d: 0, h2: 60, b: 60 });
  assert.deepEqual(stemBox(box, tieOf(2, 20)), { g: 100, d: 100 + TIE_PX, h2: 60, b: 60 });
  assert.deepEqual(stemBox(box, tieOf(3, 20)), { g: 50, d: 50, h2: 50 - TIE_PX, b: 50 });
  assert.equal(boxesMeet(stemBox(box, tieOf(6, 20)), { g: 20, d: 90, h2: 75, b: 90 }), true);
});

test('a tower at work keeps all its height free of the names of others, one at rest its top', () => {
  const head = { x: 100, y: 200 }, foot = { x: 104, y: 400 };
  assert.deepEqual(towerBox(head, foot, 10, true), { g: 90, d: 114, h2: 190, b: 400 });
  assert.deepEqual(towerBox(head, foot, 10, false), { g: 90, d: 114, h2: 190, b: 210 });
  assert.equal(towerBox(head, { x: 100, y: 205 }, 10, false).b, 205);
});
