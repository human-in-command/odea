import { test } from 'node:test';
import assert from 'node:assert/strict';

import { CIRCUIT_HELD, bodyOf, dropLight, dropOf, dropWidth, heldOf, shadeAt } from '../../../web/js/network/network-circuit-drop-pure.ts';

const way = [{ x: 0, y: 1, z: 0 }, { x: 200, y: 1, z: 0 }, { x: 200, y: 1, z: 200 }];
const xs = (s) => s.points.filter((_, i) => i % 3 === 0), zs = (s) => s.points.filter((_, i) => i % 3 === 2);

test('a drop is round in front, pointed behind, never wider than its track', () => {
  assert.equal(dropWidth(0), 0);
  for (let v = 0; v < 3; v += 0.01) assert.ok(dropWidth(v) >= 0 && dropWidth(v) <= 1 + 1e-9);
  assert.ok(dropWidth(0.1) > 0.8 && dropWidth(0.9) < 0.6 && dropWidth(2.6) < 0.01);
  assert.ok(dropLight(0.2) === 1 && dropLight(2) < 0.35 && dropLight(2.6) < 0.01);
});

test('the track darkens along the drop and takes its color back on both sides', () => {
  assert.ok(shadeAt(0.5) > 0.8);
  assert.ok(shadeAt(-1.3) === 0 && shadeAt(2.6) < 1e-9);
  assert.ok(shadeAt(-0.6) > 0 && shadeAt(-0.6) < shadeAt(0));
});

test('a drop follows its track, its trail behind it whichever way it goes', () => {
  const out = dropOf(way, 0.25, 1, 4), back = dropOf(way, 0.25, -1, 4);
  assert.ok(Math.abs(Math.max(...xs(out.drop)) - 100) < 1e-6 && Math.min(...xs(out.drop)) < 100 - bodyOf(4));
  assert.ok(Math.abs(Math.min(...xs(back.drop)) - 100) < 1e-6 && Math.max(...xs(back.drop)) > 100 + bodyOf(4));
  assert.ok(Math.max(...zs(out.drop).map(Math.abs)) <= 2 + 1e-9);
  assert.equal(out.drop.alphas.length, out.drop.points.length / 3);
});

test('nothing is drawn beyond the ends, nor on a way that is not one', () => {
  for (const head of [0, 1]) for (const heading of [1, -1]) {
    const { drop, shade } = dropOf(way, head, heading, 4);
    for (const s of [drop, shade]) assert.ok(s.points.every(Number.isFinite) && Math.min(...xs(s)) > -3 && Math.max(...zs(s)) < 203);
  }
  assert.equal(dropOf([way[0]], 0.5, 1, 4), null);
  assert.equal(dropOf([way[0], way[0]], 0.5, 1, 4), null);
});

test('a drop and its trail bend with the track, in both directions', () => {
  const way = [{ x: 0, y: 1, z: 0 }, { x: 40, y: 1, z: 0 }, { x: 40, y: 1, z: 60 }];
  const off = ([x, , z]) => Math.min(Math.hypot(x - Math.max(0, Math.min(40, x)), z), Math.hypot(x - 40, z - Math.max(0, Math.min(60, z))));
  for (const heading of [1, -1]) for (let head = 0; head <= 1; head += 0.1) {
    const { drop, shade } = dropOf(way, head, heading, 4);
    for (const { points } of [drop, shade]) for (let i = 0; i < points.length; i += 3) assert.ok(off(points.slice(i, i + 3)) <= 2.9, `${heading} ${head}`);
  }
});

test('a held light lies flat over its round, and its crown swells with the pulse', () => {
  const at = { x: 10, y: 1.3, z: -5 }, low = heldOf(at, 0), high = heldOf(at, 1);
  const radii = (s) => s.alphas.map((_, i) => Math.round(Math.hypot(s.points[3 * i] - at.x, s.points[3 * i + 2] - at.z) * 10) / 10);
  const span = (s) => [Math.min(...radii(s)), Math.max(...radii(s))];
  assert.deepEqual([span(low.hole), span(low.heart), span(low.crown), span(high.crown)],
    [[0, 6.7], [0, 4.9], [10.4, 17], [10.4, 23]], 'the ring of the track stays seen between them');
  assert.ok(high.hole.alphas.every((a) => a === 0.9) && high.heart.alphas.every((a) => a === 1));
  assert.deepEqual([low, high].map((l) => Math.max(...l.crown.alphas)), [0.45, 0.95]);
  assert.equal(Math.min(...high.crown.alphas), 0);
  for (const s of Object.values(high)) assert.ok(s.points.every((v, i) => (i % 3 === 1 ? v === 1.3 + 0.3 : Number.isFinite(v))));
  const cHigh = heldOf(at, 1, CIRCUIT_HELD, 48);
  assert.deepEqual([span(cHigh.hole), span(cHigh.heart), span(cHigh.crown)],
    [[0, 3], [0, 2.1], [4.8, 12.2]], 'Circuit held halo scales to 4.8 via');
  assert.equal(cHigh.crown.alphas.length, 48 * 6, '48-sided smooth Circuit held halo');
});
