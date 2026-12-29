
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { markThen, cityWorkAt, CITY_CUMULATIVE_SHARE, CITY_WIDTHS, cityWorkShare, families, seatCity, cityContextAt, cityContextShare, citySleepShare, cityWidth, writtenCounts } from '../../../web/js/network/network-city-places-pure.ts';
import { G5, projectRadius } from '../../../web/js/network/network-g5-pure.ts';

let born = 0;
const session = (code, launcher = null) => ({ id: `s:${code}`, code, chain: code, launcher, started: ++born });
const team = (code, leaves, launcher = null) => [session(code, launcher),
  ...Array.from({ length: leaves }, (_, i) => session(`${code}-${i}`, code))];

const PROJECT = [...team('po', 2), ...team('screens', 9, 'po'), ...team('server', 4, 'po'),
  ...team('solo', 3), session('alone-1'), session('alone-2')];

const seat = (sessions, before) => {
  const { m, R, kept, groves } = seatCity(sessions.map((s) => ({ ...s })), G5, before?.kept);
  return { R, kept, groves, at: new Map(m.map((n) => [n.code, { x: n.lx, z: n.lz, rank: n.rank }])) };
};
const moved = (a, b) => [...a.at.keys()].filter((c) => b.at.has(c)
  && Math.hypot(a.at.get(c).x - b.at.get(c).x, a.at.get(c).z - b.at.get(c).z) > 1e-6);

test('the order of the read, the activity and the context move nobody', () => {
  const shuffled = PROJECT.map((_, i) => PROJECT[(i * 7) % PROJECT.length])
    .map((s, i) => ({ ...s, working: i % 2 === 0, pct: (i * 31) % 100 }));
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
    assert.ok(nearest > G5.columnRadius * 2 * CITY_WIDTHS[2] + 10, `two sessions ${nearest} apart`);
  }
});

test('a team stands around its lead', () => {
  const { at } = seat([...team('po', 2), ...team('screens', 9, 'po'), ...team('solo', 12), ...team('far', 20)]);
  const to = (codes) => codes.reduce((a, c) => a + Math.hypot(at.get(c).x - at.get('screens').x, at.get(c).z - at.get('screens').z), 0) / codes.length;
  const own = to(Array.from({ length: 9 }, (_, i) => `screens-${i}`)), all = to([...at.keys()]);
  assert.ok(own < all * 0.85, `its team ${own} from it, everyone ${all}`);
});

test('the sessions of a project take most of its ground', () => {
  const { at, R } = seat([...team('po', 56), ...team('other', 12), ...team('third', 8)]);
  const far = [...at.values()].map((p) => Math.hypot(p.x, p.z) / R).sort((a, b) => a - b);
  assert.ok(far[Math.floor(far.length * 0.9)] > 0.7, `nine of ten within ${far[Math.floor(far.length * 0.9)]}`);
});

test('the teams say where their lights lie, inside the ground', () => {
  const { groves, R } = seat(PROJECT);
  const lit = groves.find((g) => g.ids.includes('s:screens'));
  assert.ok(lit && lit.ids.includes('s:screens-4'));
  for (const g of groves) assert.ok(Math.hypot(g.x, g.z) + g.r <= R + 1e-6 || g.r <= 60);
});

test('the rank says who leads, and who leads leads', () => {
  const { at } = seat(PROJECT);
  assert.deepEqual(['po', 'screens', 'screens-0', 'alone-1'].map((c) => at.get(c).rank), [2, 1, 0, 0]);
});

test('a first launch or an arrival in a team moves nobody', () => {
  const before = seat(PROJECT);
  for (const launcher of ['alone-1', 'screens-3', 'screens', 'po']) {
    const newcomer = [...PROJECT, session(`new-${launcher}`, launcher)];
    for (const after of [seat(newcomer), seat(newcomer, before)]) {
      assert.deepEqual(moved(before, after), [], launcher);
      assert.equal(after.R, before.R);
    }
  }
});

test('a departure, or a lead that ends, leaves its seat empty and moves nobody', () => {
  const before = seat(PROJECT);
  for (const gone of ['screens-2', 'screens', 'po', 'alone-1']) {
    const after = seat(PROJECT.filter((s) => s.code !== gone)
      .map((s) => (s.launcher === gone ? { ...s, launcher: null } : s)), before);
    assert.deepEqual(moved(before, after), [], gone);
    const next = seat([...PROJECT.filter((s) => s.code !== gone), session('later')], after);
    const left = before.at.get(gone), took = next.at.get('later');
    assert.ok(Math.hypot(left.x - took.x, left.z - took.z) > 1, `${gone}: its seat was given away`);
  }
});

test('a ground that grows keeps everyone and gains cells at its edge', () => {
  const sessions = team('po', 30);
  let now = seat(sessions);
  const first = now, R = now.R;
  for (let i = 0; i < 200; i++) {
    sessions.push(session(`late-${i}`, i % 3 ? 'po' : null));
    const after = seat(sessions, now);
    assert.deepEqual(moved(now, after), [], `late-${i}`);
    assert.ok(after.R >= now.R);
    now = after;
  }
  assert.ok(now.R > R * 1.5 && moved(first, now).length === 0);
  assert.equal(new Set([...now.at.values()].map((p) => `${p.x.toFixed(1)},${p.z.toFixed(1)}`)).size, sessions.length);
});

test('the ground of a project stays near the size its sessions need', () => {
  for (const n of [13, 56, 75, 135]) {
    const { R } = seat(team('p', n - 1));
    assert.ok(R < projectRadius(n) * 2.4, `${n} sessions on a radius of ${R}, against ${projectRadius(n)}`);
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


test('seven days of renewal on a page never reloaded: a full ground takes back the seats of those gone', () => {
  let live = team('po', 40), now = seat(live);
  const first = now.R;
  for (let day = 0; day < 7; day++) {
    for (let i = 0; i < 40; i++) {
      live = [live[0], ...live.slice(2), session(`d${day}-${i}`, 'po')];
      const after = seat(live, now);
      assert.deepEqual(moved(now, after), [], `day ${day}, ${i}`);
      now = after;
    }
  }
  assert.ok(now.R < first * 1.35, `the ground grew from ${first} to ${now.R}`);
});

test('a session of the period keeps its seat on a full ground, ended or not', () => {
  const sessions = team('po', 12);
  let now = seat(sessions);
  const first = now;
  for (let i = 0; i < 60; i++) {
    sessions.push(session(`more-${i}`, 'po'));
    now = seat(sessions, now);
  }
  assert.deepEqual(moved(first, now), []);
});

test('a column is as tall as the context of its session, the same for every model', () => {
  assert.equal(cityContextShare(150_000), 50);
  assert.equal(cityContextShare(900_000), 100);
  assert.equal(cityContextShare(null), 0);
  assert.equal(cityContextShare(900_000, 'fill'), 100);
  assert.equal(cityContextShare(900_000, 'cumulative'), CITY_CUMULATIVE_SHARE);
  assert.equal(cityContextShare(2_253_319, 'cumulative'), CITY_CUMULATIVE_SHARE);
  assert.equal(cityContextShare(0, 'cumulative'), 0);
  assert.equal(cityContextShare(null, 'cumulative'), 0);
});

test('a hibernated column is low, a little taller for a longer note', () => {
  assert.equal(citySleepShare(null), 4);
  assert.equal(citySleepShare(1e6), 18);
  assert.ok(citySleepShare(1e6) < cityContextShare(60_000));
});

test('in the past a column has the last context known by then, none without the past contexts', () => {
  const half = 30 * 60 * 1000, now = 10 * half + 1000, halfHours = [30_000, null, 60_000, 90_000];
  assert.equal(cityContextAt(halfHours, now, now), 30);
  assert.equal(cityContextAt(halfHours, now, 9 * half + 5), 20);
  assert.equal(cityContextAt(halfHours, now, 8 * half + 5), 10);
  assert.equal(cityContextAt(halfHours, now, now, 'cumulative'), CITY_CUMULATIVE_SHARE);
  assert.equal(cityContextAt(undefined, now, now), null);
});

test('a tower widens with the open threads its session wrote in', () => {
  const thread = (state, ...who) => ({ state, sessions: who.map(([code, messages]) => ({ code, messages })) });
  const counts = writtenCounts([thread('open', ['a', 2], ['old', 1], ['b', 0]), thread('open', ['b', 1]),
    thread('closed', ['a', 5])], (code) => (code === 'old' ? 'a' : code));
  assert.deepEqual([...counts], [['a', 1], ['b', 1]]);
  assert.ok(Math.abs(cityWidth(3) / cityWidth(0) - 1.4) < 1e-9);
  assert.equal(cityWidth(1e9) / cityWidth(0), 2.5);
});

test('families indexes handoffCodes so children stay attached after a lead handoff', () => {
  const lead = { id: 's:lead-2', code: 'lead-2', handoffCodes: ['lead-1'], launcher: null, started: 1 };
  const dev = { id: 's:dev', code: 'dev-1', launcher: 'lead-1', started: 2 };
  const { turns, parent } = families([lead, dev]);
  assert.equal(parent.get(dev), lead);
  assert.deepEqual(turns, [lead, dev]);
});
