import test from 'node:test';
import assert from 'node:assert/strict';
import { TIDY, TIMING, eased, fadeAt, glideAt, glideClock, glidePlan, islandSessionsForTidy, lookingClose, noteSharing, pending, sharingOf, stepClock, tidyDue, worthTidying } from '../../../web/js/network/network-circuit-tidy-pure.js';
import { CIRCUIT_TOWER_GAP, planCity, tidyCity, tidyProjects } from '../../../web/js/network/network-city-plan-pure.js';
import { circuitRadius } from '../../../web/js/network/network-circuit-size-pure.js';
import { KIN_WEIGHT, linesCost, settle } from '../../../web/js/network/network-city-seating-pure.js';
import { sessionSpacing } from '../../../web/js/network/network-places-pure.js';
import { CIRCUIT_SPREAD } from '../../../web/js/network/network-circuit-tracks-pure.js';
import { G5 } from '../../../web/js/network/network-g5-measures-pure.js';

const far = (a, b) => Math.hypot(a.x - b.x, a.z - b.z);
const closest = (seats) => { const all = [...seats.values()]; let m = Infinity; for (const [i, p] of all.entries()) for (const q of all.slice(i + 1)) m = Math.min(m, far(p, q)); return m; };
const session = (i) => ({ id: `s:${i}`, code: `${i}`, chain: `${i}`, launcher: i ? '0' : null, started: i + 1 });
const day = (n = 24) => Array.from({ length: n }, (_, i) => session(i));
const NETS = Array.from({ length: 8 }, (_, i) => ({ id: `t${i}`, ends: [`s:${i + 1}`, `s:${i + 13}`] }));
const RULE = { ...G5, nets: NETS, circuit: true };
const places = (members, kept) => new Map(members.map((n) => [n.id, kept.seats.get(n.chain)]));
const filled = (members) => members.reduce((kept, _, i) => planCity(members.slice(0, i + 1).map((s) => ({ ...s })), RULE, kept).kept, undefined);

test('a gain just under 10 % moves nothing, travel included', () => {
  const travel = 10 / TIDY.TRAVEL;
  assert.equal(TIDY.GAIN, 0.1);
  assert.equal(worthTidying(1000, 890, travel), true);
  assert.equal(worthTidying(1000, 891, travel), false);
  assert.equal(worthTidying(1000, 890, travel + 1), false);
  assert.equal(worthTidying(0, 0, 0), false, 'lines that cost nothing move nothing');
});

test('from the places of now, those who talk come closer and nobody overlaps', () => {
  const line = new Map(Array.from({ length: 8 }, (_, i) => [`p${i}`, { x: i * 40 - 140, z: 0 }]));
  const nets = [{ id: 'a', ends: ['p0', 'p7'] }, { id: 'b', ends: ['p1', 'p6'] }];
  const rule = { R: 200, least: 30, travel: TIDY.TRAVEL };
  const to = settle(line, nets, rule), all = [...to.values()];
  assert.ok(linesCost(to, nets) < linesCost(line, nets) / 2);
  for (const [i, p] of all.entries()) {
    assert.ok(Math.hypot(p.x, p.z) <= rule.R + 1e-9);
    for (const q of all.slice(i + 1)) assert.ok(far(p, q) >= rule.least - 1e-9);
  }
  assert.deepEqual(settle(line, nets, rule), to, 'the same places and threads give the same result');
  assert.deepEqual(settle(line, [], rule), line, 'without a thread nothing moves');
});

test('a unit travelled counts: a dearer way keeps the sessions nearer their places', () => {
  const kept = filled(day()), from = places(day(), kept);
  const travelled = (travel) => {
    const to = settle(from, NETS, { R: kept.size, least: 30, travel, crossing: 150 });
    return [...to].reduce((sum, [id, p]) => sum + far(p, from.get(id)), 0);
  };
  assert.ok(travelled(4) < travelled(TIDY.TRAVEL));
});

test('a tidying shortens the lines of a day, keeps the ground and is then settled', () => {
  const members = day(), kept = filled(members), was = structuredClone(kept);
  const tidy = tidyCity(members.map((s) => ({ ...s })), RULE, kept);
  assert.ok(tidy);
  const length = (k) => linesCost(places(members, k), NETS, 0);
  const crossings = (k) => linesCost(places(members, k), NETS, 1) - length(k);
  assert.ok(length(tidy) < length(kept));
  assert.ok(crossings(tidy) <= crossings(kept));
  assert.ok(tidy.size <= kept.size * 1.05, `${tidy.size} vs ${kept.size}`);
  assert.deepEqual(kept, was, 'the places of now are left as they were');
  assert.deepEqual(tidyCity(members.map((s) => ({ ...s })), RULE, kept), tidy);
  assert.equal(tidyCity(members.map((s) => ({ ...s })), RULE, tidy), null);
  assert.deepEqual(places(members, planCity(members.map((s) => ({ ...s })), RULE, tidy).kept), places(members, tidy));
});

test('who works changes no place, and a newcomer is placed before the search', () => {
  const members = day(), kept = filled(members);
  const busy = members.map((s, i) => ({ ...s, working: i % 2 === 0 }));
  assert.deepEqual(tidyCity(busy, RULE, kept), tidyCity(members.map((s) => ({ ...s })), RULE, kept));
  const more = [...members, session(24)].map((s) => ({ ...s }));
  assert.ok(tidyCity(more, RULE, kept).seats.has('24'));
});

test('a launched session with no thread does not end far from its launcher', () => {
  const leads = 3, each = 7;
  const family = [{ ...session(0), launcher: null }];
  for (let t = 0; t < leads; t++) family.push({ ...session(t + 1), launcher: '0' });
  for (let k = 0; k < leads * each; k++) family.push({ ...session(k + leads + 1), launcher: `${1 + (k % leads)}` });
  const quiet = family.slice(leads + 1).filter((_, i) => i % 2 === 0);
  const talkers = family.slice(1).filter((s) => !quiet.includes(s));
  const nets = Array.from({ length: 9 }, (_, i) => ({ id: `t${i}`, ends: [talkers[i].id, talkers[talkers.length - 1 - i].id] }));
  const rule = { ...G5, nets, circuit: true };
  const kept = family.reduce((k, _, i) => planCity(family.slice(0, i + 1).map((s) => ({ ...s })), rule, k).kept, undefined);
  const tidy = tidyCity(family.map((s) => ({ ...s })), rule, kept);
  assert.ok(tidy);
  const at = places(family, tidy), mean = (all) => all.reduce((s, v) => s + v, 0) / all.length;
  const own = mean(quiet.map((s) => far(at.get(s.id), at.get(`s:${s.launcher}`))));
  const any = mean(quiet.flatMap((s) => family.filter((o) => o !== s).map((o) => far(at.get(s.id), at.get(o.id)))));
  assert.ok(own < any * 0.6, `${own} ${any}`);
});

const three = (launched) => [0, 1, 2].map((i) => ({ ...session(i), launcher: launched[i] ?? null }));
const row = (gap) => ({ size: 400, seats: new Map([-gap, 0, gap].map((x, i) => [`${i}`, { x, z: 0, team: `${i}`, tree: `${i}` }])) });
const tidiedRow = (gap, members, nets) => tidyCity(members, { ...G5, nets, circuit: true }, row(gap));
const ENDS = [{ id: 't', ends: ['s:0', 's:2'] }];

test('the way the towers travel counts in the threshold of a project', () => {
  assert.equal(tidiedRow(39, three([]), ENDS), null);
});

test('a row at 80 is tidied at City density, and stays put at 1.5', () => {
  assert.ok(tidiedRow(80, three([]), ENDS));
});

test('the launch link counts in the threshold of a project', () => {
  assert.equal(tidiedRow(46, three([null, '2']), ENDS), null);
});

test('a launcher and its launched keep their kin bond even when sharing a thread of two', () => {
  const tidy = tidiedRow(98, three([null, null, '0']), ENDS);
  assert.ok(tidy);
  assert.ok(far(tidy.seats.get('0'), tidy.seats.get('2')) <= 100);
});

test('a tidying never takes a tower to a spot closer to another than the room it keeps', () => {
  const members = day(), kept = filled(day()), tidy = tidyCity(members, RULE, kept);
  const least = sessionSpacing(RULE) * CIRCUIT_SPREAD * 0.94;
  const was = places(members, kept), all = [...places(members, tidy)];
  const moved = all.filter(([id, at]) => far(at, was.get(id)) > 0);
  assert.ok(moved.length > 1);
  for (const [id, p] of moved) for (const [other, q] of all) if (id !== other) assert.ok(far(p, q) >= least - 1e-9, `${id} ${other} ${far(p, q)} ${least}`);
});

test('a Circuit keeps noticeably more room than City, planned or tidied', () => {
  const members = day(), CITY = { ...G5, nets: NETS };
  const cityKept = members.reduce((kept, _, i) => planCity(members.slice(0, i + 1).map((x) => ({ ...x })), CITY, kept).kept, undefined);
  const cityPlan = closest(planCity(members.map((x) => ({ ...x })), CITY, cityKept).kept.seats);
  const circuitPlan = closest(planCity(members.map((x) => ({ ...x })), RULE, filled(members)).kept.seats);
  const circuitTidy = closest(tidyCity(members.map((x) => ({ ...x })), RULE, filled(members)).seats);
  assert.ok(circuitPlan / cityPlan > 1.1, `planned ${circuitPlan / cityPlan}`);
  assert.ok(circuitTidy / cityPlan > 1.1, `tidied ${circuitTidy / cityPlan}`);
  assert.ok(circuitPlan >= circuitRadius(0) * 2 + CIRCUIT_TOWER_GAP - 1e-6);
});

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
  const towers = [...members.map((s) => ({ id: s.id, x: 1000 + kept.seats.get(s.chain).x, z: kept.seats.get(s.chain).z })), { id: 'me', x: 0, z: 0 }];
  const { moves, towers: end } = tidyProjects([{ repo: 'atlas', members, kept }], NETS, towers);
  const tidy = tidyCity(day(), RULE, kept);
  assert.ok(moves.length);
  for (const m of moves) {
    assert.deepEqual(m.to, { x: tidy.seats.get(m.name).x, z: tidy.seats.get(m.name).z });
    assert.ok(Math.abs(end.find((t) => t.id === m.id).x - 1000 - m.to.x) < 1e-9);
  }
  assert.deepEqual(end.at(-1), towers.at(-1));
});

test('pairwise tower-radius spacing keeps large Circuit towers clear in planCity, freeSpot and tidyCity/settle', () => {
  const members = Array.from({ length: 10 }, (_, i) => session(i));
  const nets = Array.from({ length: 22 }, (_, k) => ({
    id: `heavy-${k}`,
    ends: ['s:1', 's:2', 's:3', `s:${4 + (k % 5)}`],
  }));
  const rule = { ...G5, nets, circuit: true };
  const count = (id) => nets.filter((n) => n.ends.includes(id)).length;
  const rOf = (id) => circuitRadius(count(id));
  assert.equal(rOf('s:1'), 26.4);
  assert.equal(rOf('s:9'), 8.8);

  const initial = planCity(members.slice(0, 9).map((s) => ({ ...s })), rule);
  const posInit = places(members.slice(0, 9), initial.kept);
  for (let i = 0; i < 9; i++) for (let j = i + 1; j < 9; j++) {
    const a = `s:${i}`, b = `s:${j}`;
    assert.ok(far(posInit.get(a), posInit.get(b)) >= rOf(a) + rOf(b) + CIRCUIT_TOWER_GAP - 1e-6, `${a} ${b}`);
  }

  const heavyNew = { ...session(10), launcher: '1' };
  const moreNets = [...nets, ...Array.from({ length: 22 }, (_, k) => ({ id: `new-${k}`, ends: ['s:10', 's:1'] }))];
  const withNew = planCity([...members, heavyNew].map((s) => ({ ...s })), { ...G5, nets: moreNets, circuit: true }, initial.kept);
  const posNew = places([...members, heavyNew], withNew.kept);
  const rNew = circuitRadius(22);
  assert.equal(rNew, 26.4);
  for (const other of members) {
    const d = far(posNew.get('s:10'), posNew.get(other.id));
    assert.ok(d >= rNew + rOf(other.id) + CIRCUIT_TOWER_GAP - 1e-6, `freeSpot ${other.id}: ${d}`);
  }

  const radii = new Map([['a', 26.4], ['b', 8.8], ['c', 26.4]]);
  const tightGap = 26.4 * 2 + CIRCUIT_TOWER_GAP - 8;
  const tight = new Map([['a', { x: -tightGap, z: 0 }], ['b', { x: 0, z: 0 }], ['c', { x: tightGap, z: 0 }]]);
  const settledTight = settle(tight, [{ id: 'n', ends: ['a', 'c'] }], {
    R: 300, least: 55, travel: TIDY.TRAVEL, radii, gap: CIRCUIT_TOWER_GAP,
  });
  assert.deepEqual(settledTight, tight);
  const roomyGap = 26.4 * 2 + CIRCUIT_TOWER_GAP + 6;
  const roomy = new Map([['a', { x: -roomyGap, z: 0 }], ['b', { x: 0, z: 0 }], ['c', { x: roomyGap, z: 0 }]]);
  const settledRoomy = settle(roomy, [{ id: 'n', ends: ['a', 'c'] }], {
    R: 300, least: 55, travel: TIDY.TRAVEL, radii, gap: CIRCUIT_TOWER_GAP,
  });
  assert.equal(far(settledRoomy.get('a'), settledRoomy.get('c')), roomyGap);
  assert.notEqual(settledRoomy.get('b').x, 0);
});

test('settle keeps exact seats and tidyCity converges cleanly without contracting towers into a clump', () => {
  const members = day(), kept = filled(members);
  const tidy = tidyCity(members.map((s) => ({ ...s })), RULE, kept);
  assert.ok(tidy);
  const least = sessionSpacing(RULE) * CIRCUIT_SPREAD * 0.94;
  assert.ok(closest(tidy.seats) >= least - 1e-9, `closest ${closest(tidy.seats)} >= ${least}`);

  const wideRing = new Map(Array.from({ length: 8 }, (_, i) => {
    const a = (i / 8) * Math.PI * 2;
    return [`p${i}`, { x: Math.cos(a) * 240, z: Math.sin(a) * 240 }];
  }));
  const crossNets = [{ id: 'c0', ends: ['p0', 'p4'] }, { id: 'c1', ends: ['p1', 'p5'] }];
  const coords = (map) => [...map.values()].map((p) => `${p.x.toFixed(6)},${p.z.toFixed(6)}`).sort();
  const settled = settle(wideRing, crossNets, { R: 300, least: 55, travel: TIDY.TRAVEL });
  assert.deepEqual(coords(settled), coords(wideRing), 'wide ring keeps its geometry without collapsing inward');
});

test('tidyCity prunes absent seats, recenters, shrinks an inflated kept.size and converges in one pass', () => {
  const members = day(24), kept = filled(members);
  const inflated = {
    size: kept.size * 1.9,
    seats: new Map([...kept.seats].map(([k, v]) => [k, { ...v, x: v.x + 140, z: v.z - 80 }])),
  };
  const subset = members.slice(0, 10);
  const tidy = tidyCity(subset.map((s) => ({ ...s })), RULE, inflated);
  assert.ok(tidy);
  assert.equal(tidy.seats.size, subset.length);
  assert.ok(tidy.size < inflated.size * 0.75, `size shrank from ${inflated.size} to ${tidy.size}`);
  const cx = [...tidy.seats.values()].reduce((s, p) => s + p.x, 0) / tidy.seats.size;
  const cz = [...tidy.seats.values()].reduce((s, p) => s + p.z, 0) / tidy.seats.size;
  assert.ok(Math.hypot(cx, cz) < 40, `recentered (${cx}, ${cz})`);
  assert.equal(tidyCity(subset.map((s) => ({ ...s })), RULE, tidy), null);
});

test('tidyCity converges an aged drifted tab toward the same canonical layout as a fresh tab', () => {
  const members = day(24);
  const subset = members.slice(0, 12);
  const aged = {
    size: 460,
    seats: new Map([...filled(members).seats].map(([k, v]) => [k, { ...v, x: v.x + 120, z: v.z - 90 }])),
  };
  const tidyAged = tidyCity(subset.map((s) => ({ ...s })), RULE, aged);
  assert.ok(tidyAged);
  const fresh = planCity(subset.map((s) => ({ ...s })), RULE);
  const freshSettled = tidyCity(subset.map((s) => ({ ...s })), RULE, fresh.kept) || fresh.kept;
  assert.ok(Math.abs(tidyAged.size - freshSettled.size) < 1e-6, `${tidyAged.size} vs ${freshSettled.size}`);
  assert.equal(tidyCity(subset.map((s) => ({ ...s })), RULE, tidyAged), null);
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

test('tidyCity weights kin bonds by KIN_WEIGHT when deciding whether to reorganize', () => {
  assert.equal(KIN_WEIGHT, 6);
  const kept = {
    size: 200,
    seats: new Map([
      ['0', { x: -60, z: 0, team: '0', tree: '0' }],
      ['1', { x: -120, z: 0, team: '1', tree: '1' }],
      ['2', { x: 60, z: 0, team: '2', tree: '2' }],
    ]),
  };
  const tidy = tidyCity(three([null, '2']), { ...G5, nets: ENDS, circuit: true }, kept);
  assert.ok(tidy);
  assert.ok(far(tidy.seats.get('1'), tidy.seats.get('2')) < far(kept.seats.get('1'), kept.seats.get('2')));
});
