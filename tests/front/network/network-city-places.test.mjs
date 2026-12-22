// where sessions stand in the city (network-city-places-pure.js): around who launched them,
// whatever they are doing, and an arrival or a departure only moves close neighbors.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { CITY_WIDTHS, cityWorkShare, seatCity } from '../../../web/js/network/network-city-places-pure.js';
import { G5 } from '../../../web/js/network/network-g5-pure.js';

let born = 0;
const session = (code, launcher = null) => ({ id: `s:${code}`, code, chain: code, launcher, started: ++born });
/** A lead, and `leaves` sessions it launched. */
const team = (code, leaves, launcher = null) => [session(code, launcher),
  ...Array.from({ length: leaves }, (_, i) => session(`${code}-${i}`, code))];

const PROJECT = [...team('po', 2), ...team('screens', 9, 'po'), ...team('server', 4, 'po'),
  ...team('solo', 3), session('alone-1'), session('alone-2')];

const seat = (sessions) => {
  const { m, R } = seatCity(sessions.map((s) => ({ ...s })));
  return { R, at: new Map(m.map((n) => [n.code, { x: n.lx, z: n.lz, rank: n.rank }])) };
};
const moved = (a, b) => [...a.at.keys()].filter((c) => b.at.has(c)
  && Math.hypot(a.at.get(c).x - b.at.get(c).x, a.at.get(c).z - b.at.get(c).z) > 1e-6);

test('the order of the read, the activity and the context move nobody', () => {
  const shuffled = PROJECT.map((_, i) => PROJECT[(i * 7) % PROJECT.length])
    .map((s, i) => ({ ...s, travaille: i % 2 === 0, pct: (i * 31) % 100 }));
  assert.deepEqual(seat(shuffled), seat(PROJECT));
});

test('every session has a place, and no two columns touch', () => {
  for (const sessions of [PROJECT, team('big', 60), [...team('a', 130), ...team('b', 135), ...team('c', 132)]]) {
    const { at, R } = seat(sessions);
    const places = [...at.values()];
    assert.equal(places.length, sessions.length);
    let nearest = Infinity;
    places.forEach((p, i) => {
      assert.ok(Math.hypot(p.x, p.z) <= R + 1e-6);
      for (const q of places.slice(i + 1)) nearest = Math.min(nearest, Math.hypot(p.x - q.x, p.z - q.z));
    });
    assert.ok(nearest > G5.rayonColonne * 2 * CITY_WIDTHS[2] + 10, `two sessions ${nearest} apart`);
  }
});

test('a team stands around its lead', () => {
  const { at } = seat(PROJECT);
  const lead = at.get('screens');
  for (let i = 0; i < 9; i++) {
    const own = Math.hypot(at.get(`screens-${i}`).x - lead.x, at.get(`screens-${i}`).z - lead.z);
    const other = Math.hypot(at.get(`screens-${i}`).x - at.get('server').x, at.get(`screens-${i}`).z - at.get('server').z);
    assert.ok(own < other, `screens-${i} is nearer to another lead`);
  }
});

test('the rank says who leads, and who leads leads', () => {
  const { at } = seat(PROJECT);
  assert.deepEqual(['po', 'screens', 'screens-0', 'alone-1'].map((c) => at.get(c).rank), [2, 1, 0, 0]);
});

test('a departure or an arrival inside a team moves no other team', () => {
  const before = seat(PROJECT);
  for (const after of [seat(PROJECT.filter((s) => s.code !== 'screens-3')), seat([...PROJECT, session('new', 'screens')])]) {
    const changed = moved(before, after);
    assert.ok(changed.every((c) => c.startsWith('screens-')), `moved: ${changed}`);
    assert.ok(changed.length <= 2, `moved: ${changed}`);
    assert.equal(after.R, before.R);
  }
});

test('the departure of a lone session moves few others', () => {
  const before = seat(PROJECT);
  assert.ok(moved(before, seat(PROJECT.filter((s) => s.code !== 'alone-1'))).length <= 2);
});

test('a loop of launchers still gives everyone a place', () => {
  const { at } = seat([session('a', 'b'), session('b', 'a'), session('c', 'c')]);
  assert.equal(at.size, 3);
});

test('the height says the work of the last hour, capped', () => {
  assert.equal(cityWorkShare([1800, 0, 0]), 0);
  assert.equal(cityWorkShare([0, 900, 450]), 50);
  assert.equal(cityWorkShare([1800, 1800]), 100);
  assert.equal(cityWorkShare(null), 0);
});
