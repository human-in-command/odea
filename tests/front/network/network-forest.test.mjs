import { test } from 'node:test';
import assert from 'node:assert/strict';
import { forestStem } from '../../../web/js/network/network-forest-pure.js';

const half = 30 * 60 * 1000, now = 100 * half + half;
// four half hours, the last one ending now
const at = now - 1;

test('a stem spans the period at a regular scale, resting half hours in one piece', () => {
  const stem = forestStem([0, 0, 0, 0], NaN, at);
  assert.equal(stem.length, 1);
  assert.equal(stem[0].from, 0);
  assert.equal(stem[0].to, 1);
  assert.equal(stem[0].lit, false);
});

test('a stem is lit from five minutes of work and thicker the more it worked', () => {
  const stem = forestStem([0, 0, 200, 1800], NaN, at);
  assert.deepEqual(stem.map((s) => s.lit), [false, false, false, true]);
  assert.ok(stem[3].share > stem[2].share && stem[2].share > 0);
});

test('a stem starts at the birth of its session, or where its chain first worked', () => {
  const born = 99 * half;
  assert.ok(forestStem([0, 0, 0, 0], born, at)[0].from > 0.4);
  assert.equal(forestStem([900, 0, 0, 0], born, at)[0].from, 0);
});

test('a replayed instant goes to the top and the hours slide down', () => {
  const whole = forestStem([900, 0, 0, 0], NaN, at), then = forestStem([900, 0, 0, 0], NaN, at, at - half);
  assert.equal(then.at(-1).to, 1);
  assert.ok(then[0].to < whole[0].to + 0.3 && then[0].from >= 0);
  assert.deepEqual(forestStem([0, 0], now, at, at - 2 * half), []);
  assert.deepEqual(forestStem([], NaN, at), []);
});

test('a stem shows the last eight hours of a longer period', () => {
  const day = Array(48).fill(0);
  day[0] = 1800;
  assert.ok(forestStem(day, NaN, at).every((s) => !s.lit), 'work older than eight hours is under the ground');
});

test('neighbor segments share their width where they meet', () => {
  const stem = forestStem([0, 900, 1800, 0], NaN, at);
  for (let i = 1; i < stem.length; i++) assert.equal(stem[i].below, stem[i - 1].above);
});

