import { test } from 'node:test';
import assert from 'node:assert/strict';

import { archOf, crossedRibbon, placeRings, riseOf, towerOfRing } from '../../../web/js/network/network-circuit-rings-pure.ts';

const towers = [{ id: 'a', x: 0, z: 0 }, { id: 'b', x: 30, z: 0 }, { id: 'c', x: 300, z: 40 }];
const wrote = (o) => new Map(Object.entries(o));

test('a ring hangs straight above the session that wrote the most', () => {
  const ring = placeRings([{ id: 't', ends: ['a', 'c'], wrote: wrote({ a: 2, c: 9 }) }], towers).get('t');
  assert.deepEqual([ring.on, ring.x, ring.z, riseOf(ring)], ['c', 300, 40, 0]);
});

test('a ring changes tower only for a session that wrote clearly more', () => {
  assert.equal(towerOfRing(['a', 'c'], wrote({ a: 10, c: 12 }), 'a'), 'a');
  assert.equal(towerOfRing(['a', 'c'], wrote({ a: 10, c: 16 }), 'a'), 'c');
  assert.equal(towerOfRing(['c'], wrote({ a: 10, c: 1 }), 'a'), 'c', 'the last one left the scene');
  assert.equal(towerOfRing(['c', 'a'], wrote({})), 'a', 'nobody wrote: always the same one');
});

test('rings that would touch hang at different heights, and keep them', () => {
  const threads = ['1', '2', '3'].map((id, i) => ({ id, ends: [i < 2 ? 'a' : 'b'], wrote: wrote({}) }));
  const first = placeRings(threads, towers);
  assert.deepEqual([...first.values()].map((r) => r.level).sort(), [0, 1, 2]);
  const left = placeRings(threads.slice(1), towers, first);
  assert.equal(left.get('2').level, first.get('2').level);
  assert.equal(left.get('3').level, first.get('3').level);
  assert.equal(placeRings([{ id: 'x', ends: ['gone'], wrote: wrote({}) }], towers).size, 0);
});

test('the arch leaves the human level and falls on the ring', () => {
  const arch = archOf({ x: 0, y: 200, z: 0 }, { x: 100, y: 50, z: 0 });
  assert.deepEqual([arch[0], arch.at(-1)], [{ x: 0, y: 200, z: 0 }, { x: 100, y: 50, z: 0 }]);
  assert.ok(200 - arch[3].y < arch[3].x / 4, 'level at first');
  assert.ok(100 - arch.at(-4).x < (arch.at(-4).y - 50) / 4, 'straight down at the end');
});

test('a wire that falls straight keeps a width from every side', () => {
  const v = crossedRibbon([{ x: 0, y: 10, z: 0 }, { x: 0, y: 0, z: 0 }], 1);
  assert.equal(v.length, 36);
  assert.ok(v.some((q, i) => i % 3 === 0 && q !== 0) && v.some((q, i) => i % 3 === 2 && q !== 0));
});
