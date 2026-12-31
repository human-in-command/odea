import test from 'node:test';
import assert from 'node:assert/strict';
import { performance } from 'node:perf_hooks';

import { CIRCUIT_GAP, DISC_PAD, circuitHierarchy, estimateProjectRadius, externalAnchorsOf, layoutProjectRadial } from '../../../web/js/network/network-circuit-layout-pure.ts';
import { bestCircularOrder, placeCircuitMacro } from '../../../web/js/network/network-circuit-macro-pure.ts';
import { CIRCUIT_GROUNDS, CIRCUIT_HUMAN, CIRCUIT_ROUTING } from '../../../web/js/network/network-circuit-tracks-pure.ts';
import { trackRouter } from '../../../web/js/network/network-circuit-routing-pure.ts';
import { mendProjects, reorderMoves } from '../../../web/js/network/network-circuit-project-tidy-pure.ts';
import { G5 } from '../../../web/js/network/network-g5-measures-pure.ts';
import { layoutG5 } from '../../../web/js/network/network-g5-pure.ts';

const EPS = 1e-6;
const far = (a, b) => Math.hypot(a.x - b.x, a.z - b.z);
const session = (id, launcher = null, repo = 'atlas') => ({ id, code: id, chain: id, launcher, repo, started: 1 });
const team = (devs, repo = 'atlas') => [session(`${repo}-po`, null, repo), session(`${repo}-lead`, `${repo}-po`, repo),
  ...Array.from({ length: devs }, (_, i) => session(`${repo}-dev${String(i).padStart(2, '0')}`, `${repo}-lead`, repo))];
const net = (id, ...ends) => ({ id, ends });
const NETS = [net('n0', 'atlas-dev00', 'atlas-dev07'), net('n1', 'atlas-dev01', 'atlas-dev08'), net('n2', 'atlas-dev02', 'atlas-po'),
  net('n3', 'atlas-dev03', 'atlas-dev05', 'atlas-dev09'), net('n4', 'atlas-lead', 'atlas-solo')];
const members = () => [...team(12), session('atlas-solo'), session('atlas-idle')];
const shuffled = (list) => list.map((v, i) => [(i * 7 + 3) % list.length, i, v]).sort((a, b) => a[0] - b[0] || b[1] - a[1]).map((t) => t[2]);
const plain = (laid) => ({ R: laid.R, head: laid.headId, seats: [...laid.seats].sort((a, b) => (a[0] < b[0] ? -1 : 1)) });

const HUMAN = { id: 'h:me' };
const entry = (sessions, nets) => ({ sessions, humans: [HUMAN], threads: nets.map((n) => ({ id: n.id, members: n.ends, human: n.ends.includes(HUMAN.id) })) });
const lay = (sessions, nets, more = {}) => layoutG5(entry(sessions.map((s) => ({ ...s })), nets), { ...G5, nets, ...more });
const placesOf = (d) => [...d.sessions].map(([id, p]) => [id, p.x, p.z]).sort((a, b) => (a[0] < b[0] ? -1 : 1));
const PROJECTS = [...members(), ...team(4, 'boreal'), ...team(2, 'cobalt')];
const TIES = [...NETS, net('x0', 'atlas-dev04', 'boreal-dev01'), net('g0', 'atlas-po', HUMAN.id), net('g1', 'boreal-dev02', HUMAN.id)];

const clearOfEachOther = (laid, gap = CIRCUIT_GAP) => {
  const all = [...laid.seats];
  for (const [i, [a, p]] of all.entries()) {
    assert.ok(Math.hypot(p.x, p.z) + laid.radii.get(a) <= laid.R - DISC_PAD + EPS, `${a} outside its disc`);
    for (const [b, q] of all.slice(i + 1)) assert.ok(far(p, q) >= laid.radii.get(a) + laid.radii.get(b) + gap - EPS, `${a} ${b} ${far(p, q)}`);
  }
};

test('two cold tabs place the same sessions at the very same spot, and a warm one holds its own', () => {
  assert.deepEqual(placesOf(lay(PROJECTS, TIES)), placesOf(lay(PROJECTS.map((s) => ({ ...s })), TIES)));
  let seats;
  for (let n = 3; n <= PROJECTS.length; n += 3) {
    const before = seats, d = lay(PROJECTS.slice(0, n), TIES, { seats });
    for (const [repo, ground] of before || []) {
      for (const [name, was] of ground.seats) assert.deepEqual(d.seats.get(repo).seats.get(name), was, `${n} ${name}`);
    }
    seats = d.seats;
  }
});

test('Reframe takes a warm tab to the very places of a cold one', () => {
  let seats;
  for (let n = 3; n <= PROJECTS.length; n += 3) seats = lay(PROJECTS.slice(0, n), TIES, { seats }).seats;
  const warm = lay(PROJECTS, TIES, { seats }), cold = lay(PROJECTS, TIES);
  const { moves, stands } = reorderMoves(cold.seats);
  const tidied = new Map([...warm.seats].map(([repo, g]) => [repo, { ...g, ...stands.get(repo), seats: new Map(g.seats) }]));
  for (const m of moves) tidied.get(m.repo).seats.set(m.name, { ...tidied.get(m.repo).seats.get(m.name), ...m.to });
  const after = placesOf(lay(PROJECTS, TIES, { seats: tidied }));
  for (const [i, [id, x, z]] of placesOf(cold).entries()) assert.ok(Math.hypot(after[i][1] - x, after[i][2] - z) <= 2, id);
});

test('a replay with sessions since gone overlaps no tower and keeps them all in their disc', () => {
  const gone = (s) => /dev0[1-4]|solo/.test(s.id);
  let seats = lay(PROJECTS, TIES).seats;
  const later = [...PROJECTS.filter((s) => !gone(s)), ...Array.from({ length: 6 }, (_, i) => session(`late${i}`, 'atlas-lead'))];
  seats = lay(later, TIES, { seats }).seats;
  for (const list of [PROJECTS, [...PROJECTS, ...later.slice(-6)].map((s) => ({ ...s })), PROJECTS.filter(gone)]) {
    const replay = lay(list, TIES, { seats, replay: true });
    seats = replay.seats;
    for (const island of replay.islands) {
      const here = island.members.map((id) => replay.sessions.get(id));
      for (const [i, p] of here.entries()) {
        assert.ok(Math.hypot(p.x - island.x, p.z - island.z) + 8.8 <= island.R + EPS, island.repo);
        for (const q of here.slice(i + 1)) assert.ok(far(p, q) >= 2 * 8.8 + CIRCUIT_GAP - EPS, `${island.repo} ${far(p, q)}`);
      }
    }
  }
});

test('a replay keeps the recorded places', () => {
  const live = lay(PROJECTS, TIES);
  const moved = new Map([...live.seats].map(([repo, g]) => [repo, { ...g, at: { x: g.at.x + 100, z: g.at.z }, seats: new Map(g.seats) }]));
  const replay = lay(PROJECTS, TIES, { seats: moved, replay: true });
  for (const [id, p] of replay.sessions) assert.ok(Math.abs(p.x - live.sessions.get(id).x - 100) < EPS, id);
});

test('a replay of a project since gone covers no project standing now', () => {
  const now = PROJECTS.filter((s) => s.repo !== 'boreal');
  let seats = lay(now, TIES, { seats: lay(PROJECTS.slice(0, 3), TIES).seats }).seats;
  seats.delete('boreal');
  for (let again = 0; again < 2; again++) {
    const replay = lay(PROJECTS, TIES, { seats, replay: true });
    seats = replay.seats;
    for (const [i, a] of replay.islands.entries()) {
      for (const b of replay.islands.slice(i + 1)) assert.ok(far(a, b) >= a.R + b.R - 1, `${a.repo} on ${b.repo}`);
    }
    const all = [...replay.sessions];
    for (const [i, [id, p]] of all.entries()) for (const [other, q] of all.slice(i + 1)) assert.ok(far(p, q) >= 2 * 8.8, `${id} ${other}`);
  }
});

test('a replay that quadruples a project keeps its disc around its towers', () => {
  const all = [session('po'), ...Array.from({ length: 6 }, (_, i) => session(`l${i}`, 'po')),
    ...Array.from({ length: 106 }, (_, i) => session(`d${String(i).padStart(3, '0')}`, `l${(i * 7 + (i % 5)) % 6}`))];
  const now = all.filter((_, i) => i === 0 || i % 9 === 1 || i % 9 === 5).slice(0, 26);
  assert.deepEqual([now.length, all.length], [26, 113]);
  const nets = all.filter((s, i) => i && i % 3 === 0).map((s, i) => net(`t${i}`, s.id, s.launcher));
  const live = lay(now, nets), replay = lay(all, nets, { seats: live.seats, replay: true });
  for (const [id, p] of live.sessions) assert.ok(far(p, replay.sessions.get(id)) < EPS, `${id} moved`);
  const [island] = replay.islands, towers = [...replay.sessions.values()];
  const centroid = { x: towers.reduce((sum, p) => sum + p.x, 0) / towers.length, z: towers.reduce((sum, p) => sum + p.z, 0) / towers.length };
  const useful = Math.max(...towers.map((p) => far(p, island))) + 8.8;
  assert.ok(island.R <= useful * 1.1, `${island.R} ${useful}`);
  assert.ok(far(centroid, island) < 30, String(far(centroid, island)));
  assert.ok(island.R <= 474, String(island.R));
  for (const [i, p] of towers.entries()) for (const q of towers.slice(i + 1)) assert.ok(far(p, q) >= 2 * 8.8 + CIRCUIT_GAP - EPS);
});

test('the order of sessions, threads and ends changes nothing', () => {
  const nets = shuffled(NETS).map((n) => ({ ...n, ends: [...n.ends].reverse() }));
  assert.deepEqual(plain(layoutProjectRadial(shuffled(members()), nets)), plain(layoutProjectRadial(members(), NETS)));
  assert.deepEqual(placesOf(lay(shuffled(PROJECTS), shuffled(TIES))), placesOf(lay(PROJECTS, TIES)));
});

test('labels, roles, goals, tools and models are never read', () => {
  const dressed = (word) => members().map((s) => new Proxy({ ...s, label: word, role: word, goal: word, tool: word, model: word }, {
    get(target, key) {
      assert.ok(!['label', 'role', 'goal', 'tool', 'model'].includes(key), `read ${String(key)}`);
      return target[key];
    },
  }));
  assert.deepEqual(plain(layoutProjectRadial(dressed('lead'), NETS)), plain(layoutProjectRadial(dressed('dev'), NETS)));
});

const chain = (n) => Array.from({ length: n }, (_, i) => session(`c${i}`, i ? `c${i - 1}` : null));
const SHAPES = {
  none: [], one: [session('a')], two: [session('a'), session('b', 'a')], three: chain(3),
  flat: Array.from({ length: 9 }, (_, i) => session(`f${i}`)),
  devs: team(12), deep: [...chain(4), session('d0', 'c1'), session('d1', 'c2'), session('d2', 'c2')],
  peers: [...team(4, 'left'), ...team(4, 'right'), session('lost')].map((s) => ({ ...s, repo: 'atlas' })),
  wide: [...team(30), ...team(3, 'side'), session('s0'), session('s1')].map((s) => ({ ...s, repo: 'atlas' })),
};

test('nobody overlaps and everybody stands inside the disc, whatever the shape', () => {
  for (const [name, list] of Object.entries(SHAPES)) {
    const ids = list.map((s) => s.id);
    const nets = ids.slice(1).filter((_, i) => i % 2 === 0).map((id, i) => net(`t${i}`, id, ids[(i * 5) % ids.length]));
    const laid = layoutProjectRadial(list, nets);
    assert.equal(laid.seats.size, list.length, name);
    clearOfEachOther(laid);
  }
});

test('a launched session stands beyond its launcher, inside the sector of its family', () => {
  const laid = layoutProjectRadial(members(), []), at = (id) => laid.seats.get(id);
  assert.equal(laid.headId, 'atlas-po');
  assert.deepEqual(['atlas-po', 'atlas-lead', 'atlas-dev00'].map((id) => laid.ranks.get(id)), [2, 1, 0]);
  const devs = members().filter((s) => s.id.includes('-dev'));
  for (const dev of devs) assert.ok(far(at(dev.id), at('atlas-po')) > far(at('atlas-lead'), at('atlas-po')), dev.id);
});

test('lineage follows successors and breaks a cycle the same way every time', () => {
  const heir = { ...session('new'), handoffCodes: ['old'] };
  assert.equal(circuitHierarchy([heir, session('kid', 'old')]).parent.get('kid'), 'new');
  const live = { ...session('kid'), live_launcher_code: 'b', launcher_code: 'a' };
  assert.equal(circuitHierarchy([session('a'), session('b'), live]).parent.get('kid'), 'b');
  const loop = [session('a', 'c'), session('b', 'a'), session('c', 'b')];
  const { parent, roots } = circuitHierarchy(loop);
  assert.equal(roots.length, 1);
  assert.deepEqual(circuitHierarchy([...loop].reverse()).parent, parent);
  clearOfEachOther(layoutProjectRadial(loop, []));
});

test('those the human talks with face the human, and a liaison faces its partner', () => {
  const human = new Map([['h:me', { x: 0, z: 600 }]]), partner = new Map([['other', { x: -700, z: 0 }]]);
  const toward = (laid, id, at) => (laid.seats.get(id).x * at.x + laid.seats.get(id).z * at.z) / Math.hypot(at.x, at.z);
  const asks = layoutProjectRadial(team(10), [net('g', 'atlas-dev04', 'h:me')], human, { portal: { x: 0, z: 1 } });
  assert.ok(toward(asks, 'atlas-dev04', { x: 0, z: 1 }) > 0);
  const liaises = layoutProjectRadial(team(10), [net('x', 'atlas-dev06', 'other')], partner, { portal: { x: 0, z: 1 } });
  assert.ok(toward(liaises, 'atlas-dev06', { x: -1, z: 0 }) > 0);
  assert.deepEqual([...externalAnchorsOf({ x: 10, z: 0 }, new Set(['a']), [net('t', 'a', 'b')], () => ({ x: 30, z: 5 }))], [['b', { x: 20, z: 5 }]]);
});

const sides = (a, b, c) => Math.sign((b.x - a.x) * (c.z - a.z) - (b.z - a.z) * (c.x - a.x));
const crossings = (seats, nets) => {
  const lines = nets.flatMap(({ ends }, k) => {
    const p = ends.map((e) => seats.get(e)), mid = { x: p.reduce((s, q) => s + q.x, 0) / p.length, z: p.reduce((s, q) => s + q.z, 0) / p.length };
    return p.length === 2 ? [[p[0], p[1], k]] : p.map((q) => [q, mid, k]);
  });
  return lines.reduce((sum, [a, b, k], i) => sum + lines.slice(i + 1).filter(([c, d, o]) => o !== k
    && sides(a, b, c) * sides(a, b, d) < 0 && sides(c, d, a) * sides(c, d, b) < 0).length, 0);
};

test('the search crosses fewer threads than the order of names, and the router lays every track', () => {
  const nets = Array.from({ length: 6 }, (_, i) => net(`t${i}`, `atlas-dev0${i}`, `atlas-dev${String(i + 6).padStart(2, '0')}`));
  const laid = layoutProjectRadial(team(12), nets), unsearched = layoutProjectRadial(team(12).map((s) => ({ ...s })), []);
  assert.ok(crossings(laid.seats, nets) < crossings(unsearched.seats, nets), `${crossings(laid.seats, nets)} ${crossings(unsearched.seats, nets)}`);

  const d = lay(PROJECTS, TIES);
  const towers = [...PROJECTS.map((s) => ({ id: s.id, repo: s.repo, x: d.sessions.get(s.id).x, z: d.sessions.get(s.id).z, r: 8.8 })),
    { id: 'h:me', repo: '', x: 0, z: 0, r: CIRCUIT_HUMAN }];
  const router = trackRouter(towers, d.islands, TIES, new Map(), { ...CIRCUIT_ROUTING, human: 'h:me' });
  router.lay();
  assert.equal(router.board.size, TIES.length);
});

test('a newcomer or a departure moves no tower, a new project pushes no other, and a reload with the same data changes nothing', () => {
  const first = lay(PROJECTS, TIES), held = (sessions) => lay(sessions, TIES, { seats: first.seats });
  assert.deepEqual(placesOf(held(PROJECTS)), placesOf(first));
  const later = { arrival: [...PROJECTS, session('late', 'atlas-lead')], departure: PROJECTS.filter((s) => s.id !== 'atlas-dev05'),
    project: [...PROJECTS, ...team(3, 'delta')] };
  for (const [kind, sessions] of Object.entries(later)) {
    const d = held(sessions);
    for (const [id, was] of first.sessions) if (d.sessions.has(id)) assert.ok(far(d.sessions.get(id), was) < EPS, `${kind} moved ${id}`);
  }
  const { islands } = held(later.project), added = islands.find((i) => i.repo === 'delta');
  for (const other of islands) if (other !== added) assert.ok(far(added, other) >= added.R + other.R, other.repo);
});

test('a newcomer sits by what it talks to, clear of the other towers', () => {
  const first = lay(PROJECTS, TIES), nets = [...TIES, net('late', 'late', 'atlas-dev03')];
  const d = lay([...PROJECTS, session('late', 'atlas-lead')], nets, { seats: first.seats });
  const at = d.sessions.get('late'), partner = d.sessions.get('atlas-dev03');
  const others = [...d.sessions].filter(([id]) => id.startsWith('atlas-')).map(([, p]) => p);
  for (const p of others) assert.ok(far(at, p) > 2 * CIRCUIT_GAP / 3, `${far(at, p)}`);
  assert.ok(others.filter((p) => far(p, partner) < far(at, partner)).length < others.length / 2);
});

test('a session out of sight finds its very place again, nobody took it meanwhile', () => {
  const first = lay(PROJECTS, TIES), gone = PROJECTS.find((s) => s.id === 'atlas-dev05'), here = PROJECTS.filter((s) => s !== gone);
  const arrivals = [1, 2, 3].map((i) => session(`late${i}`, 'atlas-lead'));
  const away = layoutG5({ ...entry([...here, ...arrivals].map((s) => ({ ...s })), TIES), unseen: [{ ...gone }] }, { ...G5, nets: TIES, seats: first.seats });
  const back = lay([...PROJECTS, ...arrivals], TIES, { seats: away.seats });
  assert.ok(far(back.sessions.get(gone.id), first.sessions.get(gone.id)) < EPS);
  for (const [id, was] of away.sessions) assert.ok(far(back.sessions.get(id), was) < EPS, id);
});

test('a cold layout needs no or little mending', () => {
  const { seats } = lay(PROJECTS, TIES), repos = [...seats.keys()];
  assert.ok(mendProjects({ repos, sessions: PROJECTS, seats, nets: TIES, human: 'h:me' }).length <= 2);
});

test('a lone session talking to another project does not blow its disc up', () => {
  const list = [...team(4), session('atlas-solo')], outside = new Map([['other', { x: -900, z: 300 }]]);
  const quiet = layoutProjectRadial(list, []), liaised = layoutProjectRadial(list, [net('x', 'atlas-solo', 'other')], outside);
  assert.ok(liaised.R < quiet.R * 1.2, `${liaised.R} ${quiet.R}`);
  const minor = [...team(8), session('side'), session('side-kid', 'side')];
  assert.ok(layoutProjectRadial(minor, [net('x', 'side-kid', 'other')], outside).R < layoutProjectRadial(minor, []).R * 1.2);
});

const world = (draw) => {
  const sessions = [], projects = 1 + draw(8), count = 9 + draw(22);
  for (let i = 0; i < count; i++) {
    const repo = `p${i < projects ? i : draw(projects)}`, same = sessions.filter((s) => s.repo === repo);
    sessions.push(session(`s${i}`, same.length && draw(4) ? same[draw(Math.min(3, same.length))].code : null, repo));
  }
  const nets = Array.from({ length: draw(30) }, (_, i) => net(`n${i}`, ...new Set([`s${draw(count)}`, draw(6) ? `s${draw(count)}` : 'h:me'])))
    .filter((n) => n.ends.length > 1);
  return { sessions, nets };
};

test('on the screen no two project discs overlap, over many shapes of work', () => {
  let seed = 1;
  const draw = (n) => { seed = (seed * 48271) % 2147483647; return seed % n; };
  for (let t = 0; t < 120; t++) {
    const { sessions, nets } = world(draw), { islands } = lay(sessions, nets);
    for (const [i, a] of islands.entries()) for (const b of islands.slice(i + 1)) {
      assert.ok(far(a, b) >= a.R + b.R - 1, `world ${t}: ${a.repo} on ${b.repo}`);
    }
  }
});

const twelve = Array.from({ length: 12 }, (_, i) => ({ repo: `p${String(i).padStart(2, '0')}`, R: 60 + (i % 5) * 40 }));
const EDGES = [{ a: 'p00', b: 'p06', w: 3 }, { a: 'p01', b: 'p07', w: 1 }, { a: 'p02', b: 'p11', w: 2 }];

test('twelve grounds keep clear of each other and of the human, whatever their order', () => {
  const grounds = placeCircuitMacro(twelve, EDGES, new Map([['p05', 4]]));
  const all = [...grounds.values()];
  assert.equal(all.length, 12);
  for (const [i, g] of all.entries()) {
    assert.ok(Math.hypot(g.x, g.z + 40) >= CIRCUIT_GROUNDS.clear + g.R, g.repo);
    for (const o of all.slice(i + 1)) assert.ok(far(g, o) >= g.R + o.R, `${g.repo} ${o.repo}`);
  }
  assert.ok(Math.hypot(grounds.get('p05').x, grounds.get('p05').z) <= Math.min(...all.map((g) => Math.hypot(g.x, g.z))) + 60);
  assert.deepEqual(placeCircuitMacro(shuffled(twelve), shuffled(EDGES), new Map([['p05', 4]])), grounds);
});

test('the first by name of the two largest grounds stands on the left', () => {
  for (const sizes of [[200, 190, 80], [190, 200, 80]]) {
    const grounds = placeCircuitMacro(sizes.map((R, i) => ({ repo: `r${i}`, R })), [], new Map());
    assert.ok(grounds.get('r0').x < 0 && grounds.get('r1').x !== grounds.get('r0').x);
  }
});

test('projects that talk stand side by side around the circle', () => {
  const ties = [[0, 3, 1], [1, 4, 1], [2, 5, 1]];
  const order = bestCircularOrder(6, ties), seat = (i) => order.indexOf(i);
  assert.equal(order[0], 0);
  for (const [a, b] of ties) assert.ok([1, 3, 5].includes(Math.abs(seat(a) - seat(b))), order.join());
  assert.equal(bestCircularOrder(12, [[0, 6, 2], [1, 7, 1]]).length, 12);
});

test('a project lent to a team keeps straddling its quarter', () => {
  const sharing = { teams: [{ id: 2, name: 'Core' }], organization: { name: 'Acme' } };
  const sessions = [...team(3), ...team(2, 'boreal'), { ...session('lent', null, 'atlas'), isMine: true, liaisonTeams: [2] }];
  const d = layoutG5({ ...entry(sessions, []), sharing }, { ...G5 });
  assert.deepEqual(d.islands.map((i) => i.repo).sort(), ['atlas', 'boreal']);
  assert.ok(d.islands.every((i) => Number.isFinite(i.x) && Number.isFinite(i.z)));
});

test('the estimate stays close to the radius laid out', () => {
  for (const [name, list] of Object.entries(SHAPES)) {
    if (!list.length) continue;
    const { R } = layoutProjectRadial(list, []), guess = estimateProjectRadius(list, []);
    assert.ok(guess >= R * 0.95 && guess <= R * 1.3, `${name} ${guess} ${R}`);
  }
});

test('a screen of thirty sessions is laid out within 50 ms', () => {
  const sessions = [...team(14), ...team(8, 'boreal'), ...team(2, 'cobalt')];
  const nets = sessions.flatMap((s, i) => (i % 2 ? [net(`t${i}`, s.id, sessions[(i * 7) % sessions.length].id)] : []));
  const timed = (run) => {
    const renamed = nets.map((n) => ({ ...n, id: `${n.id}-${run}` }));
    const from = performance.now();
    lay(sessions, renamed);
    return performance.now() - from;
  };
  timed(0);
  const took = [1, 2, 3, 4, 5].map(timed);
  assert.ok(Math.min(...took) < 50, took.join(' '));
});

test('on 3 to 6 projects, every disc stays clear of the tower sightlines of the discs in front', () => {
  for (const n of [3, 4, 5, 6]) {
    const all = [...placeCircuitMacro(Array.from({ length: n }, (_, i) => ({ repo: `r${i}`, R: 70 + (n - i) * 15 })), [], new Map()).values()];
    for (const [i, a] of all.entries()) for (const b of all.slice(i + 1)) {
      if (Math.abs(a.z - b.z) > 20) assert.ok(Math.abs(a.x - b.x) >= (a.R + b.R) * 0.95, `${n}: ${a.repo} hidden by ${b.repo}`);
    }
  }
});

test('a launched session with no thread stays nearer its launcher than the rest of the project', () => {
  const list = [session('po'), ...[1, 2, 3].map((t) => session(`lead${t}`, 'po')),
    ...Array.from({ length: 21 }, (_, k) => session(`dev${String(k).padStart(2, '0')}`, `lead${1 + (k % 3)}`))];
  const talkers = list.slice(1, 14), nets = Array.from({ length: 6 }, (_, i) => net(`t${i}`, talkers[i].id, talkers[12 - i].id));
  const { seats } = layoutProjectRadial(list, nets), mean = (all) => all.reduce((s, v) => s + v, 0) / all.length;
  const quiet = list.filter((s) => s.launcher && !nets.some((n) => n.ends.includes(s.id)));
  const own = mean(quiet.map((s) => far(seats.get(s.id), seats.get(s.launcher))));
  const any = mean(quiet.flatMap((s) => list.filter((o) => o !== s).map((o) => far(seats.get(s.id), seats.get(o.id)))));
  assert.ok(own < any * 0.8, `${own} ${any}`);
});

test('large towers take their own room', () => {
  const list = team(8);
  const heavy = Array.from({ length: 22 }, (_, k) => net(`heavy${k}`, 'atlas-dev01', 'atlas-dev02', 'atlas-dev03'));
  const laid = layoutProjectRadial(list, heavy);
  assert.equal(laid.radii.get('atlas-dev01'), 26.4);
  assert.equal(laid.radii.get('atlas-po'), 8.8);
  clearOfEachOther(laid);
});

test('who works or fills its context changes no place', () => {
  const busy = PROJECTS.map((s, i) => ({ ...s, working: i % 2 === 0, pct: 90 }));
  assert.deepEqual([...lay(busy, TIES).sessions].map(([id, p]) => [id, p.x, p.z]), [...lay(PROJECTS, TIES).sessions].map(([id, p]) => [id, p.x, p.z]));
});

test('a launcher and its launched who share a thread of two stand next to each other', () => {
  const list = team(6), { seats } = layoutProjectRadial(list, [net('t', 'atlas-lead', 'atlas-dev03')]);
  const others = list.filter((s) => s.id.includes('-dev')).map((s) => far(seats.get('atlas-lead'), seats.get(s.id)));
  assert.ok(far(seats.get('atlas-lead'), seats.get('atlas-dev03')) <= Math.max(...others) + EPS);
});

test('a departure leaves no hole in the disc', () => {
  const before = layoutProjectRadial(team(20), []), after = layoutProjectRadial(team(4), []);
  assert.equal(after.seats.size, 6);
  assert.ok(after.R < before.R);
});

test('an arrival is placed beyond its launcher at once', () => {
  const { seats } = layoutProjectRadial([...team(3), session('atlas-new', 'atlas-lead')], []);
  assert.ok(far(seats.get('atlas-new'), seats.get('atlas-po')) > far(seats.get('atlas-lead'), seats.get('atlas-po')));
});

test('a small team stays tight and a large family stands on several rows', () => {
  const two = layoutProjectRadial(team(2), []);
  assert.ok(two.R <= 110 && far(two.seats.get('atlas-lead'), two.seats.get('atlas-dev00')) <= 70, String(two.R));
  for (const [kids, most] of [[30, 224], [60, 368]]) {
    const laid = layoutProjectRadial([session('po'), ...Array.from({ length: kids }, (_, i) => session(`k${i}`, 'po'))], []);
    assert.ok(laid.R <= most, `${kids} ${laid.R}`);
    clearOfEachOther(laid);
  }
});

const REFERENCE_TEAMS = { le: ['dc1', 'dc3', 'd2698', 'd2642', 'd2676'], lc: ['d1641', 'd2613', 'dsse', 'dsync'], la: ['d2324', 'd1840', 'd2329', 'dcred'] };
const REFERENCE_ENDS = ['h po', 'h po grd', 'po le lc la', 'po le exp', 'le dc1', 'le dc3 exp', 'le d2698', 'le d2642', 'le d2676', 'dc1 dc3',
  'lc d1641', 'lc d2613', 'lc dsse', 'lc dsync', 'd1641 d2613', 'la d2324', 'la d1840', 'la d2329', 'la dcred', 'd1840 dcred', 'dsse le', 'la lc',
  'dsync d2324', 'lia lc', 'lia ext', 'lia d2613 ext'];

test('the reference day of 21 sessions and 26 threads lays at most 2 visible crossings', () => {
  const list = [session('po'), ...Object.keys(REFERENCE_TEAMS).map((lead) => session(lead, 'po')),
    ...Object.entries(REFERENCE_TEAMS).flatMap(([lead, devs]) => devs.map((dev) => session(dev, lead))),
    ...['exp', 'grd', 'lia', 'vei'].map((id) => session(id))];
  const nets = REFERENCE_ENDS.map((ends, i) => net(`t${i}`, ...ends.split(' ')));
  assert.deepEqual([list.length, nets.length], [21, 26]);
  const outside = new Map([['h', { x: 460, z: -70 }], ['ext', { x: 340, z: -340 }]]);
  const laid = layoutProjectRadial(list, nets, outside, { portal: outside.get('h') });
  assert.ok(laid.R <= 270, String(laid.R));
  const towers = [...list.map((s) => ({ id: s.id, repo: 'atlas', ...laid.seats.get(s.id), r: laid.radii.get(s.id) })),
    ...[...outside].map(([id, at]) => {
      const k = (laid.R + 105) / Math.hypot(at.x, at.z);
      return { id, repo: id === 'h' ? '' : 'ext', x: at.x * k, z: at.z * k, r: id === 'h' ? CIRCUIT_HUMAN : 22 };
    })];
  const router = trackRouter(towers, [{ repo: 'atlas', x: 0, z: 0, R: laid.R }], nets, new Map(), { ...CIRCUIT_ROUTING, human: 'h' });
  router.lay();
  const parts = [...router.board].flatMap(([id, way]) => way.tracks.flatMap((t) => (t.drawn || t.points).slice(1)
    .map((b, i) => [(t.drawn || t.points)[i], b, id])));
  const seen = parts.flatMap(([a, b, k], i) => parts.slice(i + 1).filter(([c, e, o]) => {
    if (o === k || !(sides(a, b, c) * sides(a, b, e) < 0 && sides(c, e, a) * sides(c, e, b) < 0)) return false;
    const before = (b.x - a.x) * (c.z - a.z) - (b.z - a.z) * (c.x - a.x), after = (b.x - a.x) * (e.z - a.z) - (b.z - a.z) * (e.x - a.x);
    const at = { x: c.x + (e.x - c.x) * before / (before - after), z: c.z + (e.z - c.z) * before / (before - after) };
    return !towers.some((tower) => far(tower, at) < tower.r + 2);
  }));
  assert.ok(seen.length <= 2, String(seen.length));
});

test('a crowded view stays compact, its two largest grounds on either side of the human', () => {
  const projects = [240, 220, 110, 100, 95, 75, 65, 35, 35].map((R, i) => ({ repo: `p${i}`, R }));
  const edges = projects.flatMap((p, i) => [0, 1].filter((j) => i !== j && (i + j) % 3 !== 2).map((j) => ({ a: p.repo, b: `p${j}`, w: 1 })));
  const all = [...placeCircuitMacro(projects, edges, new Map([['p0', 1], ['p1', 1], ['p3', 1], ['p4', 1]])).values()];
  const span = (axis) => Math.max(...all.map((g) => g[axis] + g.R)) - Math.min(...all.map((g) => g[axis] - g.R));
  assert.ok(span('x') / span('z') <= 1.6, `${span('x') / span('z')}`);
  const [a, b] = ['p0', 'p1'].map((repo) => all.find((g) => g.repo === repo));
  assert.ok(a.x * b.x < 0, `${a.x} ${b.x}`);
});
