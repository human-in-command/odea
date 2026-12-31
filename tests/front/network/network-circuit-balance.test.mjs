import test from 'node:test';
import assert from 'node:assert/strict';

import { placeCircuitMacro } from '../../../web/js/network/network-circuit-macro-pure.ts';
import { G5 } from '../../../web/js/network/network-g5-measures-pure.ts';
import { layoutG5 } from '../../../web/js/network/network-g5-pure.ts';

const RULE = { ...G5 };
const SIZES = { website: 4, 'client-atlas': 3, 'ops-watch': 3, billing: 5, 'docs-portal': 2, mobile: 4 };
const LENT = ['website', 'client-atlas', 'ops-watch'];

const member = (repo, i) => ({ id: `${repo}${i}`, code: `${repo}${i}`, chain: `${repo}${i}`, launcher: i ? `${repo}0` : null,
  repo, started: i + 1, isMine: true });
const lentMember = (repo, team) => ({ id: `${repo}-lent`, code: `${repo}-lent`, chain: `${repo}-lent`, repo, started: 99,
  isMine: true, liaisonTeams: [team] });
const teams = (count) => ({ standalonePeers: [], organization: { name: 'Acme' },
  teams: Array.from({ length: count }, (_, i) => ({ id: i + 1, name: `T${i}`, peers: [{ handle: `peer-${i}`, name: `Peer ${i}`, hasMachine: true }] })) });
const entry = (sizes, lent, count = 1) => ({
  sessions: Object.entries(sizes).flatMap(([repo, n]) => [...Array.from({ length: n }, (_, i) => member(repo, i)),
    ...(lent.includes(repo) ? [lentMember(repo, 1 + (lent.indexOf(repo) % count))] : [])]),
  threads: [], humans: [{ id: 'h:me' }], sharing: teams(count),
});

const widestGap = (points) => {
  const turns = points.map((p) => Math.atan2(p.z, p.x)).sort((a, b) => a - b);
  return Math.max(...turns.map((turn, i) => (turns[i + 1] ?? turns[0] + Math.PI * 2) - turn));
};
const overlaps = (islands) => islands.flatMap((a, i) => islands.slice(i + 1)
  .filter((b) => Math.hypot(a.x - b.x, a.z - b.z) < a.R + b.R - 1).map((b) => `${a.repo}/${b.repo}`));
const gaps = (laid, repo, n) => {
  const at = Array.from({ length: n }, (_, i) => laid.sessions.get(`${repo}${i}`));
  return at.flatMap((a, i) => at.slice(i + 1).map((b) => Math.hypot(a.x - b.x, a.z - b.z))).sort((a, b) => a - b);
};
const fine = (v) => Math.round(v * 1e6) / 1e6;
const drawn = (laid) => ({
  islands: [...laid.islands].sort((a, b) => a.repo.localeCompare(b.repo)).map((i) => [i.repo, fine(i.x), fine(i.z), fine(i.R)]),
  sessions: [...laid.sessions].sort(([a], [b]) => a.localeCompare(b)).map(([id, p]) => [id, fine(p.x), fine(p.z)]),
});

test('three projects lent to one team never leave half of the view empty', () => {
  for (const seed of [2, 4, 11, 13]) {
    const sizes = Object.fromEntries(Object.values(SIZES).map((n, i) => [`${'abcdef'[i]}${seed}`, n]));
    const { islands } = layoutG5(entry(sizes, Object.keys(sizes).slice(0, 3)), RULE);
    assert.ok(widestGap(islands) < Math.PI, `${seed}: ${widestGap(islands)}`);
    assert.deepEqual(overlaps(islands), [], `${seed}`);
  }
});

test('projects lent to one team are spread side by side along its area', () => {
  const laid = layoutG5(entry(SIZES, LENT), RULE);
  const [quarter] = laid.b2.quarters;
  const turns = laid.islands.filter((i) => LENT.includes(i.repo)).map((i) => Math.atan2(i.z, i.x))
    .map((turn) => Math.atan2(Math.sin(turn - quarter.aMid), Math.cos(turn - quarter.aMid))).sort((a, b) => a - b);
  assert.equal(turns.length, 3);
  assert.ok(turns[1] - turns[0] > 0.1 && turns[2] - turns[1] > 0.1, `${turns}`);
  assert.ok(Math.abs(turns[0] + turns[2]) < 0.2, `centred on the area: ${turns}`);
});

test('a lent project keeps the usual gap between its towers', () => {
  const lent = layoutG5(entry(SIZES, LENT), RULE), home = layoutG5(entry(SIZES, []), RULE);
  for (const repo of LENT) {
    const usual = gaps(home, repo, SIZES[repo]);
    gaps(lent, repo, SIZES[repo]).forEach((gap, i) => assert.ok(Math.abs(gap - usual[i]) < 1, `${repo}: ${gap} for ${usual[i]}`));
  }
});

test('discs stay apart when most projects are lent, to one team or several', () => {
  const many = Object.fromEntries(Array.from({ length: 9 }, (_, i) => [`repo${i}`, 1 + ((i * 5) % 7)]));
  for (const [lent, count] of [[Object.keys(many), 1], [Object.keys(many).slice(0, 8), 1], [Object.keys(many).slice(0, 6), 3]]) {
    assert.deepEqual(overlaps(layoutG5(entry(many, lent, count), RULE).islands), [], `${lent.length} lent to ${count}`);
  }
});

test('the same data draw the same picture, whatever the order and after a refresh', () => {
  const made = entry(SIZES, LENT), first = layoutG5(made, { ...RULE, now: 1000 });
  const reversed = layoutG5({ ...entry(SIZES, LENT), sessions: entry(SIZES, LENT).sessions.reverse() }, { ...RULE, now: 1000 });
  assert.deepEqual(drawn(reversed), drawn(first));
  const again = layoutG5(entry(SIZES, LENT), { ...RULE, memory: first.memory, seats: first.seats, rim: first.rim, now: 21_000 });
  assert.equal(again.gliding, false);
  assert.deepEqual(drawn(again), drawn(first));
});

const grounds = (sizes, edges) => [...placeCircuitMacro(sizes.map((R, i) => ({ repo: `p${i}`, R })),
  edges.map(([a, b]) => ({ a: `p${a}`, b: `p${b}`, w: 1 })), new Map()).values()].sort((a, b) => a.repo.localeCompare(b.repo));
const rounded = (list) => list.map((g) => [Math.round(g.x) + 0, Math.round(g.z) + 0]);

test('without lending, projects all sent to one arc are shared between both', () => {
  const placed = grounds([160, 150, 90, 90, 80, 80], [[0, 2], [2, 3]]);
  assert.ok(widestGap(placed) < Math.PI * 0.9, `${widestGap(placed)}`);
});

test('without lending, a view that already fills both halves keeps its places', () => {
  assert.deepEqual(rounded(grounds([200, 94, 98, 78, 66, 60], [[0, 2]])),
    [[-438, 0], [-127, 285], [342, 0], [-742, -198], [131, 354], [552, -166]]);
});

test('without lending, places stay when sharing the arcs would fill nothing', () => {
  assert.deepEqual(rounded(grounds([160, 150, 100, 90, 80], [])),
    [[-396, 0], [390, 0], [127, 285], [-99, 433], [-668, 174]]);
});

test('a replay keeps lent projects and their neighbours where the live view has them', () => {
  const sizes = { website: 1, 'client-atlas': 1, billing: 5, 'docs-portal': 2, mobile: 4 };
  for (const lent of [['website'], ['website', 'client-atlas']]) {
    const live = layoutG5(entry(sizes, lent), RULE);
    const replayed = layoutG5(entry(sizes, lent), { ...RULE, replay: true, seats: live.seats });
    const before = drawn(live), after = drawn(replayed);
    for (const [list, then] of [[before.islands, after.islands], [before.sessions, after.sessions]]) {
      list.forEach(([name, x, z], i) => assert.ok(Math.hypot(then[i][1] - x, then[i][2] - z) < 1, `${lent}: ${name} moved`));
    }
  }
});
