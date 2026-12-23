// who launched whom in the city (network-city-lineage-pure.js).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { inTheAir, launchersOf, lineOf, newborn } from '../../../web/js/network/network-city-lineage-pure.js';

const sessions = new Map([
  ['root', { code: 'r2', handoff_codes: ['r1'] }],
  ['a', { code: 'a', launcher_code: 'r1' }],
  ['b', { code: 'b', live_launcher_code: 'a' }],
  ['c', { code: 'c', launcher_code: 'a' }],
  ['d', { code: 'd', launcher_code: 'b' }],
]);

test('the line of a session goes up to the first of its chain, and down one step', () => {
  const launchers = launchersOf(sessions);
  assert.deepEqual(lineOf('a', launchers), [['root', 'a'], ['a', 'b'], ['a', 'c']]);
  assert.deepEqual(lineOf('d', launchers), [['b', 'd'], ['a', 'b'], ['root', 'a']]);
  assert.deepEqual(lineOf('x', launchers), []);
  assert.equal(lineOf('a', new Map([['a', 'b'], ['b', 'a']])).length, 1);
});

test('a session is born in its first minutes', () => {
  const now = Date.parse('2026-12-23T12:00:00Z');
  assert.ok(newborn({ started_at: '2026-12-23T11:59:00Z' }, now));
  assert.ok(!newborn({ started_at: '2026-12-23T11:00:00Z' }, now));
  assert.ok(!newborn({}, now));
});

test('a link in the air starts and ends at the heads and passes over', () => {
  const points = inTheAir({ x: 0, y: 40, z: 0 }, { x: 100, y: 80, z: 0 }, 260);
  assert.deepEqual([points[0].y, points.at(-1).y], [40, 80]);
  assert.equal(points[12].y, 260);
});
