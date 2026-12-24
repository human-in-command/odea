// where sessions and projects stand (network-places-pure.js): the sessions present decide,
// never the order they arrived in, and every one of them has a place, whatever their number.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { G5, layoutG5, projectRadius, sessionSpacing } from '../../../web/js/network/network-g5-pure.js';

const T0 = 1_000_000;
const project = (repo, n, from = 0) => Array.from({ length: n }, (_, i) => {
  const k = String(from + i).padStart(3, '0');
  return { id: `s:${repo}#${k}`, repo, started: 1000 + from + i, chain: `${repo}-${k}`, working: i % 3 === 0, pct: (i * 17) % 90 };
});
const lay = (sessions, memory = null, now) => layoutG5(
  { sessions, threads: [], humans: [{ id: 'h' }] }, { memory, now, glideMs: 0 });

/** The ground of a layout: where each session and each island stands. */
const ground = (d) => ({
  sessions: [...d.sessions].map(([id, p]) => [id, p.x, p.z]).sort((a, b) => String(a[0]).localeCompare(String(b[0]))),
  islands: d.islands.map((il) => [il.repo, il.x, il.z, il.R]).sort((a, b) => String(a[0]).localeCompare(String(b[0]))),
});

const SCENE = [...project('atlas', 40), ...project('borealis', 7), ...project('cirrus', 1)];

/** Reads the lists one after the other, each run gliding from the previous one. */
function follow(reads) {
  let d = null;
  reads.forEach((sessions, i) => { d = lay(sessions, d && d.memory, T0 + i * 10_000); });
  return d;
}

test('all at once, one by one, or out of order with departures: the same places at the end', () => {
  const atOnce = ground(lay(SCENE, null, T0));
  const oneByOne = follow(SCENE.map((_, i) => SCENE.slice(0, i + 1)));
  assert.deepEqual(ground(oneByOne), atOnce);
  const gone = [...project('atlas', 15, 100), ...project('dune', 5)];
  const shuffled = [...SCENE, ...gone].map((s, i, all) => all[(i * 29) % all.length]);
  const messy = follow([...shuffled.map((_, i) => shuffled.slice(0, i + 1)), SCENE]);
  assert.deepEqual(ground(messy), atOnce);
});

test('context and activity move nothing on the ground', () => {
  const later = SCENE.map((s) => ({ ...s, pct: (s.pct + 41) % 100, working: !s.working }));
  assert.deepEqual(ground(lay(later)), ground(lay(SCENE)));
});

for (const n of [135, 400]) {
  test(`${n} sessions in one project all have a place, apart from each other`, () => {
    const d = lay(project('atlas', n));
    const places = [...d.sessions.values()];
    assert.equal(places.length, n);
    const [il] = d.islands;
    assert.ok(Number.isFinite(il.R) && il.R > 0);
    let nearest = Infinity;
    places.forEach((p, i) => {
      assert.ok(Math.hypot(p.x - il.x, p.z - il.z) <= il.R);
      for (const q of places.slice(i + 1)) nearest = Math.min(nearest, Math.hypot(p.x - q.x, p.z - q.z));
    });
    assert.ok(nearest >= G5.columnRadius * 2 + G5.sessionGap / 2, `two sessions ${nearest} apart`);
  });
}

test('the radius of a project grows like the square root of its sessions', () => {
  for (const n of [1, 40, 400]) assert.equal(lay(project('atlas', n)).islands[0].R, projectRadius(1) * Math.sqrt(n));
});

test('neighbor projects keep the same air between them', () => {
  const d = lay(['atlas', 'borealis', 'cirrus', 'dune', 'ember', 'fjord'].flatMap((name, i) => project(name, 1 + i * 6)));
  for (const a of d.islands) {
    const nearest = Math.min(...d.islands.filter((b) => b !== a).map((b) => Math.hypot(a.x - b.x, a.z - b.z) - a.R - b.R));
    assert.ok(nearest > G5.islandGap - 1e-3 && nearest < G5.islandGap * 2, `${a.repo}: ${nearest}`);
  }
});

/** Where a session stands in its project, apart from where the project stands. */
const at = (d, s) => { const m = d.memory.sessions.get(s.id); return [m.lx, m.lz]; };

/** The share of the other sessions that stand elsewhere in `after`, and how far they went on average. */
function moved(before, after, others) {
  const trips = others.map((s) => {
    const [ax, az] = at(before, s), [bx, bz] = at(after, s);
    return Math.hypot(ax - bx, az - bz);
  }).filter((d) => d > 1e-6);
  return { share: trips.length / others.length, trip: trips.reduce((a, b) => a + b, 0) / (trips.length || 1) };
}

const mean = (values) => values.reduce((a, b) => a + b, 0) / values.length;

for (const n of [30, 60]) {
  test(`one departure among ${n}, or one arrival, moves a small share of the other sessions, not far`, () => {
    const list = project('atlas', n), full = lay(list);
    const departures = list.map((gone) => {
      const rest = list.filter((s) => s !== gone);
      return moved(full, lay(rest), rest);
    });
    const share = mean(departures.map((d) => d.share)), trip = mean(departures.map((d) => d.trip));
    assert.ok(share < 0.3, `a departure moves ${share} of the others`);
    assert.ok(trip < sessionSpacing() * 2.5, `over ${trip / sessionSpacing()} spacings`);
    const arrival = moved(full, lay(project('atlas', n + 1)), list);
    assert.ok(arrival.share < 0.3, `an arrival moves ${arrival.share} of the others`);
  });
}

test('the heir of a handoff takes the place of its predecessor', () => {
  const list = project('atlas', 41);
  // the heir has another identifier and keeps the chain and its start
  const heir = { ...list[7], id: 's:atlas#heir' };
  const relayed = lay(list.map((s, i) => (i === 7 ? heir : s))), before = lay(list);
  assert.deepEqual(at(relayed, heir), at(before, list[7]));
  assert.equal(moved(before, relayed, list.filter((_, i) => i !== 7)).share, 0);
});

test('many threads of one set of sessions line up without covering each other', () => {
  const sessions = project('atlas', 3);
  const threads = [1, 2, 3, 4].map((i) => ({ id: `t${i}`, msgs: i * 5, members: sessions.map((x) => x.id) }));
  const d = layoutG5({ sessions, threads, humans: [{ id: 'h' }] });
  const places = [...d.threads.values()];
  places.forEach((a, i) => {
    for (const b of places.slice(i + 1)) assert.ok(Math.hypot(a.x - b.x, a.z - b.z) >= a.r + b.r + G5.threadGap - 1e-6);
  });
});
