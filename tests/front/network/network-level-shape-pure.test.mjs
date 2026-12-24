import { test } from 'node:test';
import assert from 'node:assert/strict';
import { levelSection, levelSides } from '../../../web/js/network/network-level-shape-pure.js';

const tip = (s) => Math.max(...s.points.map((p) => Math.hypot(p.x, p.y)));
const nearest = (s) => Math.min(...s.points.map((p) => Math.hypot(p.x, p.y)));

test('every outline has its tip at 1', () => {
  for (const level of ['standard', 'advanced', 'expert', 'max', 'basic']) {
    assert.ok(Math.abs(tip(levelSection(level)) - 1) < 1e-9, level);
  }
});

test('the lobes and the hollow of each level match the table within one point', () => {
  const table = { standard: [3, 29], advanced: [4, 29], expert: [6, 22], max: [8, 22] };
  for (const [level, [lobes, hollow]] of Object.entries(table)) {
    const s = levelSection(level);
    assert.equal(s.lobes, lobes, level);
    assert.ok(Math.abs(s.hollow * 100 - hollow) <= 1, `${level}: ${s.hollow * 100}`);
    assert.ok(nearest(s) < 1, level);
  }
});

test('basic and an unknown level give the circle, with no hollow', () => {
  for (const level of ['basic', 'unknown', null, undefined]) {
    const s = levelSection(level);
    assert.equal(s.lobes, 0);
    assert.equal(s.hollow, 0);
    assert.ok(s.points.every((p) => Math.abs(Math.hypot(p.x, p.y) - 1) < 1e-12));
  }
});

test('levelSides gives 0 for the circle and unknown levels, then 3, 4, 6, 8', () => {
  assert.equal(levelSides('basic'), 0);
  assert.equal(levelSides('unknown'), 0);
  assert.equal(levelSides(null), 0);
  assert.equal(levelSides('standard'), 3);
  assert.equal(levelSides('advanced'), 4);
  assert.equal(levelSides('expert'), 6);
  assert.equal(levelSides('max'), 8);
});
