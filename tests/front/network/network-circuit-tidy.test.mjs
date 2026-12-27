import test from 'node:test';
import assert from 'node:assert/strict';
import { TIMING, eased, fadeAt, glideAt, glideClock, glidePlan, islandSessionsForTidy, lookingClose, noteSharing, pending, sharingOf, stepClock, tidyDue } from '../../../web/js/network/network-circuit-tidy-pure.js';
import { planCity, tidyProjects } from '../../../web/js/network/network-city-plan-pure.js';
import { layoutProjectRadial } from '../../../web/js/network/network-circuit-layout-pure.js';
import { G5 } from '../../../web/js/network/network-g5-measures-pure.js';

const session = (i) => ({ id: `s:${i}`, code: `${i}`, chain: `${i}`, launcher: i ? '0' : null, started: i + 1 });
const day = (n = 24) => Array.from({ length: n }, (_, i) => session(i));
const NETS = Array.from({ length: 8 }, (_, i) => ({ id: `t${i}`, ends: [`s:${i + 1}`, `s:${i + 13}`] }));
const filled = (members) => members.reduce((kept, _, i) => planCity(members.slice(0, i + 1).map((s) => ({ ...s })), G5, kept).kept, undefined);

const sessionsOf = (ids) => ids.map((id) => ({ id, repo: 'atlas' }));
const tidyings = (arrivals) => {
  const p = pending(), out = [];
  noteSharing(p, sharingOf([], []), 0);
  for (let now = 500, n = 0; now <= 200_000; now += 500) {
    if (arrivals[n] !== undefined && now >= arrivals[n]) noteSharing(p, sharingOf(sessionsOf(Array.from({ length: ++n }, (_, i) => `s:${i}`)), []), now);
    if (tidyDue(p, now)) { p.since = null; out.push(now); }
  }
  return out;
};

test('changes close together make one tidying, 30 seconds at most', () => {
  assert.deepEqual(tidyings([1000]), [6000]);
  assert.deepEqual(tidyings([1000, 3000, 5000]), [10_000]);
  assert.equal(tidyings(Array.from({ length: 10 }, (_, i) => 1000 + i * 4000)).length, 2);
  assert.equal(tidyings(Array.from({ length: 20 }, (_, i) => 1000 + i * 4000))[0], 31_000);
});

test('only arrivals, departures, projects and shared threads count', () => {
  const two = sessionsOf(['s:0', 's:1']), sig = sharingOf(two, []);
  assert.equal(sharingOf(two.map((s) => ({ ...s, working: true, pct: 80 })), [{ ends: ['s:0', 'me'] }]), sig);
  assert.notEqual(sharingOf(two, [{ ends: ['s:0', 's:1'] }]), sig);
  assert.notEqual(sharingOf([two[0]], []), sig);
  assert.notEqual(sharingOf([two[0], { id: 's:1', repo: 'boreal' }], []), sig);
  const p = pending();
  assert.equal(noteSharing(p, sig, 0), false);
  assert.equal(tidyDue(p, 100_000), false, 'what stands at load is not tidied');
});

const run = (clock, ms, looked) => {
  for (let t = 0; t < ms; t += 16) stepClock(clock, 16, looked);
  return eased(clock);
};

test('a glide takes about 7 seconds with a soft start and end', () => {
  const clock = glideClock();
  assert.ok(run(clock, 700, false) < 0.02);
  assert.ok(run(clock, 6000, false) < 1);
  assert.equal(run(clock, 1000, false), 1);
});

test('under a look the glide stops within 0.3 s, and starts again a second after', () => {
  const clock = glideClock();
  run(clock, 3000, false);
  const stopped = run(clock, TIMING.STOP + 16, true);
  assert.equal(clock.speed, 0);
  assert.equal(run(clock, 5000, true), stopped);
  assert.equal(run(clock, TIMING.RESUME - 32, false), stopped);
  assert.ok(run(clock, 500, false) > stopped);
  const fresh = glideClock();
  assert.equal(run(fresh, 2000, true), 0, 'a look before the start holds it');
});

const laid = (a, b, points) => ({ sig: `${a[0]}@${a[1]} ${b[0]}@${b[1]}`, pad: null, cells: [], tracks: [{ net: 't', end: a[0], points }] });
const xz = (x, z) => ({ x, z });

const points = (scene) => scene.board.get('t').tracks[0].points;
const still = () => xz(0, 0);

test('a track bends with its two ends, and its round goes from the old spot to the new', () => {
  const was = new Map([['t', { ...laid(['a', 0], ['b', 0], [xz(0, 0), xz(100, 0)]), spot: 0.2 }]]);
  const now = new Map([['t', { ...laid(['a', 1], ['b', 0], [xz(0, 40), xz(100, 0)]), spot: 0.6 }]]);
  const plan = glidePlan(was, now, (end) => (end === 'a' ? xz(0, 40) : xz(0, 0)));
  assert.deepEqual(plan.map((p) => p.phase), ['kept']);
  assert.deepEqual(points(glideAt(plan, 0.5)), [xz(0, 20), xz(100, 0)]);
  assert.deepEqual(points(glideAt(plan, 1)), now.get('t').tracks[0].points);
  assert.deepEqual(points(glideAt(plan, 0)), was.get('t').tracks[0].points);
  assert.deepEqual(glideAt(plan, 0).hubs.get('t'), xz(20, 0));
  assert.equal(glideAt(plan, 0.5).board.get('t').spot, 0.4);
  assert.deepEqual(glideAt(plan, 1).hubs.get('t'), glideAt(plan, 1).ways.get('t|a').at(-1));
});

test('where the way changes, the old track and its round fade out as the new ones fade in', () => {
  const was = new Map([['t', laid(['a', 0], ['b', 0], [xz(0, 0), xz(100, 0)])]]);
  const now = new Map([['t', laid(['a', 0], ['b', 0], [xz(0, 0), xz(0, 80), xz(100, 80), xz(100, 0)])]]);
  const plan = glidePlan(was, now, still);
  assert.deepEqual(plan.map((p) => p.phase), ['old', 'new']);
  assert.deepEqual([plan[0].hubFrom, plan[1].hubFrom], [xz(50, 0), xz(50, 80)]);
  assert.deepEqual([fadeAt(0.2), fadeAt(0.5), fadeAt(0.8)].map((f) => Math.round(f * 100) / 100), [0, 0.5, 1]);
  assert.deepEqual(glideAt(plan, 0.49).hubs.get('t'), xz(50, 0), 'the name stays with the old round');
  assert.deepEqual(glideAt(plan, 0.51).hubs.get('t'), xz(50, 80), 'then passes to the new one');
});

test('near is a look only well under the distance of the overview', () => {
  assert.equal(lookingClose(1000, 599), true);
  assert.equal(lookingClose(1000, 600), false);
  assert.equal(lookingClose(1000, 1000), false);
  assert.equal(lookingClose(undefined, 1), false);
});

test('one slow frame does not carry the glide to its end', () => {
  const clock = glideClock();
  run(clock, 2000, false);
  const before = stepClock(clock, 0, false);
  assert.ok(stepClock(clock, 60_000, false) - before < 0.05);
});

test('every project is tidied from its own places, and the towers asked follow their sessions', () => {
  const members = day(), kept = filled(members);
  const target = layoutProjectRadial(day(), NETS);
  kept.aim = { x: 0, z: 0, R: target.R, seats: new Map(members.map((s) => [s.chain, target.seats.get(s.id)])) };
  const towers = [...members.map((s) => ({ id: s.id, x: 1000 + kept.seats.get(s.chain).x, z: kept.seats.get(s.chain).z })), { id: 'me', x: 0, z: 0 }];
  const { moves, towers: end } = tidyProjects([{ repo: 'atlas', members, kept }], NETS, towers);
  assert.ok(moves.length);
  for (const m of moves) {
    assert.deepEqual(m.to, target.seats.get(m.id));
    assert.ok(Math.abs(end.find((t) => t.id === m.id).x - 1000 - m.to.x) < 1e-9);
  }
  assert.deepEqual(end.at(-1), towers.at(-1));
});

test('islandSessionsForTidy excludes external and team-lent sessions when B2 sharing is active', () => {
  const sharing = { teams: [{ id: 2, name: 'Core' }], organization: { name: 'Acme' } };
  const all = [
    { id: 's:mine', repo: 'app', isMine: true, liaisonTeams: [] },
    { id: 's:ext', repo: '', isMine: false, liaisonTeams: [] },
    { id: 's:lent', repo: 'app', isMine: true, liaisonTeams: [2] },
    { id: 's:multi', repo: 'app', isMine: true, liaisonTeams: [2, 3] },
    { id: 's:unknown-team', repo: 'app', isMine: true, liaisonTeams: [99] },
  ];
  assert.deepEqual(islandSessionsForTidy(all, null).map((s) => s.id), all.map((s) => s.id));
  assert.deepEqual(islandSessionsForTidy(all, sharing).map((s) => s.id), ['s:mine', 's:multi', 's:unknown-team']);
});

test('a tower still on the screen while its project moves is still given its new place', () => {
  const seats = new Map([['0', { x: 20, z: 0, team: '0', tree: '0' }]]);
  const kept = { size: 100, seats, at: { x: 0, z: 0 }, aim: { x: 18, z: 0, R: 100, seats: new Map([['0', { x: 2, z: 0 }]]) } };
  const { moves } = tidyProjects([{ repo: 'atlas', members: [session(0)], kept }], [], []);
  assert.deepEqual(moves.map((m) => m.to), [{ x: 2, z: 0 }]);
});
