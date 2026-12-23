import { test } from 'node:test';
import assert from 'node:assert/strict';
import { crownPlaces } from '../../../web/js/network/network-forest-places-pure.js';

const island = { repo: 'a', x: 1000, z: -500, R: 300 };
const session = (id, launcher = null, started = 0) => ({ id, code: `c${id}`, launcher, started, repo: 'a' });
const team = [session('1'), ...['2', '3', '4', '5'].map((id, i) => session(id, 'c1', i + 1))];

test('those a session launched stand around it, all on the ground of the project', () => {
  const at = crownPlaces(team, [island], []);
  assert.equal(at.size, team.length);
  for (const p of at.values()) assert.ok(Math.hypot(p.x - island.x, p.z - island.z) <= island.R);
  const middle = at.get('1');
  const reach = ['2', '3', '4', '5'].map((id) => Math.hypot(at.get(id).x - middle.x, at.get(id).z - middle.z));
  assert.ok(Math.max(...reach) - Math.min(...reach) < 1e-6, 'one circle');
});

test('a loop of launchers still seats everyone, and the same forest gives the same places', () => {
  const loop = [session('1', 'c2', 0), session('2', 'c1', 1)];
  assert.equal(crownPlaces(loop, [island], []).size, 2);
  const nets = [{ id: 't', ends: ['2', '5'] }];
  assert.deepEqual(crownPlaces(team, [island], nets), crownPlaces(team, [island], nets));
});
