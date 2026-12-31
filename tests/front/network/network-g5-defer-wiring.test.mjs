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
const timers = new Map(), workers = [];
performance.now = () => clock;
Date.now = () => EPOCH + clock;
globalThis.setTimeout = (run, ms = 0) => { timers.set(++timerId, { run, at: clock + ms }); return timerId; };
globalThis.clearTimeout = (id) => { timers.delete(id); };
globalThis.requestAnimationFrame = () => 1;
globalThis.Worker = class {
  constructor() { this.on = {}; workers.push(this); }
  addEventListener(type, fn) { this.on[type] = fn; }
  postMessage(data) {
    this.job = { data: structuredClone(data), at: clock + (data.tidy ? 300 : 0) };
  }
  terminate() { this.over = true; }
};

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
await load('network/network.ts');
await load('network/network-update.ts');
const { graph } = await load('network/network-graph.ts');
const { answerTidy } = await load('network/network-circuit-worker.ts');
const { trackRouter } = await load('network/network-circuit-routing-pure.ts');
const { g5Model } = await load('network/network-g5-window-pure.ts');
const { circuitPlanKey, searchCircuitPlan } = await load('network/network-g5-layout-pure.ts');
const { forgetLayout, setG5 } = await load('network/network-g5.ts');
const { markFramingDue } = await load('network/network-g5-defer-pure.ts');
const { installForces } = await load('network/network-force-fields.ts');
const { setCurrent } = await load('shell/state.ts');
setCurrent('reseau');

const V = createFakeVendor3D();
V.THREE.Color.prototype.getHex = () => 0xffffff;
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
const labelLayer = env.doc.createElement('div');
env.doc.body.append(labelLayer);
Object.assign(graph, { V, G, host, labelLayer, hviz: new Map(), tviz: new Map(), labels: new Map() });

const team = (repo, n) => Array.from({ length: n }, (_, i) => ({ id: `s:${repo}${i}`, repo, launcher: i ? `${repo}0` : null }));
const thread = (id, ...ends) => ({ id: `t:${id}`, ends: ends.map((e) => `s:${e}`) });
const data = (tag, extraRepo, extraN) => ({
  sessions: [...team(`atlas${tag}`, 9), ...team(`boreal${tag}`, 6), ...team(extraRepo, extraN)],
  threads: [thread(`${tag}1`, `atlas${tag}1`, `atlas${tag}5`), thread(`${tag}2`, `boreal${tag}0`, `${extraRepo}0`)],
});

function read(data) {
  const was = graph.nodes, nodes = new Map(), links = new Map();
  const node = (id, facts) => nodes.set(id, Object.assign(was.get(id) || { id }, facts)).get(id);
  node('h:me', { humain: { handle: 'me' } });
  data.sessions.forEach((s, i) => node(s.id, { sess: { code: s.id.slice(2), chain: s.id.slice(2), repo: s.repo, live_launcher_code: s.launcher,
    started_at: new Date(EPOCH - 1e7 + i * 1000).toISOString(), is_mine: true, liaisons: [] } }));
  for (const t of data.threads) {
    node(t.id, { fil: { id: t.id.slice(2), messages: 3 } });
    for (const end of t.ends) links.set(`${end}>${t.id}`, { source: nodes.get(end), target: nodes.get(t.id) });
  }
  Object.assign(graph, { nodes, links, find: finder(new Map(data.sessions.map((s) => [s.id.slice(2), { node: nodes.get(s.id) }]))),
    aviz: new Map(data.sessions.map((s) => [s.id, { n: nodes.get(s.id), grp: { position: { set() {} } } }])), donneesNeuves: true });
  if (graph.away) graph.away.read = true;
  engineUntil = clock + 4000;
  setG5();
  force.initialize([...nodes.values()]);
}

function answerPlan(data) {
  const m = g5Model(data.entry, { nets: data.nets, replay: false });
  const made = searchCircuitPlan(m);
  return { plan: circuitPlanKey(m), laid: made.laid, centers: made.centers };
}

function laid(data) {
  const router = trackRouter(data.towers, data.plots, data.nets, data.kept, data.how);
  router.lay();
  return { asked: data.asked, board: router.board, draft: false };
}

function run(ms) {
  for (const end = clock + ms; clock < end;) {
    clock += 16;
    for (const w of workers) {
      if (!w.job || w.over || clock < w.job.at) continue;
      const { data } = w.job;
      w.job = null;
      w.on.message({ data: data.tidy ? answerTidy(data) : data.plan ? answerPlan(data) : laid(data) });
    }
    for (const [id, t] of [...timers]) if (clock >= t.at) { timers.delete(id); t.run(); }
    if (clock < engineUntil) {
      force();
      for (const n of graph.nodes.values()) if (Number.isFinite(n.fx)) { n.x = n.fx; n.z = n.fz; }
    }
  }
}

function coldOpen(data) {
  forgetLayout();
  Object.assign(graph, { nodes: new Map(), away: null, g5: undefined, g5Memory: null, deferReset: false, deferFrame: undefined, framed: false, framedDistance: undefined, userMoved: undefined });
  graph.host.style.visibility = '';
  graph.labelLayer.style.visibility = '';
  read(data);
}

test('the host stays hidden while the first search holds no layout, and reappears at the answer', () => {
  coldOpen(data('a', 'cedara', 4));
  assert.equal(graph.host.style.visibility, 'hidden');
  assert.equal(graph.labelLayer.style.visibility, 'hidden');
  assert.equal(graph.g5, undefined);
  run(20000);
  assert.ok(graph.g5);
  assert.equal(graph.host.style.visibility, '');
  assert.equal(graph.labelLayer.style.visibility, '');
});

test('a framing due to a deferred reset is done once at arrival, on the new placement', () => {
  coldOpen(data('c', 'cedarc', 4));
  run(20000);
  const first = graph.framedDistance;
  assert.ok(first > 0);
  read(data('d', 'cedard', 7));
  assert.ok(graph.g5);
  graph.deferReset = true;
  graph.deferFrame = markFramingDue(false);
  graph.userMoved = false;
  graph.framed = true;
  run(20000);
  assert.equal(graph.deferFrame, undefined);
  assert.equal(graph.deferReset, false);
  const second = graph.framedDistance;
  assert.notEqual(second, first);
  run(20000);
  assert.equal(graph.framedDistance, second);
});

test('the due framing is dropped when the user moved the camera in between', () => {
  coldOpen(data('e', 'cedare', 4));
  run(20000);
  read(data('f', 'cedarf', 7));
  graph.deferReset = true;
  graph.deferFrame = markFramingDue(false);
  graph.userMoved = true;
  graph.framed = true;
  const before = graph.framedDistance;
  run(20000);
  assert.equal(graph.deferFrame, undefined);
  assert.equal(graph.framedDistance, before);
});

test('the host reappears when the worker errors during the first search', () => {
  coldOpen(data('b', 'cedarb', 4));
  assert.equal(graph.host.style.visibility, 'hidden');
  assert.equal(graph.labelLayer.style.visibility, 'hidden');
  const w = workers.find((x) => x.job && x.job.data.plan && !x.over);
  assert.ok(w);
  w.on.error();
  run(20000);
  assert.ok(graph.g5);
  assert.equal(graph.host.style.visibility, '');
  assert.equal(graph.labelLayer.style.visibility, '');
});
