// when an element arrives in the Network view, only it moves — what moves, where the
// new one is born, the bounded speed, and the rebuild that distinguishes a period
// change.
import assert from 'node:assert/strict';

const R = await import(new URL('../../../web/js/network/network-pure.js', import.meta.url));

let n = 0, echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.log(`# ÉCHEC : ${nom}\n#   ${e.message.split('\n')[0]}`); }
}

// A thread t1 (at the center) and its two sessions a, b of the agora repository; a
// thread t2 on the right with session c; the human emma in t1.
const pose = (id, x, y, o = {}) => ({ id, x, y, z: 0, pinned: false, isThread: false, repo: null, ...o });
const SCENE = [
  pose('t1', 0, 0, { isThread: true }), pose('a', -40, 0, { repo: 'agora' }), pose('b', 0, 40, { repo: 'agora' }),
  pose('t2', 200, 0, { isThread: true }), pose('c', 240, 0, { repo: 'nexus' }), pose('emma', 0, -40),
];
const LIENS = [{ a: 'a', b: 't1', key: 't1|a' }, { a: 'b', b: 't1', key: 't1|b' }, { a: 'c', b: 't2', key: 't2|c' },
  { a: 'emma', b: 't1', key: 't1|emma' }];
const CONNUS = new Set(SCENE.map((x) => x.id));
const LIENS_CONNUS = new Set(LIENS.map((l) => l.key));
const neuf = (id, o = {}) => ({ id, x: undefined, y: undefined, z: undefined, pinned: false, isThread: false, repo: null, ...o });
const dist = (p, q) => Math.hypot(p.x - q.x, p.y - q.y);

cas('nothing new (a refresh, a departure): nobody moves, nothing to seed', () => {
  const { mobiles, positions } = R.arrivalPlan(SCENE, LIENS, { connus: CONNUS, knownLinks: LIENS_CONNUS });
  assert.equal(mobiles.size, 0);
  assert.equal(positions.size, 0);
  // a departure: c and t2 are gone, the others stay pinned
  const reste = SCENE.filter((x) => x.id !== 'c' && x.id !== 't2');
  const d = R.arrivalPlan(reste, LIENS.slice(0, 2), { connus: CONNUS, knownLinks: LIENS_CONNUS });
  assert.equal(d.mobiles.size, 0);
});

cas('a new session in t1: only it moves, seeded near t1 and not at the scene center', () => {
  const noeuds = [...SCENE, neuf('d', { repo: 'agora' })];
  const liens = [...LIENS, { a: 'd', b: 't1', key: 't1|d' }];
  const { mobiles, positions } = R.arrivalPlan(noeuds, liens, { connus: CONNUS, knownLinks: LIENS_CONNUS });
  assert.deepEqual([...mobiles], ['d']);
  const q = positions.get('d');
  assert.ok(Math.abs(dist(q, { x: 0, y: 0 }) - R.ARRIVAL.rayon) < 1e-9, 'à `rayon` de son fil');
  assert.equal(q.z, 0);
  assert.ok(!positions.has('a') && !positions.has('t1'), 'les posés ne sont pas resemés');
});

cas('seeding moves away from the graph center, toward its neighbors', () => {
  const noeuds = [...SCENE, neuf('e', { repo: 'nexus' })];
  const liens = [...LIENS, { a: 'e', b: 't2', key: 't2|e' }];
  const q = R.arrivalPlan(noeuds, liens, { connus: CONNUS, knownLinks: LIENS_CONNUS }).positions.get('e');
  assert.ok(q.x > 200, `semé vers l’extérieur (x = ${q.x})`);
});

cas('a new thread between two placed sessions: at the centroid of its participants, only it moves', () => {
  const noeuds = [...SCENE, neuf('t3', { isThread: true })];
  const liens = [...LIENS, { a: 'a', b: 't3', key: 't3|a' }, { a: 'c', b: 't3', key: 't3|c' }];
  const { mobiles, positions } = R.arrivalPlan(noeuds, liens, { connus: CONNUS, knownLinks: LIENS_CONNUS });
  // the lines t3|a and t3|c are new, but to a new node: a and c stay pinned
  assert.deepEqual([...mobiles], ['t3']);
  const q = positions.get('t3');
  assert.ok(dist(q, { x: 100, y: 0 }) <= R.ARRIVAL.rayon + 1e-9);
});

cas('a new participation: only the session (not the thread) moves', () => {
  const liens = [...LIENS, { a: 'a', b: 't2', key: 't2|a' }];
  const { mobiles, positions } = R.arrivalPlan(SCENE, liens, { connus: CONNUS, knownLinks: LIENS_CONNUS });
  assert.deepEqual([...mobiles], ['a']);
  assert.equal(positions.size, 0, 'rien à semer : tout est déjà posé');
});

cas('a human writing in a new thread moves, a manually pinned node never does', () => {
  const liens = [...LIENS, { a: 'emma', b: 't2', key: 't2|emma' }];
  assert.deepEqual([...R.arrivalPlan(SCENE, liens, { connus: CONNUS, knownLinks: LIENS_CONNUS }).mobiles], ['emma']);
  const epingle = SCENE.map((x) => (x.id === 'emma' ? { ...x, pinned: true } : x));
  assert.equal(R.arrivalPlan(epingle, liens, { connus: CONNUS, knownLinks: LIENS_CONNUS }).mobiles.size, 0);
});

cas('a new thread and its new sessions: sessions near their repository, thread between them', () => {
  const noeuds = [...SCENE, neuf('t4', { isThread: true }), neuf('f', { repo: 'nexus' }), neuf('g', { repo: 'nexus' })];
  const liens = [...LIENS, { a: 'f', b: 't4', key: 't4|f' }, { a: 'g', b: 't4', key: 't4|g' }];
  const { mobiles, positions } = R.arrivalPlan(noeuds, liens, { connus: CONNUS, knownLinks: LIENS_CONNUS });
  assert.deepEqual([...mobiles].sort(), ['f', 'g', 't4']);
  for (const id of ['f', 'g', 't4']) {
    const q = positions.get(id);
    assert.ok(Number.isFinite(q.x) && Number.isFinite(q.y) && Number.isFinite(q.z), id);
    assert.ok(dist(q, { x: 240, y: 0 }) < 3 * R.ARRIVAL.rayon, `${id} près de c, la session nexus (${q.x}, ${q.y})`);
  }
});

cas('two newcomers at the same spot are not seeded on top of each other', () => {
  const noeuds = [...SCENE, neuf('d'), neuf('e')];
  const liens = [...LIENS, { a: 'd', b: 't2', key: 't2|d' }, { a: 'e', b: 't2', key: 't2|e' }];
  const { positions } = R.arrivalPlan(noeuds, liens, { connus: CONNUS, knownLinks: LIENS_CONNUS });
  assert.ok(dist(positions.get('d'), positions.get('e')) > R.ARRIVAL.rayon / 2);
});

cas('a newcomer without neighbor or known repository: at the graph center, at radius', () => {
  const noeuds = [...SCENE, neuf('seul')];
  const q = R.arrivalPlan(noeuds, LIENS, { connus: CONNUS, knownLinks: LIENS_CONNUS }).positions.get('seul');
  const cx = SCENE.reduce((s, x) => s + x.x, 0) / SCENE.length, cy = SCENE.reduce((s, x) => s + x.y, 0) / SCENE.length;
  assert.ok(Math.abs(dist(q, { x: cx, y: cy }) - R.ARRIVAL.rayon) < 1e-9);
});

cas('those still settling stay mobile; a known node without position is re-seeded', () => {
  const { mobiles } = R.arrivalPlan(SCENE, LIENS, { connus: CONNUS, knownLinks: LIENS_CONNUS, enCours: new Set(['b', 'parti']) });
  assert.deepEqual([...mobiles], ['b']);
  const sansPos = SCENE.map((x) => (x.id === 'c' ? { ...x, x: NaN } : x));
  const r = R.arrivalPlan(sansPos, LIENS, { connus: CONNUS, knownLinks: LIENS_CONNUS });
  assert.deepEqual([...r.mobiles], ['c']);
  assert.ok(dist(r.positions.get('c'), { x: 200, y: 0 }) <= R.ARRIVAL.rayon + 1e-9);
});

cas('nothing placed (opening): nothing to seed, full layout keeps control', () => {
  const vierge = SCENE.map((x) => neuf(x.id, { isThread: x.isThread }));
  const r = R.arrivalPlan(vierge, LIENS, { connus: new Set() });
  assert.equal(r.positions.size, 0);
});

cas('deterministic; input is not mutated', () => {
  const noeuds = [...SCENE, neuf('d'), neuf('t3', { isThread: true })];
  const liens = [...LIENS, { a: 'd', b: 't3', key: 't3|d' }, { a: 'a', b: 't3', key: 't3|a' }];
  const avant = JSON.stringify(noeuds);
  const x = R.arrivalPlan(noeuds, liens, { connus: CONNUS, knownLinks: LIENS_CONNUS });
  const y = R.arrivalPlan(noeuds, liens, { connus: CONNUS, knownLinks: LIENS_CONNUS });
  assert.deepEqual([...x.positions], [...y.positions]);
  assert.equal(JSON.stringify(noeuds), avant);
});

cas('arrivalBrake: below ceiling nothing changes, above it speed returns to ceiling', () => {
  assert.equal(R.arrivalBrake(1, 1, 0, 2.5), 1);
  const k = R.arrivalBrake(30, 40, 0, 2.5);
  assert.ok(Math.abs(Math.hypot(30 * k, 40 * k) - 2.5) < 1e-9);
  assert.equal(R.arrivalBrake(0, 0, 0), 1);
});

cas('decide tells whether rebuild comes from a period change (full layout)', () => {
  const e = R.decide(R.rebuildState(), { signature: 'a', nodesSig: 'n', glissement: false, framed: false, periodChanged: false }).state;
  const arrivee = R.decide(e, { signature: 'b', nodesSig: 'n2', glissement: false, framed: true, periodChanged: false });
  assert.equal(arrivee.reconstruire, true);
  assert.equal(arrivee.period, false);
  const periode = R.decide(e, { signature: 'b', nodesSig: 'n2', glissement: false, framed: true, periodChanged: true });
  assert.equal(periode.period, true);
  // period changed during a drag: the replayed rebuild finds it again
  const differe = R.decide(e, { signature: 'b', nodesSig: 'n2', glissement: true, framed: true, periodChanged: true });
  assert.equal(differe.reconstruire, false);
  const rejoue = R.decide(differe.state, { signature: 'b', nodesSig: 'n2', glissement: false, framed: true, periodChanged: false });
  assert.equal(rejoue.period, true);
});

console.log(`${n - echecs}/${n} cas verts`);
process.exit(echecs ? 1 : 0);
