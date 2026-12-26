import { test } from 'node:test';
import assert from 'node:assert/strict';
import { adoptPlaces, freeNear, keepPlaces, placesOfText, placesStep, placesToText, placingOf, scaleForestPlaces } from '../../../web/js/network/network-forest-kept-places-pure.js';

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

test('a failed read draws the places it gives but keeps none: the next read that works saves the same places, and only those', () => {
  const kept = new Map([['a', { x: 0, z: 0 }]]);
  const newcomers = [{ id: 'b', launcherId: 'a' }];
  const fallback = new Map([['b', { x: 900, z: 0 }]]);
  const failed = placesStep(kept, placingOf(true, 'failed'), newcomers, fallback, GAP);
  assert.ok(failed.shown.has('b'), 'drawn during the failure');
  assert.equal(failed.kept, kept, 'nothing kept during the failure');
  assert.equal(placesToText(failed.kept), placesToText(kept));
  const ok = placesStep(failed.kept, placingOf(true, 'ok'), newcomers, fallback, GAP);
  assert.equal(placesToText(ok.kept), placesToText(failed.shown), 'saved: the places given with the lives');
  assert.ok(ok.kept.has('b'));
});

test('without a crown or without lives, the kept places are drawn as they are', () => {
  const kept = new Map([['a', { x: 0, z: 0 }]]);
  const none = placesStep(kept, placingOf(true, 'none'), [{ id: 'b', launcherId: null }], new Map(), GAP);
  assert.equal(none.shown, kept);
  assert.equal(none.kept, kept);
  const noCrown = placesStep(kept, placingOf(false, 'ok'), [{ id: 'b', launcherId: null }], new Map(), GAP);
  assert.equal(noCrown.shown, kept);
  assert.equal(noCrown.kept, kept);
});

test('a column whose oldest life comes late keeps the place given to it under a later one', () => {
  const kept = new Map([['c', { x: 1, z: 2 }], ['z', { x: 9, z: 9 }]]);
  const out = adoptPlaces(kept, [['a', 'b', 'c'], ['z'], ['new']]);
  assert.deepEqual([...out], [['z', { x: 9, z: 9 }], ['a', { x: 1, z: 2 }]]);
  assert.equal(kept.size, 2, 'the places given are not changed in place');
});

test('compact Circuit coordinates are coherently dilated to Forest scale with spacing at least GAP', () => {
  const raw = new Map();
  for (let i = 0; i < 36; i++) {
    const a = i * 2.39996;
    const r = 45 * Math.sqrt(i + 1);
    raw.set(`s${i}`, { x: 100 + Math.cos(a) * r, z: -80 + Math.sin(a) * r });
  }
  const scaled = scaleForestPlaces(raw, 90);
  const pts = [...scaled.values()];
  const maxR = Math.max(...pts.map((p) => Math.hypot(p.x, p.z)));
  assert.ok(maxR >= 1800 && maxR <= 2200, `expected Forest radius 1800-2200, got ${maxR}`);
  let minD = Infinity;
  for (let i = 0; i < pts.length; i++) {
    for (let j = i + 1; j < pts.length; j++) minD = Math.min(minD, Math.hypot(pts[i].x - pts[j].x, pts[i].z - pts[j].z));
  }
  assert.ok(minD >= 90 - 1e-6, `expected spacing >= 90, got ${minD}`);
});

test('a compact park keeps a proportionate footprint while still reaching GAP spacing', () => {
  const raw = new Map([
    ['a', { x: 0, z: 0 }], ['b', { x: 30, z: 0 }], ['c', { x: 0, z: 30 }], ['d', { x: 30, z: 30 }],
  ]);
  const scaled = scaleForestPlaces(raw, 90);
  const pts = [...scaled.values()];
  const maxR = Math.max(...pts.map((p) => Math.hypot(p.x, p.z)));
  assert.ok(maxR < 500, `compact park should not stretch to 2000, got ${maxR}`);
  let minD = Infinity;
  for (let i = 0; i < pts.length; i++) {
    for (let j = i + 1; j < pts.length; j++) minD = Math.min(minD, Math.hypot(pts[i].x - pts[j].x, pts[i].z - pts[j].z));
  }
  assert.ok(minD >= 90 - 1e-6);
});
