// which names the city shows (network-labels-pure.js): from afar those who work or lead, from
// close every session and the active threads, and always what the pointer picks.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { CITY_CLOSE_PX, cityNamed, citySlot, headLevel, headNear, labelRankG5, platesLift } from '../../../web/js/network/network-labels-pure.js';

const far = CITY_CLOSE_PX - 1;

test('from afar only the sessions that work or lead are named, and no thread', () => {
  assert.equal(cityNamed({ radius: far }), false);
  assert.equal(cityNamed({ radius: far, working: true }), true);
  assert.equal(cityNamed({ radius: far, leads: true }), true);
  assert.equal(cityNamed({ radius: far, thread: true, active: true }), false);
});

test('from close every session is named, and the active threads', () => {
  assert.equal(cityNamed({ radius: CITY_CLOSE_PX }), true);
  assert.equal(cityNamed({ radius: CITY_CLOSE_PX, thread: true }), false);
  assert.equal(cityNamed({ radius: CITY_CLOSE_PX, thread: true, active: true }), true);
});

test('what the pointer picks is named from anywhere, and a lead comes before a worker', () => {
  assert.equal(cityNamed({ radius: far, thread: true, picked: true }), true);
  assert.ok(labelRankG5({ leads: true }) < labelRankG5({ working: true }));
  assert.ok(labelRankG5({ guard: true }) < labelRankG5({ leads: true }));
});

test('a name keeps its place while a rule allows it, and takes a looser rule before none', () => {
  const free = (...places) => (i) => places.includes(i);
  assert.equal(citySlot(4, null, [free(1, 2)]), 1);
  assert.equal(citySlot(4, 2, [free(1, 2)]), 2);
  assert.equal(citySlot(4, 3, [free(1, 2)]), 1);
  assert.equal(citySlot(4, 3, [free(), free(0, 3)]), 3);
  assert.equal(citySlot(4, 0, [free()]), -1);
});

test('a plate goes up over the one it would lie on, and the nearest keeps its place', () => {
  const at = (g, b) => ({ g, d: g + 100, h2: b - 20, b });
  assert.deepEqual(platesLift([at(0, 100), at(200, 100)]), [0, 0]);
  const plates = [at(0, 100), at(50, 110), at(20, 95)];
  const lifts = platesLift(plates);
  assert.equal(lifts[1], 0);
  const rects = plates.map((r, i) => ({ h2: r.h2 - lifts[i], b: r.b - lifts[i] })).sort((a, b) => a.b - b.b);
  for (let i = 1; i < rects.length; i++) assert.ok(rects[i - 1].b <= rects[i].h2);
});

test('the ornaments of a head come from close, leave a little further, and fade', () => {
  assert.equal(headNear(false, CITY_CLOSE_PX - 1), false);
  assert.equal(headNear(true, CITY_CLOSE_PX - 1), true);
  assert.equal(headNear(false, CITY_CLOSE_PX), true);
  assert.equal(headNear(true, CITY_CLOSE_PX - 2), false);
  assert.equal(headLevel(0, 1, 100), 0.5);
  assert.equal(headLevel(0.5, 1, 500), 1);
  assert.equal(headLevel(1, 0, 100), 0.5);
  assert.equal(headLevel(0.2, 0, 100), 0);
});
