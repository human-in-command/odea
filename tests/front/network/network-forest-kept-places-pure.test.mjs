import { test } from 'node:test';
import assert from 'node:assert/strict';
import { freeNear, keepPlaces, placesOfText, placesToText, placingOf } from '../../../web/js/network/network-forest-kept-places-pure.js';

const GAP = 100;

test('a place once given does not move when a newcomer arrives', () => {
  const kept = new Map([['a', { x: 0, z: 0 }], ['b', { x: 300, z: 0 }]]);
  const out = keepPlaces(kept, [{ id: 'c', launcherId: null }], new Map([['c', { x: 900, z: 900 }]]), GAP);
  assert.deepEqual(out.get('a'), { x: 0, z: 0 });
  assert.deepEqual(out.get('b'), { x: 300, z: 0 });
  assert.deepEqual(out.get('c'), { x: 900, z: 900 });
});

test('a newcomer takes a free place near the one that launched it', () => {
  const kept = new Map([['a', { x: 0, z: 0 }]]);
  const out = keepPlaces(kept, [{ id: 'b', launcherId: 'a' }], new Map(), GAP);
  const b = out.get('b');
  assert.ok(b);
  assert.ok(Math.hypot(b.x, b.z) >= GAP - 1e-9 && Math.hypot(b.x, b.z) <= 8 * GAP + 1e-9);
});

test('a newcomer without a launcher or a crown place still gets a free place: every living column is drawn', () => {
  const kept = new Map([['a', { x: 0, z: 0 }]]);
  const out = keepPlaces(kept, [{ id: 'z', launcherId: 'missing' }], new Map(), GAP);
  const z = out.get('z');
  assert.ok(z);
  assert.ok(Math.hypot(z.x, z.z) >= GAP - 1e-9);
});

test('free places are found in rings, nearest first', () => {
  const placed = new Map([['a', { x: 0, z: 0 }]]);
  const at = freeNear({ x: 0, z: 0 }, placed, GAP);
  assert.ok(at);
  assert.ok(Math.abs(Math.hypot(at.x, at.z) - GAP) < 1e-9);
});

test('a crown place taken by another column is not given: the free place nearest to it is', () => {
  const kept = new Map([['a', { x: 0, z: 0 }]]);
  const out = keepPlaces(kept, [{ id: 'c', launcherId: null }], new Map([['c', { x: 30, z: 0 }]]), GAP);
  const c = out.get('c');
  assert.ok(c);
  for (const [id, p] of out) if (id !== 'c') assert.ok(Math.hypot(c.x - p.x, c.z - p.z) >= GAP - 1e-9);
  assert.deepEqual(keepPlaces(kept, [{ id: 'c', launcherId: null }], new Map([['c', { x: 30, z: 0 }]]), GAP).get('c'), c);
});

test('a crown place that is free is given as it is', () => {
  const kept = new Map([['a', { x: 0, z: 0 }]]);
  const out = keepPlaces(kept, [{ id: 'c', launcherId: null }], new Map([['c', { x: 0, z: 300 }]]), GAP);
  assert.deepEqual(out.get('c'), { x: 0, z: 300 });
});

test('places survive a text round trip, an unreadable text gives none', () => {
  const places = new Map([['a', { x: 1.5, z: -2 }]]);
  assert.deepEqual([...placesOfText(placesToText(places))], [...places]);
  assert.equal(placesOfText('not json').size, 0);
  assert.equal(placesOfText(null).size, 0);
  assert.equal(placesOfText('[["x", "nope", 1]]').size, 0);
});

test('no place is given before the crown and the lives have answered, and none is saved then', () => {
  assert.deepEqual(placingOf(false, 'none'), { give: false, save: false });
  assert.deepEqual(placingOf(true, 'none'), { give: false, save: false });
  assert.deepEqual(placingOf(false, 'ok'), { give: false, save: true });
  assert.deepEqual(placingOf(true, 'failed'), { give: true, save: false }, 'placed in memory after a failed read');
  assert.deepEqual(placingOf(true, 'ok'), { give: true, save: true });
});
