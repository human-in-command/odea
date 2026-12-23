// where sessions stand in the city (network-city-places-pure.js): around who launched them,
// whatever they are doing, and an arrival or a departure only moves close neighbors.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { markThen, cityWorkAt, CITY_WIDTHS, cityWorkShare, seatCity } from '../../../web/js/network/network-city-places-pure.js';
import { G5, projectRadius } from '../../../web/js/network/network-g5-pure.js';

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
  const far = (a, b) => Math.hypot(at.get(a).x - at.get(b).x, at.get(a).z - at.get(b).z);
  const near = Array.from({ length: 9 }, (_, i) => `screens-${i}`).filter((c) => far(c, 'screens') < far(c, 'server'));
  assert.ok(near.length >= 7, `only ${near.length} of 9 are nearer to their lead`);
});

test('the rank says who leads, and who leads leads', () => {
  const { at } = seat(PROJECT);
  assert.deepEqual(['po', 'screens', 'screens-0', 'alone-1'].map((c) => at.get(c).rank), [2, 1, 0, 0]);
});

test('a first launch or an arrival in a team moves nobody', () => {
  const before = seat(PROJECT);
  for (const launcher of ['alone-1', 'screens-3', 'screens', 'po']) {
    const after = seat([...PROJECT, session(`new-${launcher}`, launcher)]);
    assert.deepEqual(moved(before, after), [], launcher);
    assert.equal(after.R, before.R);
  }
});

test('the departure of a session that launched nobody moves few others', () => {
  const sessions = [...team('po', 2), ...[0, 1, 2, 3, 4].flatMap((i) => team(`t${i}`, 8, 'po')),
    ...Array.from({ length: 8 }, (_, i) => session(`lone-${i}`))];
  const before = seat(sessions), leaves = sessions.filter((s) => !sessions.some((x) => x.launcher === s.code));
  const counts = leaves.map((gone) => moved(before, seat(sessions.filter((s) => s !== gone))).length);
  const mean = counts.reduce((a, b) => a + b, 0) / counts.length;
  assert.ok(mean < sessions.length * 0.12, `a departure moves ${mean} of ${sessions.length}`);
});

test('the ground of a project stays near the size its sessions need', () => {
  for (const n of [13, 56, 75, 135]) {
    const { R } = seat(team('p', n - 1));
    assert.ok(R < projectRadius(n) * 1.7, `${n} sessions on a radius of ${R}, against ${projectRadius(n)}`);
  }
});

test('a loop of launchers still gives everyone a place', () => {
  const { at } = seat([session('a', 'b'), session('b', 'a'), session('c', 'c')]);
  assert.equal(at.size, 3);
});

test('the height says the work of the last hour, capped, without dropping at a half hour', () => {
  const half = 1_800_000, at = (share) => 10 * half + share * half;
  assert.equal(cityWorkShare([1800, 0, 0, 0], at(0)), 0);
  assert.equal(cityWorkShare([0, 900, 450], at(0)), 50);
  assert.equal(cityWorkShare([1800, 1800, 0], at(0)), 100);
  assert.equal(cityWorkShare(null, at(0)), 0);
  // twenty minutes of work in each half hour: the same height just before and just after one begins
  const before = cityWorkShare([1200, 1200, 1200], at(29 / 30)), after = cityWorkShare([1200, 1200, 1200, 0], at(1));
  assert.ok(Math.abs(before - after) < 4, `${before} then ${after}`);
});

test('a replayed instant gives the work of then: the half hours up to it', () => {
  const half = 1800 * 1000, now = 100 * half + half / 2;
  const series = [0, 299, 1200, 0, 0];
  assert.deepEqual(cityWorkAt(series, now, now), { pct: cityWorkShare(series, now), works: false });
  const then = cityWorkAt(series, now, 98 * half + 1);
  assert.deepEqual(then, { pct: cityWorkAt(series, now, 99 * half).pct, works: true });
  assert.ok(then.pct > 0);
  assert.deepEqual(cityWorkAt(series, now, 0), { pct: 0, works: false });
  assert.equal(cityWorkAt(series, now, 98 * half).works, false, 'less than five minutes is not work');
});

test('a replayed session is unborn before its start, unless its chain had already worked', () => {
  const half = 1800 * 1000, now = 100 * half + half / 2, later = new Date(99 * half).toISOString();
  const sessions = [{ started_at: later, work_half_hours: [0, 0, 0] }, { started_at: later, work_half_hours: [900, 0, 0] }];
  markThen(sessions, 99 * half, now);
  assert.deepEqual(sessions.map((s) => s.__then.unborn), [true, false]);
  markThen(sessions, null, now);
  assert.ok(sessions.every((s) => !('__then' in s)));
});

