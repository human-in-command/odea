import test from 'node:test';
import assert from 'node:assert/strict';
import { TIDY, worthTidying } from '../../../web/js/network/network-circuit-tidy-pure.js';
import { planCity, tidyCity } from '../../../web/js/network/network-city-plan-pure.js';
import { linesCost, settle } from '../../../web/js/network/network-city-seating-pure.js';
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
  assert.equal(tidy.size, kept.size);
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

test('a row at 70 is tidied at City density, and stays put at 1.5', () => {
  assert.ok(tidiedRow(70, three([]), ENDS));
});

test('the launch link counts in the threshold of a project', () => {
  assert.equal(tidiedRow(46, three([null, '2']), ENDS), null);
});

test('a launcher and its launched that already share a thread of two are not linked twice', () => {
  const tidy = tidiedRow(98, three([null, null, '0']), ENDS);
  assert.ok(tidy);
  assert.deepEqual(tidy, tidiedRow(98, three([]), ENDS));
});

test('a tidying leaves the room between two sessions', () => {
  const members = day(), tidy = tidyCity(members, RULE, filled(day()));
  const least = sessionSpacing(RULE) * 0.74 * CIRCUIT_SPREAD / 0.86;
  const all = [...places(members, tidy).values()];
  for (const [i, p] of all.entries()) for (const q of all.slice(i + 1)) assert.ok(far(p, q) >= least - 1e-9, `${far(p, q)} ${least}`);
});

test('a Circuit keeps about 14 % more room than City, planned or tidied', () => {
  const members = day(), CITY_ROOM = 0.86, CITY = { ...G5, nets: NETS };
  const cityKept = members.reduce((kept, _, i) => planCity(members.slice(0, i + 1).map((x) => ({ ...x })), CITY, kept).kept, undefined);
  const cityPlan = closest(planCity(members.map((x) => ({ ...x })), CITY, cityKept).kept.seats);
  const circuitPlan = closest(planCity(members.map((x) => ({ ...x })), RULE, filled(members)).kept.seats);
  const circuitTidy = closest(tidyCity(members.map((x) => ({ ...x })), RULE, filled(members)).seats);
  const near = (ratio) => Math.abs(ratio - 0.98 / CITY_ROOM) < 0.03;
  assert.ok(near(circuitPlan / cityPlan), `planned ${circuitPlan / cityPlan}`);
  assert.ok(near(circuitTidy / cityPlan), `tidied ${circuitTidy / cityPlan}`);
});
