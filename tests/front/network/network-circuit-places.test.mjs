import test from 'node:test';
import assert from 'node:assert/strict';

import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const finder = (entries) => (_, code) => entries.get(code);

const env = installFakeDom();
env.mountNetworkDom();
localStorage.setItem('odea_circuit_new', '1');
localStorage.setItem('odea-network-rendering', 'circuit');

const EPOCH = 1.79e12;
let clock = 1000, timerId = 0;
const timers = new Map(), workers = [], posts = [];
performance.now = () => clock;
Date.now = () => EPOCH + clock;
globalThis.setTimeout = (run, ms = 0) => { timers.set(++timerId, { run, at: clock + ms }); return timerId; };
globalThis.clearTimeout = (id) => { timers.delete(id); };
globalThis.requestAnimationFrame = () => 1;
globalThis.Worker = class {
  constructor() { this.on = {}; workers.push(this); }
  addEventListener(type, fn) { this.on[type] = fn; }
  postMessage(data) {
    this.tidies ||= !!data.tidy || typeof data.plan === 'string';
    this.job = { data: structuredClone(data), at: clock + (data.tidy ? 300 : 0) };
    posts.push({ worker: this, data: this.job.data });
  }
  terminate() { this.over = true; }
};

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
await load('network/network.ts');
const { graph } = await load('network/network-graph.ts');
const { stepTidy } = await load('network/network-circuit-tidy.ts');
const { answerTidy } = await load('network/network-circuit-worker.ts');
const { g5Model } = await load('network/network-g5-window-pure.ts');
const { circuitPlanKey, searchCircuitPlan } = await load('network/network-g5-layout-pure.ts');
const { trackRouter } = await load('network/network-circuit-routing-pure.ts');
const { forgetLayout, setG5 } = await load('network/network-g5.ts');
const { restScene } = await load('network/network-bundle.ts');
const { installForces } = await load('network/network-force-fields.ts');
const { setCurrent } = await load('shell/state.ts');
const { loadNetwork } = await load('network/network.ts');
const { applyRendered } = await load('network/network-render-switch.ts');
const { selectRendered } = await load('network/network-renders.ts');
const { paletteScene } = await load('network/network-palette.ts');
setCurrent('reseau');

const V = createFakeVendor3D();
V.THREE.Color.prototype.getHex = () => 0xffffff;
V.THREE.LineLoop ??= class extends V.THREE.Line { computeLineDistances() {} };
const camera = { fov: 18, position: new V.THREE.Vector3(0, 800, 800), matrixWorld: {}, getWorldDirection: (v) => v, lookAt() {}, updateMatrixWorld() {} };
let force, engineUntil = 0;
const G = {
  camera: () => camera, controls: () => ({ target: new V.THREE.Vector3() }), scene: () => ({ add() {}, remove() {} }),
  d3ReheatSimulation() { engineUntil = clock + 4000; }, graphData: () => ({ nodes: [...graph.nodes.values()], links: [] }),
  d3Force(name, fn) { if (fn && name === 'g5') force = fn; return { strength() {} }; }, cooldownTime() {}, pauseAnimation() {}, resumeAnimation() {}, refresh() {}, cameraPosition() { return G; },
  nodeThreeObject() { return G; }, linkVisibility() { return G; }, linkCurvature() { return G; }, renderer: () => ({ setPixelRatio() {} }),
};
installForces(G);
const host = env.doc.querySelector('#scene');
host.contains = () => true;
Object.assign(graph, { V, G, host, hviz: new Map(), tviz: new Map(), labels: new Map() });

const team = (repo, n) => Array.from({ length: n }, (_, i) => ({ id: `s:${repo}${i}`, repo, launcher: i ? `${repo}0` : null }));
const SESSIONS = [...team('atlas', 9), ...team('boreal', 6), ...team('cedar', 4), ...team('delta', 3)];
const thread = (id, ...ends) => ({ id: `t:${id}`, ends: ends.map((e) => `s:${e}`) });
const BEFORE = [thread(1, 'atlas1', 'atlas5'), thread(2, 'boreal0', 'cedar0')];
const AFTER = [...BEFORE, thread(3, 'atlas2', 'delta0'), thread(4, 'atlas3', 'atlas7'), thread(5, 'boreal2', 'delta1'), thread(6, 'atlas4', 'delta2')];
const ORGANIZATION = { teams: [{ id: 2, name: 'Core', peers: [{ handle: 'peer', name: 'Peer', hasMachine: true }] }], standalonePeers: [], organization: { name: 'Acme' } };

let lent = new Set();
function read(threads, sessions = SESSIONS) {
  const was = graph.nodes, nodes = new Map(), links = new Map();
  const node = (id, facts) => nodes.set(id, Object.assign(was.get(id) || { id }, facts)).get(id);
  node('h:me', { humain: { handle: 'me' } });
  sessions.forEach((s, i) => node(s.id, { sess: { code: s.id.slice(2), chain: s.id.slice(2), repo: s.repo, live_launcher_code: s.launcher,
    started_at: new Date(EPOCH - 1e7 + i * 1000).toISOString(), is_mine: true, liaisons: lent.has(s.id) ? [{ id: 2 }] : [] } }));
  for (const t of threads) {
    node(t.id, { fil: { id: t.id.slice(2), messages: 3 } });
    for (const end of t.ends) links.set(`${end}>${t.id}`, { source: nodes.get(end), target: nodes.get(t.id) });
  }
  Object.assign(graph, { nodes, links, find: finder(new Map(sessions.map((s) => [s.id.slice(2), { node: nodes.get(s.id) }]))),
    aviz: new Map(sessions.map((s) => [s.id, { n: nodes.get(s.id), grp: { position: { set() {} } } }])), donneesNeuves: true });
  if (graph.away) graph.away.read = true;
  engineUntil = clock + 4000;
  setG5();
  force.initialize([...nodes.values()]);
}

function laid(data) {
  const router = trackRouter(data.towers, data.plots, data.nets, data.kept, data.how);
  router.lay();
  return { asked: data.asked, board: router.board, draft: false };
}

function answerPlan(data) {
  const m = g5Model(data.entry, { nets: data.nets, replay: false });
  const made = searchCircuitPlan(m);
  return { plan: circuitPlanKey(m), laid: made.laid, centers: made.centers };
}

let onScreen = true, glides = 0;
function run(ms) {
  for (const end = clock + ms; clock < end;) {
    clock += 16;
    for (const w of workers) {
      if (!w.tidies || !w.job || w.over || clock < w.job.at) continue;
      const { data } = w.job;
      w.job = null;
      w.on.message({ data: data.tidy ? answerTidy(data) : data.plan ? answerPlan(data) : laid(data) });
    }
    for (const [id, t] of [...timers]) if (clock >= t.at) { timers.delete(id); t.run(); }
    if (!onScreen) continue;
    if (clock < engineUntil) {
      force();
      for (const n of graph.nodes.values()) if (Number.isFinite(n.fx)) { n.x = n.fx; n.z = n.fz; }
    }
    stepTidy(setG5);
    if (graph.tidy?.glide) glides++;
  }
}

function open(organization) {
  forgetLayout();
  lent = new Set(organization ? ['s:cedar3'] : []);
  Object.assign(graph, { nodes: new Map(), b2Model: organization ? ORGANIZATION : null, away: null });
  read(BEFORE);
  run(20_000);
  glides = 0;
}

const places = () => [
  ...SESSIONS.map((s) => [s.id, graph.nodes.get(s.id).x, graph.nodes.get(s.id).z]),
  ...graph.g5.islands.map((i) => [i.repo, i.x, i.z, i.R]),
];
function still(was, label) {
  places().forEach(([id, ...now], k) => now.forEach((v, j) => assert.ok(Math.abs(v - was[k][j + 1]) < 0.5, `${label}: ${id} moved from ${was[k][j + 1]} to ${v}`)));
}
const placed = (n) => n && Number.isFinite(n.x) && Number.isFinite(n.z);
const outside = () => graph.g5.islands.flatMap((i) => i.members.filter((id) => !lent.has(id)
  && placed(graph.nodes.get(id))
  && Math.hypot(graph.nodes.get(id).x - i.x, graph.nodes.get(id).z - i.z) > i.R + 0.5));

function tidyToTheEnd() {
  const was = places();
  read(AFTER);
  run(5600);
  assert.ok(graph.tidy.glide, 'a tidying is under way');
  while (graph.tidy.glide) run(16);
  run(2000);
  assert.notDeepEqual(places(), was);
}

for (const organization of [false, true]) {
  const where = organization ? 'with an organization' : 'without an organization';

  test(`a same refresh after a tidying moves nothing and every tower is in its circle, ${where}`, () => {
    open(organization);
    tidyToTheEnd();
    const was = places();
    assert.deepEqual(outside(), []);
    setG5();
    run(3000);
    still(was, 'refresh');
    assert.deepEqual(outside(), []);
  });

  test(`back to the view with a change waiting, the first read places everything at once, where the tidying would have, ${where}`, () => {
    open(organization);
    tidyToTheEnd();
    const followed = places();

    open(organization);
    read(AFTER);
    run(2000);
    restScene();
    onScreen = false;
    setCurrent('threads');
    run(60_000);
    onScreen = true;
    setCurrent('reseau');
    const left = places();
    glides = 0;
    run(1200);
    still(left, 'before the read');
    read(AFTER);
    run(16);
    const arrived = places();
    still(followed, 'same data, same places');
    run(30_000);
    still(arrived, 'after the read');
    assert.equal(glides, 0);
    assert.deepEqual(outside(), []);
  });
}

test('a read made while the Partition is shown is not the read of the return', async () => {
  open(false);
  graph.away = { read: false };
  selectRendered('partition', { keep: false });
  globalThis.fetch = async () => new Response(JSON.stringify({ window: { h: 24, buckets: 12, bucket_min: 120, counts: {}, sessions: [], threads: [], humans: [], guests: [] }, teams: [], sharing: { active: false } }),
    { status: 200, headers: { 'Content-Type': 'application/json' } });
  await loadNetwork();
  assert.deepEqual(graph.away, { read: false });
  selectRendered('circuit', { keep: false });
  await loadNetwork();
  assert.notDeepEqual(graph.away, { read: false });
});

test('back from the Partition a new read is asked, and it places everything at once', () => {
  open(false);
  graph.pbr = { isLight: !!paletteScene().clair };
  let asked = 0;
  globalThis.fetch = (path) => { if (String(path).includes('/ui/overview')) asked++; return new Promise(() => {}); };
  applyRendered('partition', undefined, { keep: false });
  assert.deepEqual(graph.away, { read: false });
  applyRendered('circuit', undefined, { keep: false });
  assert.equal(asked, 1);
  glides = 0;
  read(AFTER);
  run(16);
  const arrived = places();
  run(30_000);
  still(arrived, 'after the read');
  assert.equal(glides, 0);
});

for (const organization of [false, true]) {
  test(`the tracks of a tidying are laid on the circles of arrival, ${organization ? 'with' : 'without'} an organization`, () => {
    open(organization);
    const circles = (list) => list.map(({ repo, x, z, R }) => [repo, Math.round(x), Math.round(z), Math.round(R)]).sort();
    const former = circles(graph.g5.islands);
    read(AFTER);
    run(5600);
    const route = posts.findLast((p) => p.worker.tidies && !p.data.tidy).data;
    while (graph.tidy.glide) run(16);
    run(2000);
    assert.deepEqual(circles(route.plots), circles(graph.g5.islands));
    assert.notDeepEqual(circles(route.plots), former);
    assert.equal(graph.circuitBoardAsked, route.asked, 'the redraw after the glide asks for the same tracks');
  });

  test(`a session arriving during a tidying causes no circle or tower jump and stays in its circle, ${organization ? 'with' : 'without'} an organization`, () => {
    const snap = () => ({
      islands: new Map(graph.g5.islands.map((i) => [i.repo, { x: i.x, z: i.z, R: i.R }])),
      nodes: new Map([...graph.nodes.values()].filter((n) => n.sess).map((n) => [n.id, { x: n.x, z: n.z }])),
    });
    const maxStep = (was, cur) => {
      let circle = 0, tower = 0;
      for (const [repo, p] of cur.islands) {
        const q = was.islands.get(repo);
        if (q) circle = Math.max(circle, Math.hypot(p.x - q.x, p.z - q.z), Math.abs(p.R - q.R));
      }
      for (const [id, p] of cur.nodes) {
        const q = was.nodes.get(id);
        if (q && placed(p) && placed(q)) tower = Math.max(tower, Math.hypot(p.x - q.x, p.z - q.z));
      }
      return { circle, tower };
    };
    for (const repo of ['atlas', 'delta']) {
      for (const atMs of [500, 3500, 6500]) {
        open(organization);
        read(AFTER);
        run(5600);
        assert.ok(graph.tidy.glide, 'a tidying is under way');
        run(atMs);
        assert.ok(graph.tidy.glide, 'still gliding at arrival');
        const arrived = { id: `s:${repo}new`, repo, launcher: `${repo}0` };
        const before = snap();
        read(AFTER, [...SESSIONS, arrived]);
        let prev = snap();
        const atArrival = maxStep(before, prev);
        assert.ok(atArrival.circle < 1e-6, `${repo} at ${atMs}ms: circle jumped ${atArrival.circle} on arrival`);
        assert.ok(atArrival.tower < 1e-6, `${repo} at ${atMs}ms: tower jumped ${atArrival.tower} on arrival`);
        assert.deepEqual(outside(), [], `${repo} at ${atMs}ms: session outside on arrival`);

        let worstCircle = 0, worstTower = 0;
        while (graph.tidy.glide) {
          run(16);
          const cur = snap();
          const step = maxStep(prev, cur);
          worstCircle = Math.max(worstCircle, step.circle);
          worstTower = Math.max(worstTower, step.tower);
          assert.deepEqual(outside(), [], `${repo} at ${atMs}ms: session outside during glide`);
          prev = cur;
        }
        const limit = organization ? 14 : 1.5;
        assert.ok(worstCircle < limit, `${repo} at ${atMs}ms: worst circle step ${worstCircle.toFixed(2)}`);
        assert.ok(worstTower < limit, `${repo} at ${atMs}ms: worst tower step ${worstTower.toFixed(2)}`);
        run(1000);
        assert.deepEqual(outside(), [], `${repo} at ${atMs}ms: session outside after glide`);
      }
    }
  });
}

test('a session whose threads are all closed leaves and returns to the very same place, one ended for long gives it up', () => {
  open(false);
  const at = (id) => [graph.nodes.get(id).x, graph.nodes.get(id).z], was = at('s:atlas4'), record = graph.nodes.get('s:atlas4').sess;
  const without = SESSIONS.filter((s) => s.id !== 's:atlas4'), late = [1, 2, 3].map((i) => ({ id: `s:late${i}`, repo: 'atlas', launcher: 'atlas0' }));
  const seats = () => graph.seats.get('atlas').seats;
  graph.rawOv = { window: { since: new Date(EPOCH - 864e5).toISOString(), bucket_min: 30, buckets: 48, sessions: [record], humans: [], threads: [{ id: 90, state: 'closed', sessions: [{ code: 'atlas4', messages: 2 }] }] } };
  for (const sessions of [without, [...without, ...late]]) { read(BEFORE, sessions); run(20_000); }
  assert.ok(seats().has('atlas4'));
  read(BEFORE, [...without, ...late, SESSIONS.find((s) => s.id === 's:atlas4')]);
  run(4000);
  at('s:atlas4').forEach((v, k) => assert.ok(Math.abs(v - was[k]) < 1e-3));

  const ended = (minutes) => { graph.rawOv.window.sessions = [{ ...record, state: 'ended', ended_at: new Date(Date.now() - minutes * 60_000).toISOString() }]; read(BEFORE, [...without, ...late]); };
  ended(2);
  assert.ok(seats().has('atlas4'), 'kept for a handoff');
  ended(11);
  assert.ok(!seats().has('atlas4'));
  graph.rawOv = null;
});
