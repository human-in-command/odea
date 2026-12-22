// GH #1458: the temporal stability of the island layout — settled sessions stay put, and glide only
// on a change of topology or when the new layout saves enough crossings and length.
// COMMAND: node --test tests/front/network/network-stability.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const {
  CROSSING_COST, IMPROVEMENT_THRESHOLD, anchoredPlaces, decideGlide, displacement, improvement, layoutCost,
  measureLines, segmentsCross,
} = await import(STATIC + 'js/network/network-stability-pure.js');

const line = (x1, y1, x2, y2, ends = []) => ({ x1, y1, x2, y2, ends });
const shape = (rootCount, streamCount) => ({ rootCount, streamCount });

test('two segments cross only when they really do, and never when they share an end', () => {
  assert.equal(segmentsCross(line(0, 0, 10, 10), line(0, 10, 10, 0)), true);
  assert.equal(segmentsCross(line(0, 0, 10, 0), line(0, 5, 10, 5)), false);
  assert.equal(segmentsCross(line(0, 0, 10, 10, ['a']), line(0, 10, 10, 0, ['a'])), false);
  assert.equal(segmentsCross(line(0, 0, 4, 4), line(6, 0, 10, 4)), false, 'far apart boxes');
});

test('the measure counts the crossings and the length; a crossing weighs heavier than a line', () => {
  const m = measureLines([line(0, 0, 10, 10), line(0, 10, 10, 0)]);
  assert.equal(m.crosses, 1);
  assert.ok(Math.abs(m.length - 2 * Math.hypot(10, 10)) < 1e-9);
  assert.equal(layoutCost({ crosses: 1, length: 0 }), CROSSING_COST);
});

test('the improvement is the share of the old cost saved, 0 for a free layout', () => {
  assert.equal(improvement(100, 70), 0.3);
  assert.equal(improvement(0, 0), 0);
});

test('a session that arrives alone does not move the settled ones', () => {
  const d = decideGlide({ previous: shape(1, 2), next: shape(1, 2), oldCost: 1000, newCost: 900 });
  assert.deepEqual(d, { glide: false, reason: 'stationary' });
  const previous = new Map([[1, { lx: 10, lz: 20 }], [2, { lx: -5, lz: 8 }]]);
  const next = new Map([[1, { lx: 12, lz: 21 }], [2, { lx: -6, lz: 9 }], [3, { lx: 40, lz: 0 }]]);
  const drawn = anchoredPlaces(previous, next, d.glide);
  assert.deepEqual(drawn.get(1), previous.get(1));
  assert.deepEqual(drawn.get(2), previous.get(2));
  assert.deepEqual(drawn.get(3), next.get(3), 'the arrival takes its slot');
  assert.deepEqual(displacement(previous, drawn), { maxDisplacement: 0, moved: 0 });
});

test('a new root or stream makes the settled sessions glide', () => {
  assert.deepEqual(decideGlide({ previous: shape(1, 2), next: shape(1, 3), oldCost: 10, newCost: 10 }), { glide: true, reason: 'topology' });
  assert.deepEqual(decideGlide({ previous: shape(1, 2), next: shape(2, 2), oldCost: 10, newCost: 10 }), { glide: true, reason: 'topology' });
});

test('the glide waits for the improvement threshold, and a cold layout always glides', () => {
  const justUnder = 1000 * (1 - IMPROVEMENT_THRESHOLD) + 1;
  assert.equal(decideGlide({ previous: shape(1, 2), next: shape(1, 2), oldCost: 1000, newCost: justUnder }).glide, false);
  assert.deepEqual(decideGlide({ previous: shape(1, 2), next: shape(1, 2), oldCost: 1000, newCost: 750 }), { glide: true, reason: 'improvement' });
  assert.deepEqual(decideGlide({ previous: null, next: shape(1, 2), oldCost: 0, newCost: 0 }), { glide: true, reason: 'cold' });
  assert.deepEqual(decideGlide({ previous: shape(1, 2), next: shape(1, 2), oldCost: 1, newCost: 1, forceCold: true }), { glide: true, reason: 'cold' });
});

test('with a glide, the new places are drawn and the displacement is measured', () => {
  const previous = new Map([[1, { lx: 0, lz: 0 }]]);
  const next = new Map([[1, { lx: 3, lz: 4 }], [2, { lx: 9, lz: 9 }]]);
  const drawn = anchoredPlaces(previous, next, true);
  assert.deepEqual([...drawn], [...next]);
  assert.deepEqual(displacement(previous, drawn), { maxDisplacement: 5, moved: 1 });
});
