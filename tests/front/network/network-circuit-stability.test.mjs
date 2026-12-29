import test from 'node:test';
import assert from 'node:assert/strict';

import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const env = installFakeDom();
env.mountNetworkDom();
localStorage.setItem('odea_circuit_new', '1');
localStorage.setItem('odea-network-rendering', 'circuit');

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
await load('network/network.ts');
const { setAppLanguage } = await load('i18n/i18n-pure.ts');
setAppLanguage('en');

const { sessKey } = await load('network/network-facts.ts');
const { graph } = await load('network/network-graph.ts');
const { buildSessions, buildHumans, newBuild } = await load('network/network-update-nodes.ts');
const { askBoard, drawCityThreads, standOf, threadNets } = await load('network/network-city-threads.ts');
const { finishG5, setG5 } = await load('network/network-g5.ts');
const { layoutG5 } = await load('network/network-g5-pure.ts');
const { syncLabels } = await load('network/network-update-labels.ts');
const { sessionTag } = await load('network/network-tags.ts');
const { resolveCircuitNames } = await load('network/network-circuit-names.ts');
const { selectRendered } = await load('network/network-renders.ts');
const { THREAD_LIFT } = await load('network/network-city-threads-pure.ts');
const { NAME_GAP_PX } = await load('network/network-view-names-pure.ts');

const { THREE: T } = createFakeVendor3D();

function resetScene() {
  const camera = { fov: 18, position: new T.Vector3(0, 800, 800), matrixWorldInverse: {}, projectionMatrix: {}, lookAt() {}, updateMatrixWorld() {} };
  const scene = new T.Group();
  const labelLayer = env.doc.createElement('div');
  Object.assign(graph, {
    V: { THREE: T },
    G: { camera: () => camera, scene: () => scene, d3ReheatSimulation() {} },
    nodes: new Map(),
    links: new Map(),
    aviz: new Map(),
    hviz: new Map(),
    tviz: new Map(),
    labels: new Map(),
    labelLayer,
    byCode: new Map(),
    byHum: new Map(),
    nmax: 20,
    longue: false,
    netEnds: new Map(),
    netRepos: new Map(),
    repoTints: new Map(),
    hlNode: null,
    nbrs: null,
    cityBoard: null,
    cityBoardAsked: '',
    cityBoardRound: undefined,
    cityHubs: null,
    cityWays: null,
    cityRings: null,
    cityGoldIds: null,
    cityLines: null,
    cityMessages: null,
    cityLinesSig: '',
    cityStamp: 0,
    cityWorker: null,
    cityRouter: null,
    cityWaiting: null,
    cityLaying: false,
    tidyGlide: null,
    circuitLeft: {},
    circuitAsked: null,
    circuitChoseAt: 0,
    circuitRinged: new Set(),
    circuitLife: undefined,
    curvesRead: { readAt: Date.now(), inFlight: false },
    dayCurvesRead: { readAt: Date.now(), inFlight: false },
  });
  return { scene };
}

const emptyTeammates = () => ({
  teammates: [],
  b2Model: null,
  teammateTeamsByHandle: new Map(),
  teammateThreadsByHandle: new Map(),
  teammateHasMachineByHandle: new Map(),
  teammatePeerNameByHandle: new Map(),
  teammatePresenceByHandle: new Map(),
  teammateLastMessageByHandle: new Map(),
});

test('buildSessions and buildHumans update v.base without resetting v.sph.scale or v.ring.scale', () => {
  resetScene();
  selectRendered('circuit');
  const s = { session_id: 1, code: 'a1', agent_handle: 'claude@h', agent_type: 'claude-code', state: 'working', messages: 12 };
  const h = { handle: 'me@h', name: 'Me', messages: 4, threads: [] };
  const key = sessKey(s);
  graph.aviz.set(key, {
    base: 1,
    sph: { scale: new T.Vector3(19.5, 19.5, 19.5), userData: {} },
    etatPeint: 'painted',
  });
  graph.hviz.set('h:me@h', {
    base: 1,
    sph: { scale: new T.Vector3(24, 24, 24) },
    ring: { scale: new T.Vector3(24, 24, 24) },
  });
  const B = newBuild();
  buildSessions({ sessions: [s], threadList: [], isReplay: false, b2Model: null }, B);
  buildHumans({ w: { hours: 24, buckets: 12, bucket_min: 120, sessions: [s], threads: [] }, threadList: [], isReplay: false }, B, emptyTeammates(), [h]);

  assert.notEqual(graph.aviz.get(key).base, 1);
  assert.equal(graph.aviz.get(key).sph.scale.x, 19.5);
  assert.notEqual(graph.hviz.get('h:me@h').base, 1);
  assert.equal(graph.hviz.get('h:me@h').sph.scale.x, 24);
  assert.equal(graph.hviz.get('h:me@h').ring.scale.x, 24);
});

test('askBoard does not bump cityStamp on cache hit and standOnHubs syncs n.__g5', () => {
  resetScene();
  selectRendered('circuit');
  const s1 = { id: 's:1', x: 0, y: 0, z: 0, sess: { session_id: 1, code: 'c1', repo: 'r' } };
  const s2 = { id: 's:2', x: 80, y: 0, z: 0, sess: { session_id: 2, code: 'c2', repo: 'r' } };
  const t1 = { id: 't:1', x: 0, y: 0, z: 0, __g5: { x: 0, y: 0, z: 0 }, fil: { id: 1, sessions: [{ code: 'c1' }, { code: 'c2' }], humans: [] } };
  graph.nodes.set('s:1', s1);
  graph.nodes.set('s:2', s2);
  graph.nodes.set('t:1', t1);
  graph.links.set('t1|s:1', { source: s1, target: t1 });
  graph.links.set('t1|s:2', { source: s2, target: t1 });

  const towers = [{ id: 's:1', repo: 'r', x: 0, z: 0, r: 8 }, { id: 's:2', repo: 'r', x: 80, z: 0, r: 8 }];
  askBoard(towers, []);
  while (graph.cityRouter) drawCityThreads();
  const settledStamp = graph.cityStamp;
  assert.ok(settledStamp >= 1);

  const hub = standOf('t:1');
  assert.ok(hub, 'routed thread has a hub');
  assert.deepEqual(t1.__g5, { x: hub.x, y: THREAD_LIFT, z: hub.z });

  askBoard(towers, []);
  assert.equal(graph.cityStamp, settledStamp, 'cache hit leaves cityStamp unchanged');
});

test('finishG5 ignores liveCircuit n.fy in Circuit so the 4s reheat loop stops', () => {
  resetScene();
  selectRendered('circuit');
  let reheats = 0;
  graph.G.d3ReheatSimulation = () => { reheats += 1; };
  graph.nodes.set('s:1', { id: 's:1', fx: 10, fy: 85, fz: 20, __g5: { x: 10, y: 5, z: 20 }, sess: { session_id: 1 } });

  assert.equal(finishG5(), false);
  assert.equal(reheats, 0);
  assert.equal(graph.nodes.get('s:1').fy, 85);

  graph.nodes.get('s:1').fx = 11;
  assert.equal(finishG5(), true);
  assert.equal(reheats, 1);
  assert.deepEqual([graph.nodes.get('s:1').fx, graph.nodes.get('s:1').fy, graph.nodes.get('s:1').fz], [10, 85, 20]);

  selectRendered('city');
  assert.equal(finishG5(), true);
  assert.equal(graph.nodes.get('s:1').fy, 5);
  selectRendered('circuit');
});

test('layoutG5 does not trigger an idle 2s glide when lentShares exist and nothing moved', () => {
  const entry = {
    sessions: [
      { id: 's:a1', repo: 'alpha', working: true, pct: 40, isMine: true, liaisonTeams: [2] },
      { id: 's:b1', repo: 'beta', working: false, pct: 20, isMine: true },
    ],
    threads: [],
    humans: [{ id: 'h:me', invite: false, teammate: false }],
    sharing: { teams: [{ id: 2, name: 'Studio', peers: [{ handle: 'p1', name: 'Peer', hasMachine: true }] }], standalonePeers: [], organization: null },
  };
  const t0 = 1_700_000_000_000;
  const first = layoutG5(entry, { format: 16 / 9, now: t0 });
  const second = layoutG5(entry, { format: 16 / 9, memory: first.memory, now: t0 + 1000 });
  assert.equal(second.gliding, false);
});

test('syncLabels omits .entree in Circuit, removes it after entry in City, and preserves teammate DOM', () => {
  resetScene();
  selectRendered('circuit');
  const peer = { handle: 'peer@h', name: 'peer', display_name: 'Peer', presence: { state: 'online', online: true } };
  const M = {
    ...emptyTeammates(),
    teammates: [peer],
    teammatePeerNameByHandle: new Map([['peer@h', 'Peer']]),
  };
  const R = { sessions: [], threadList: [], humans: [{ handle: 'peer@h', name: 'peer' }], guests: [] };
  syncLabels(R, M);
  const peerEl = graph.labels.get('h:peer@h');
  assert.equal(peerEl.classList.contains('entree'), false);
  assert.equal(peerEl.querySelector('.gl-tm-name')?.textContent, 'Peer');
  assert.ok(peerEl.querySelector('.gl-tm-sub'));

  syncLabels(R, M);
  assert.equal(peerEl.querySelector('.gl-tm-name')?.textContent, 'Peer', 'humans pass does not overwrite teammate DOM');

  selectRendered('city');
  syncLabels({ sessions: [], threadList: [], humans: [{ handle: 'me@h', name: 'Me' }], guests: [] }, emptyTeammates());
  const meEl = graph.labels.get('h:me@h');
  assert.equal(meEl.classList.contains('entree'), true);
  meEl.dispatchEvent({ type: 'animationend' });
  assert.equal(meEl.classList.contains('entree'), false);
  selectRendered('circuit');
});

test('sessionTag skips clear(el) in non-hovered Circuit on hidden field updates and refreshes on hover', () => {
  resetScene();
  selectRendered('circuit');
  const s1 = {
    session_id: 9,
    code: 'c9',
    agent_handle: 'odea-claude@host',
    agent_type: 'claude-code',
    state: 'listening',
    messages: 3,
    recent: 1,
    threads: [1],
    metrics: { percent: 20, context_used: 20_000, context_limit: 100_000, updated_at: '2026-12-27T10:00:00Z' },
  };
  const el = env.doc.createElement('div');
  sessionTag(el, s1);
  const nameSpan = el.querySelector('.gl-name');
  const l3Span = el.querySelector('.gl-l3');
  assert.ok(nameSpan && l3Span);

  const s2 = {
    ...s1,
    messages: 8,
    metrics: { percent: 55, context_used: 55_000, context_limit: 100_000, updated_at: '2026-12-27T10:05:00Z' },
  };
  sessionTag(el, s2);
  assert.equal(el.querySelector('.gl-name'), nameSpan, 'DOM nodes preserved while unhovered in Circuit');
  assert.equal(el.dataset.pct, '55');

  el.classList.add('hovered');
  sessionTag(el, s2);
  assert.notEqual(el.querySelector('.gl-l3'), l3Span, 'DOM refreshes once hovered');
  assert.equal(el.querySelector('.gl-pct')?.textContent, '55 %');
});

test('resolveCircuitNames hashes visible Circuit text without 1s reflows and enforces 6px gap', () => {
  resetScene();
  selectRendered('circuit');
  let reads = 0;
  const s = {
    session_id: 10,
    code: 'c10',
    agent_handle: 'odea-claude@host',
    agent_type: 'claude-code',
    state: 'listening',
    messages: 2,
    threads: [],
    metrics: { percent: 10, context_used: 10_000, context_limit: 100_000 },
  };
  const makeLabel = (key) => {
    const el = env.doc.createElement('div');
    sessionTag(el, s);
    Object.defineProperty(el, 'offsetWidth', { configurable: true, get: () => { reads += 1; return 80; } });
    Object.defineProperty(el, 'offsetHeight', { configurable: true, get: () => 20 });
    graph.nodes.set(key, { id: key, x: 0, y: 0, z: 0, sess: s, __width: 0.35 });
    graph.aviz.set(key, { n: graph.nodes.get(key), grp: new T.Group(), dim: false });
    return { key, el, nx: 200, ny: 200 };
  };
  const a = makeLabel('s:a');
  const b = makeLabel('s:b');
  const realNow = performance.now;
  let clock = 1000;
  performance.now = () => clock;
  try {
    resolveCircuitNames([a, b], 800, 500, null, []);
    resolveCircuitNames([a, b], 800, 500, null, []);
    const settled = reads;
    a.el.querySelector('.gl-pct').textContent = '90 %';
    clock += 2000;
    resolveCircuitNames([a, b], 800, 500, null, []);
    assert.equal(reads, settled, 'no periodic 1s reflow or hidden-text invalidation');

    const makeThread = (key, nx) => {
      const el = env.doc.createElement('div');
      el.textContent = key;
      Object.defineProperty(el, 'offsetWidth', { configurable: true, get: () => 80 });
      Object.defineProperty(el, 'offsetHeight', { configurable: true, get: () => 20 });
      graph.nodes.set(key, { id: key, x: 0, y: 0, z: 0 });
      graph.circuitRinged.add(key);
      return { key, el, nx, ny: 250 };
    };
    const forced = makeThread('t:forced', 200);
    const tooClose = makeThread('t:close', 200 + 80 + NAME_GAP_PX - 1);
    const clear = makeThread('t:clear', 200 + 80 + NAME_GAP_PX);
    graph.circuitAsked = null;
    resolveCircuitNames([forced, tooClose, clear], 800, 500, 't:forced', []);
    assert.equal(tooClose.el.style.opacity, '0', 'label within 5px of forced box is suppressed');
    assert.equal(clear.el.style.opacity, '', 'label 6px away from forced box is placed');
  } finally {
    performance.now = realNow;
  }
});

test('setG5 ignores vertical dy in Circuit and does not schedule d3ReheatSimulation', () => {
  resetScene();
  selectRendered('circuit');
  const s = { session_id: 21, code: 'c21', agent_handle: 'claude@h', agent_type: 'claude-code', state: 'working', repo: 'r', messages: 4 };
  const n = { id: 's:21', x: 0, y: 0, z: 0, sess: s };
  graph.nodes.set('s:21', n);
  graph.byCode.set('c21', { node: n });
  graph.G.graphData = () => ({ nodes: [...graph.nodes.values()] });
  graph.donneesNeuves = false;
  setG5();
  clearTimeout(graph.g5T);
  graph.g5T = null;
  n.fy += 60;
  graph.donneesNeuves = false;
  setG5();
  assert.equal(graph.g5T, null, 'vertical fy delta in Circuit must not reheat simulation');

  selectRendered('city');
  clearTimeout(graph.g5T);
  graph.g5T = null;
  n.fy += 60;
  graph.donneesNeuves = false;
  setG5();
  assert.notEqual(graph.g5T, null, 'vertical fy delta outside Circuit still triggers reheat');
  clearTimeout(graph.g5T);
  selectRendered('circuit');
});

test('threadNets canonicalizes thread and endpoint order regardless of g.links insertion order', () => {
  resetScene();
  selectRendered('city');
  const s1 = { id: 's:1', sess: { session_id: 1, code: 'c1' } };
  const s2 = { id: 's:2', sess: { session_id: 2, code: 'c2' } };
  const t1 = { id: 't:1', fil: { id: 1, sessions: [{ code: 'c1' }, { code: 'c2' }], humans: [] } };
  const t2 = { id: 't:2', fil: { id: 2, sessions: [{ code: 'c1' }, { code: 'c2' }], humans: [] } };
  graph.nodes.set('t:1', t1);
  graph.nodes.set('t:2', t2);
  graph.links.set('a', { source: s2, target: t2 });
  graph.links.set('b', { source: s1, target: t2 });
  graph.links.set('c', { source: s2, target: t1 });
  graph.links.set('d', { source: s1, target: t1 });
  const first = threadNets();
  graph.links.clear();
  graph.links.set('d', { source: s1, target: t1 });
  graph.links.set('c', { source: s2, target: t1 });
  graph.links.set('b', { source: s1, target: t2 });
  graph.links.set('a', { source: s2, target: t2 });
  const second = threadNets();
  assert.deepEqual(first, second);
  assert.deepEqual(first.nets.map((n) => n.id), ['t:1', 't:2']);
  assert.deepEqual(first.nets[0].ends, ['s:1', 's:2']);
  selectRendered('circuit');
});
