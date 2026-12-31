
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { lentTeamOf, lentByTeam, lentPlaces, lentPlan, makeRoomForBite, layoutG5 } from '../../../web/js/network/network-g5-pure.ts';

const sharing = { teams: [{ id: 2, name: 'Studio' }, { id: 5, name: 'Ops' }] };

test('lentTeamOf: one shown team gives its quarter', () => {
  assert.equal(lentTeamOf({ isMine: true, liaisonTeams: [2] }, sharing, true), 2);
});

test('lentTeamOf: several teams, none shown, someone else\'s agent or no sharing keep the island', () => {
  assert.equal(lentTeamOf({ isMine: true, liaisonTeams: [2, 5] }, sharing, true), null);
  assert.equal(lentTeamOf({ isMine: true, liaisonTeams: [9] }, sharing, true), null);
  assert.equal(lentTeamOf({ isMine: true, liaisonTeams: [] }, sharing, true), null);
  assert.equal(lentTeamOf({ isMine: false, liaisonTeams: [2] }, sharing, true), null);
  assert.equal(lentTeamOf({ isMine: true, liaisonTeams: [2] }, sharing, false), null);
});

test('lentByTeam groups by team, ordered by session id', () => {
  const by = lentByTeam([{ id: 'b', lentTeam: 2 }, { id: 'a', lentTeam: 2 }, { id: 'c', lentTeam: 5 }]);
  assert.deepEqual(by.get(2).map((s) => s.id), ['a', 'b']);
  assert.deepEqual(by.get(5).map((s) => s.id), ['c']);
});

test('lentPlaces: inside the wedge, on its inner edge, one place per agent', () => {
  const q = { rIn: 100, aStart: 0, aEnd: 1, aMid: 0.5 };
  const one = lentPlaces(q, 1);
  assert.equal(one.length, 1);
  assert.ok(Math.abs(Math.atan2(one[0].z, one[0].x) - 0.5) < 1e-9);
  assert.ok(Math.abs(Math.hypot(one[0].x, one[0].z) - 113) < 1e-9);
  const three = lentPlaces(q, 3);
  const angles = three.map((p) => Math.atan2(p.z, p.x));
  assert.ok(angles.every((a) => a >= q.aStart && a <= q.aEnd));
  assert.ok(angles[0] < angles[1] && angles[1] < angles[2]);
});

test('lentPlan: the share inside the quarter follows the share of lent agents, between 1/4 and 1/2', () => {
  const q = { rIn: 800, aMid: 0 };
  const radial = (p) => p.center.x;
  const quarter = lentPlan({ R: 100 }, q, 3, 1);
  assert.equal(quarter.share, 0.25);
  assert.ok(Math.abs(quarter.center.x + quarter.R - q.rIn - 2 * 0.25 * quarter.R) < 1e-9);
  // Bounded below at 1/4, bounded above at 1/2 (center on the edge).
  assert.equal(lentPlan({ R: 100 }, q, 9, 1).share, 0.25);
  const half = lentPlan({ R: 100 }, q, 0, 4);
  assert.equal(half.share, 0.5);
  assert.ok(Math.abs(radial(half) - q.rIn) < 1e-9);
  assert.equal(lentPlan({ R: 100 }, q, 1, 1).share, 0.5);
  assert.ok(Math.abs(lentPlan({ R: 100 }, q, 2, 1).share - 1 / 3) < 1e-9);
});

test('lentPlan: home agents sit outside the quarter, lent agents inside, all within the circle', () => {
  const q = { rIn: 800, aMid: 0 };
  const p = lentPlan({ R: 100 }, q, 3, 1);
  assert.ok(p.lent.x > q.rIn);
  const far = p.home.x + 100 * p.home.scale;
  assert.ok(far <= p.center.x + p.R);
  assert.ok(p.home.x < q.rIn);
  assert.ok(Math.abs(p.home.x - p.center.x) + 100 * p.home.scale <= p.R);
});

test('makeRoomForBite: covered neighbors move apart, others stay', () => {
  const bite = { x: 100, z: 0, R: 80 };
  const near = { x: 150, z: 20, R: 30 };
  const far = { x: 0, z: 500, R: 30 };
  const moved = makeRoomForBite(bite, [near, far]);
  assert.deepEqual(moved, [near]);
  assert.ok(Math.hypot(near.x - bite.x, near.z - bite.z) >= near.R + bite.R);
  assert.deepEqual([far.x, far.z], [0, 500]);
});

test('makeRoomForBite: neighbors pushed into each other keep clear of each other', () => {
  const bite = { x: 0, z: 0, R: 80 };
  const a = { x: 100, z: 5, R: 40 };
  const b = { x: 100, z: -5, R: 40 };
  makeRoomForBite(bite, [a, b]);
  assert.ok(Math.hypot(a.x - b.x, a.z - b.z) >= a.R + b.R - 1);
  for (const o of [a, b]) assert.ok(Math.hypot(o.x - bite.x, o.z - bite.z) >= o.R + bite.R - 1);
});

test('layoutG5: repeated refreshes with a lending island and displaced neighbors do not drift', () => {
  const b2Sharing = {
    teams: [
      { id: 2, name: 'Studio', peers: [{ handle: 'peer-a', name: 'Peer A', hasMachine: true }] },
      { id: 5, name: 'Ops', peers: [{ handle: 'peer-b', name: 'Peer B', hasMachine: true }] },
    ],
    standalonePeers: [],
    organization: { name: 'Acme' },
  };
  const entry = {
    sessions: [
      { id: 's:a1', repo: 'alpha', working: true, pct: 45, isMine: true },
      { id: 's:a2', repo: 'alpha', working: false, pct: 30, isMine: true },
      { id: 's:a3', repo: 'alpha', working: true, pct: 50, isMine: true, liaisonTeams: [2] },
      { id: 's:b1', repo: 'beta', working: true, pct: 40, isMine: true },
      { id: 's:c1', repo: 'gamma', working: false, pct: 35, isMine: true },
      { id: 's:d1', repo: 'delta', working: false, pct: 25, isMine: true },
      { id: 's:ext1', repo: 'ext', working: false, pct: 30, isMine: false, ownerName: 'Peer A' },
    ],
    threads: [
      { id: 't:1', msgs: 5, members: ['s:a1', 's:b1'], human: true, shared: false },
      { id: 't:2', msgs: 4, members: ['s:a3', 's:ext1'], human: true, shared: true, teamId: 2 },
    ],
    humans: [
      { id: 'h:me', invite: false, teammate: false },
      { id: 'h:peer-a', invite: false, teammate: true, peerName: 'Peer A' },
      { id: 'h:peer-b', invite: false, teammate: true, peerName: 'Peer B' },
    ],
    sharing: b2Sharing,
  };

  const t0 = 1_700_000_000_000;
  const first = layoutG5(entry, { format: 16 / 9, now: t0 });
  assert.ok(first.b2, 'B2 layout must be active');
  let cur = first;
  for (let i = 1; i <= 6; i++) {
    cur = layoutG5(entry, { format: 16 / 9, memory: cur.memory, now: t0 + i * 20_000 });
    assert.ok(Math.abs(cur.b2.myCircleR - first.b2.myCircleR) < 1e-9, `myCircleR drifted on pass ${i}`);
    assert.ok(Math.abs(cur.b2.rIn - first.b2.rIn) < 1e-9, `rIn drifted on pass ${i}`);
    assert.ok(Math.abs(cur.b2.orgR - first.b2.orgR) < 1e-9, `orgR drifted on pass ${i}`);
    for (const il0 of first.islands) {
      const ilN = cur.islands.find((x) => x.repo === il0.repo);
      assert.ok(Math.hypot(ilN.x - il0.x, ilN.z - il0.z) < 1e-9, `island ${il0.repo} drifted on pass ${i}`);
    }
    for (const [id, p0] of first.sessions) {
      const pN = cur.sessions.get(id);
      assert.ok(Math.hypot(pN.x - p0.x, pN.z - p0.z) < 1e-9, `session ${id} drifted on pass ${i}`);
    }
  }
});

const withThread = (thread) => layoutG5({
  sessions: [
    { id: 's:a1', repo: 'alpha', working: true, pct: 45, isMine: true },
    { id: 's:a2', repo: 'alpha', working: false, pct: 30, isMine: true },
    { id: 's:a3', repo: 'alpha', working: true, pct: 50, isMine: true, liaisonTeams: [2] },
    { id: 's:b1', repo: 'beta', working: true, pct: 40, isMine: true },
    { id: 's:ext1', repo: 'ext', working: false, pct: 30, isMine: false, ownerName: 'Peer A' },
  ],
  threads: [{ id: 't:1', msgs: 5, human: false, shared: false, teamId: null, ...thread }],
  humans: [{ id: 'h:me', invite: false, teammate: false }],
  sharing: {
    teams: [{ id: 2, name: 'Studio', peers: [{ handle: 'peer-a', name: 'Peer A', hasMachine: true }] }],
    standalonePeers: [],
    organization: null,
  },
}, { format: 16 / 9 });

const atCenterOf = (d, ids) => {
  const f = d.threads.get('t:1'), ps = ids.map((id) => d.sessions.get(id));
  const mean = (k) => ps.reduce((a, p) => a + p[k], 0) / ps.length;
  assert.ok(Math.hypot(f.x - mean('x'), f.z - mean('z')) < 1e-6, `${ids}: (${f.x}, ${f.z})`);
  return f;
};

test('layoutG5: a private thread one of whose agents is lent to a team stays above its sessions', () => {
  for (const members of [['s:a1', 's:a2', 's:a3'], ['s:a3']]) {
    const d = withThread({ members });
    const f = atCenterOf(d, members), island = d.islands.find((i) => i.repo === 'alpha');
    assert.equal(f.y, d.floors.repository);
    assert.ok(Math.hypot(f.x - island.x, f.z - island.z) < island.R);
  }
  const d = withThread({ members: ['s:a3', 's:b1'] });
  assert.equal(atCenterOf(d, ['s:a3', 's:b1']).y, d.floors.across);
});

test('layoutG5: a shared thread, or one with someone else\'s agent, keeps its place on the circle', () => {
  for (const thread of [{ members: ['s:a1', 's:a3'], shared: true, teamId: 2 }, { members: ['s:a3', 's:ext1'] }]) {
    const d = withThread(thread), f = d.threads.get('t:1');
    assert.ok(Math.abs(Math.hypot(f.x, f.z) - (d.b2.myCircleR + 12)) < 1e-6);
    assert.equal(f.y, d.floors.across);
  }
});

const crowd = (more = {}) => {
  const sessions = [['alpha', 9], ['beta', 6], ['gamma', 7], ['delta', 5]].flatMap(([repo, n]) => Array.from({ length: n }, (_, i) => ({
    id: `s:${repo}${i}`, code: `${repo}${i}`, chain: `${repo}${i}`, launcher: i ? `${repo}0` : null, started: i + 1, repo, isMine: true, pct: 20,
    liaisonTeams: i === 1 && (repo === 'alpha' || repo === 'gamma') ? [2] : [] })));
  return { sessions, threads: [], humans: [{ id: 'h:me' }],
    sharing: { teams: [{ id: 2, name: 'Studio', peers: [{ handle: 'peer-a', name: 'Peer A' }] }, { id: 5, name: 'Ops', peers: [] }], standalonePeers: [], organization: { name: 'Acme' } }, ...more };
};
const kept = (d) => ({ nets: [], seats: d.seats, rim: d.rim });
const without = (entry, ...ids) => ({ ...entry, sessions: entry.sessions.filter((s) => !ids.includes(s.id)) });
const joined = (entry, id, repo, more = {}) => ({ ...entry, sessions: [...entry.sessions, { id, code: id, chain: id, launcher: null, started: 99, repo, isMine: true, pct: 20, liaisonTeams: [], ...more }] });
const movedIn = (from, to) => [...from.sessions].flatMap(([id, a]) => { const b = to.sessions.get(id); return b && Math.hypot(a.x - b.x, a.z - b.z) > 1e-6 ? [id] : []; });

test('with teams, an arrival or a departure moves no other tower, nor the ring, nor the quarters', () => {
  const first = layoutG5(crowd(), { nets: [] });
  assert.deepEqual(movedIn(first, layoutG5(crowd(), kept(first))), []);
  for (const next of [without(crowd(), 's:alpha8'), without(crowd(), 's:beta3', 's:gamma4'), joined(crowd(), 's:new', 'delta')]) {
    const d = layoutG5(next, kept(first));
    assert.deepEqual(movedIn(first, d), []);
    assert.equal(d.b2.myCircleR, first.b2.myCircleR);
    assert.deepEqual(d.b2.quarters, first.b2.quarters);
  }
});

test('with teams, the ring grows for a project that needs it, with some room to spare', () => {
  const first = layoutG5(crowd(), { nets: [] });
  let entry = crowd(), d = first, grown = 0;
  for (let i = 0; i < 12; i++) {
    entry = joined(entry, `s:new${i}`, 'delta');
    const next = layoutG5(entry, kept(d));
    if (next.b2.myCircleR !== d.b2.myCircleR) grown++;
    const reach = Math.max(...next.islands.filter((i2) => i2.repo === 'beta' || i2.repo === 'delta').map((i2) => Math.hypot(i2.x, i2.z) + i2.R));
    assert.ok(reach <= next.b2.orgR);
    d = next;
  }
  assert.ok(grown < 8, `${grown}`);
});

test('a project stays across the ring while its lent agent is out of sight, and returns inside, on its side, when the loan ends', () => {
  const first = layoutG5(crowd(), { nets: [] }), gone = crowd().sessions.find((s) => s.id === 's:alpha1');
  const away = layoutG5({ ...without(crowd(), gone.id), unseen: [gone] }, kept(first));
  assert.deepEqual(movedIn(first, away), []);
  const over = layoutG5(without(crowd(), gone.id), kept(first)), island = over.islands.find((i) => i.repo === 'alpha');
  assert.equal(over.seats.get('alpha').lent, undefined);
  const [was, now] = [first, over].map((d) => d.islands.find((i) => i.repo === 'gamma'));
  assert.deepEqual(movedIn(first, over).filter((id) => !/alpha|gamma/.test(id)), []);
  assert.ok(Math.hypot(was.x - now.x, was.z - now.z) <= over.b2.myCircleR - first.b2.myCircleR + 1e-6, 'the other one only follows the ring');
  assert.ok(Math.hypot(island.x, island.z) + island.R <= over.b2.myCircleR + 1e-6);
  assert.deepEqual(movedIn(over, layoutG5(without(crowd(), gone.id), kept(over))), []);
});

test('a second project lent to a team takes a free side of the first, which does not move', () => {
  const single = { ...crowd(), sessions: crowd().sessions.map((s) => (s.repo === 'gamma' ? { ...s, liaisonTeams: [] } : s)) };
  const first = layoutG5(single, { nets: [] }), d = layoutG5(crowd(), kept(first));
  assert.deepEqual(movedIn(first, d).filter((id) => id.startsWith('s:alpha')), []);
  const [a, b] = ['alpha', 'gamma'].map((repo) => d.islands.find((i) => i.repo === repo));
  assert.ok(Math.hypot(a.x - b.x, a.z - b.z) >= a.R + b.R);
});

test('during a glide no tower of a project across the ring jumps', () => {
  let d = layoutG5(crowd(), { nets: [], now: 1000 }), now = 1000, was = null;
  const next = joined(joined(crowd(), 's:new', 'alpha'), 's:big', 'delta');
  for (let i = 0; i < 60; i++) {
    now += 50;
    d = layoutG5(next, { ...kept(d), now, memory: d.memory });
    if (was) for (const [id, p] of d.sessions) assert.ok(Math.hypot(p.x - was.get(id).x, p.z - was.get(id).z) < 12, `${id} jumped at ${i}`);
    was = d.sessions;
  }
  assert.equal(d.gliding, false);
});

const packed = () => {
  const sessions = [['alpha', 9], ['beta', 7], ['gamma', 6], ['delta', 5], ['omega', 4], ['sigma', 3]].flatMap(([repo, n], r) => Array.from({ length: n }, (_, i) => ({
    id: `s:${repo}${i}`, code: `${repo}${i}`, chain: `${repo}${i}`, launcher: i ? `${repo}0` : null, started: r * 100 + i + 1, repo, isMine: true, pct: 20,
    liaisonTeams: i === n - 1 && r < 4 ? [2] : [] })));
  return { ...crowd(), sessions };
};
const reposIn = (from, to) => [...new Set(movedIn(from, to).map((id) => id.slice(2).replace(/\d+$/, '')))];

test('when a loan ends in a full ring, only its project moves, by a step, and the ring stays', () => {
  const first = layoutG5(packed(), { nets: [] }), over = layoutG5(without(packed(), 's:delta4'), kept(first));
  assert.deepEqual(reposIn(first, over), ['delta']);
  const [a, b] = [first, over].map((d) => d.sessions.get('s:delta0'));
  assert.ok(Math.hypot(a.x - b.x, a.z - b.z) < 40);
  assert.equal(over.b2.myCircleR, first.b2.myCircleR);
});

test('a new project takes a free place inside the ring rather than behind those across it', () => {
  const first = layoutG5(packed(), { nets: [] }), d = layoutG5(joined(packed(), 's:new', 'novel'), kept(first));
  assert.deepEqual(movedIn(first, d), []);
  assert.equal(d.b2.myCircleR, first.b2.myCircleR);
});

test('a project pushed aside by one across the ring starts again from where it is drawn', () => {
  const first = layoutG5(packed(), { nets: [] });
  const aside = (d) => [...d.seats].filter(([, ground]) => ground.aside).map(([repo]) => repo);
  assert.ok(aside(first).length, 'one at least is pushed');
  const again = layoutG5(packed(), kept(first));
  assert.deepEqual(movedIn(first, again), []);
  assert.deepEqual(aside(again), aside(first));
  const [repo] = aside(first), ground = first.seats.get(repo), island = first.islands.find((i) => i.repo === repo);
  const turned = new Map(first.seats).set(repo, { ...ground, aside: { x: ground.aside.x * 1.5, z: ground.aside.z * 1.5 } });
  const next = layoutG5(packed(), { ...kept(first), seats: turned }).islands.find((i) => i.repo === repo);
  assert.ok(Math.hypot(next.x - island.x, next.z - island.z) <= Math.hypot(ground.aside.x, ground.aside.z) / 2 + 1e-6);
});
