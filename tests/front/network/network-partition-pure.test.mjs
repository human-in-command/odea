import { test } from 'node:test';
import assert from 'node:assert/strict';

import { HOUR, MINUTE, NOW } from './network-temporal-fixtures.mjs';
import { axisOf } from '../../../web/js/network/network-temporal-pure.js';
import {
  archPath, frameOf, goldOf, lanesOf, launchPaths, lineAt, lineagePaths, riverPath, rowsOf, smoothed, ticksOf, timeAt, xOf,
} from '../../../web/js/network/network-partition-pure.js';

const axis = axisOf(24, NOW), wide = frameOf(1200), phone = frameOf(360);
const river = (key, level) => ({ key, value: new Float64Array(axis.count).fill(level) });
const numbers = (d) => d.match(/-?\d+(\.\d+)?/g).map(Number);
const ys = (d) => numbers(d).filter((_, i) => i % 2 === 1);

test('time runs from left to right, and a point gives back its instant', () => {
  for (const frame of [wide, phone]) {
    assert.equal(xOf(axis, frame, axis.startMs), frame.left);
    assert.equal(xOf(axis, frame, axis.endMs), frame.right);
    const at = NOW - 5 * HOUR;
    assert.ok(Math.abs(timeAt(axis, frame, xOf(axis, frame, at)) - at) < 1);
    assert.equal(timeAt(axis, frame, frame.left - 5), null);
    assert.equal(timeAt(axis, frame, xOf(axis, frame, NOW) + 2), null, 'nothing is known after now');
  }
});

test('the hours never crowd, on a phone as on a desk', () => {
  for (const hours of [6, 24, 168]) {
    for (const frame of [wide, phone]) {
      const a = axisOf(hours, NOW), xs = ticksOf(a, frame).map((t) => xOf(a, frame, t.atMs));
      assert.ok(xs.length >= 2, `${hours} h`);
      for (let i = 1; i < xs.length; i += 1) assert.ok(xs[i] - xs[i - 1] >= 44, `${hours} h, ${frame.width}: ${xs[i] - xs[i - 1]}`);
    }
  }
  assert.ok(ticksOf(axisOf(168, NOW), wide).every((t) => t.day));
});

test('the rivers share one scale, stay in their lane and never overlap', () => {
  for (const n of [1, 3, 5, 14, 30]) {
    for (const frame of [wide, phone]) {
      const projects = Array.from({ length: n }, (_, i) => river(`p${i}`, 8 / (i + 1)));
      const { lanes, height } = lanesOf(projects, frame, 600);
      const edges = lanes.map((l, i) => ys(riverPath(projects[i].value, axis, frame, l)));
      for (let i = 1; i < n; i += 1) assert.ok(Math.max(...edges[i - 1]) < Math.min(...edges[i]), `${n} rivers, ${frame.width}`);
      assert.ok(Math.min(...edges[0]) > 40);
      assert.ok(Math.max(...edges[n - 1]) < height);
      if (n > 1) assert.ok(Math.abs(lanes[0].half / lanes[1].half - Math.SQRT2) < 0.1);
    }
  }
  assert.deepEqual(lanesOf([], wide, 600).lanes, []);
  assert.equal(lanesOf([river('a', 0)], wide, 600).lanes[0].half, 0);
});

test('a river stops at now and never goes past a measured value', () => {
  const value = new Float64Array(axis.count);
  value[60] = 4;
  const lane = { key: 'a', y: 200, half: 40, nameY: 200 }, d = riverPath(value, axis, wide, lane);
  assert.ok(Math.max(...numbers(d).filter((_, i) => i % 2 === 0)) <= xOf(axis, wide, NOW) + 0.1);
  assert.ok(ys(d).every((y) => y >= 160 && y <= 240));
  assert.doesNotMatch(d, /NaN|Infinity/);
  assert.deepEqual(smoothed([0, 4, 0]), [1, 2, 1]);
});

test('gold drops once per step, down to the farthest river it reached, and not through the picture', () => {
  const lanes = [{ key: 'a', y: 100, half: 9, nameY: 100 }, { key: 'b', y: 200, half: 9, nameY: 200 }];
  const pulses = [{ step: 10, atMs: NOW - 5 * HOUR, count: 4, projects: ['a', 'b'] }, { step: 20, atMs: NOW - 4 * HOUR, count: 1, projects: ['a'] },
    { step: 30, atMs: NOW - 3 * HOUR, count: 1, projects: ['idle'] }];
  const { ribbon, drops, dots } = goldOf(pulses, axis, wide, lanes);
  assert.equal(ribbon.length, 3);
  assert.ok(ribbon[0].half > ribbon[1].half);
  assert.deepEqual(drops.match(/V[\d.]+/g), ['V200', 'V100']);
  assert.equal(dots.length, 3);
});

test('an arch bends to the side that has room', () => {
  const bend = (x) => numbers(archPath(x, 100, 200, wide))[2] - x;
  assert.ok(bend(400) > 0);
  assert.ok(bend(wide.right - 4) < 0);
});

const lineage = (id, over = {}) => ({ id, sessionId: 1, label: id, parent: null, depth: 0, spans: [{ startMs: NOW - 5 * HOUR, endMs: NOW }],
  value: new Float64Array(axis.count), humanAt: [], handoffs: [], ...over });

test('the lineages keep a readable line each, and the picture grows with them', () => {
  const few = rowsOf([lineage('a'), lineage('b', { depth: 9 })], wide, 600);
  assert.equal(few.height, 600);
  assert.ok(few.rows[1].indent < 60);
  const many = rowsOf(Array.from({ length: 46 }, (_, i) => lineage(`s${i}`)), phone, 480);
  assert.ok(many.height > 46 * 38);
  assert.ok(many.rows[1].nameY > many.rows[0].y, 'on a phone a name stands above its own line');
});

test('work has three thicknesses, and none is drawn after now', () => {
  const value = new Float64Array(axis.count);
  value[3] = 0.05; value[4] = 0.3; value[5] = 1.2; value[axis.count - 1] = 1;
  const { life, levels } = lineagePaths(lineage('a', { value }), axis, wide, 80);
  assert.deepEqual(levels.map((d) => (d.match(/M/g) || []).length), [1, 1, 2]);
  assert.match(life, /^M[\d.]+ 80H[\d.]+$/);
  assert.ok(levels[2].match(/H[\d.]+/g).every((h) => Number(h.slice(1)) <= xOf(axis, wide, NOW) + 0.1));
});

test('a launch is drawn only when it happened in the period', () => {
  const lines = [lineage('top'), lineage('kid', { parent: 'top' }), lineage('old', { parent: 'top', spans: [{ startMs: axis.startMs, endMs: NOW }] })];
  const { rows } = rowsOf(lines, wide, 600);
  assert.equal(launchPaths(lines, rows, axis, wide).match(/M/g).length, 1);
});

test('the pointer reads the nearest line, and none in the ribbon', () => {
  const lines = [{ y: 100 }, { y: 200 }];
  assert.equal(lineAt(lines, 140), lines[0]);
  assert.equal(lineAt(lines, 170), lines[1]);
  assert.equal(lineAt(lines, 20), null);
  assert.equal(lineAt([], 100), null);
});

test('the axis follows the clock of the viewer across midnight', () => {
  const days = ticksOf(axis, wide).filter((t) => t.day);
  assert.equal(days.length, 1);
  assert.equal(new Date(days[0].atMs).getHours(), 0);
  assert.equal(new Date(days[0].atMs + MINUTE).getMinutes(), 1);
});
