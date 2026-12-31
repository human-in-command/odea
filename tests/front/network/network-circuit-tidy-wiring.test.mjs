import test from 'node:test';
import assert from 'node:assert/strict';

import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const env = installFakeDom();
const onDocument = new Map();
env.mountNetworkDom();
localStorage.setItem('odea_circuit_new', '1');
localStorage.setItem('odea-network-rendering', 'circuit');

let clock = 1000;
performance.now = () => clock;
const workers = [];
globalThis.Worker = class {
  constructor() { this.on = {}; this.asked = []; workers.push(this); }
  addEventListener(type, fn) { this.on[type] = fn; }
  postMessage(data) { this.asked.push(structuredClone(data)); }
  terminate() { this.over = true; }
};

globalThis.requestAnimationFrame = (fn) => { frameAsked.push(fn); return 1; };
const frameAsked = [];
const hears = [];
const listen = globalThis.addEventListener;
globalThis.addEventListener = (type, fn, how) => { hears.push([type, fn]); listen?.(type, fn, how); };
const fire = (type, ev) => { for (const [t, fn] of hears) if (t === type) fn(ev); };

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
await load('network/network.ts');
const { graph } = await load('network/network-graph.ts');
const { forgetTidy, holdTidy, noteTidy, reorder, stepTidy } = await load('network/network-circuit-tidy.ts');
const { answerTidy } = await load('network/network-circuit-worker.ts');
const { g5Model } = await load('network/network-g5-window-pure.ts');
const { circuitPlanKey, searchCircuitPlan } = await load('network/network-g5-layout-pure.ts');
const { askBoard, drawCircuitThreads, standOf } = await load('network/network-circuit-threads.ts');
const { trackRouter } = await load('network/network-circuit-routing-pure.ts');
const { forgetLayout, setG5 } = await load('network/network-g5.ts');
const { screenTarget, circuitHover } = await load('network/network-pointer.ts');
const { setCurrent } = await load('shell/state.ts');
const { recordNetworkTelemetry } = await load('core/telemetry.ts');
const { selectRendered } = await load('network/network-renders.ts');
const { createTimeline, resetReplay } = await load('network/network-timeline.ts');
const { restScene } = await load('network/network-bundle.ts');
const { startSceneLoop } = await load('network/network-loop.ts');
const { drawColumnLots } = await load('network/network-circuit-batches.ts');
const { resolveCircuitNames } = await load('network/network-circuit-names.ts');
const { moveCircuitTowers } = await load('network/network-circuit-towers.ts');
const { layoutG5 } = await load('network/network-g5-pure.ts');
const circuitKept = (sessions, rule, kept) => {
  const repo = sessions[0].repo;
  return layoutG5({ sessions: sessions.map((x) => ({ ...x })), humans: [], threads: [] }, { ...rule, seats: new Map(kept ? [[repo, kept]] : []) }).seats.get(repo);
};
const { G5 } = await load('network/network-g5-measures-pure.ts');
const V = createFakeVendor3D();
Object.assign(V.THREE.BufferGeometry.prototype, { toNonIndexed() { return this; }, computeVertexNormals() {}, getAttribute(name) { return this.attributes[name]; } });
V.THREE.Color.prototype.getHex = () => 0xffffff;
V.THREE.Vector4 ??= class { applyMatrix4() { return this; } };
const Attribute = class extends V.THREE.BufferAttribute { setUsage() { return this; } };
Object.assign(V.THREE, { InstancedBufferGeometry: class extends V.THREE.BufferGeometry {}, InstancedBufferAttribute: Attribute });

const member = (i) => ({ id: `s:${i}`, code: `${i}`, chain: `${i}`, launcher: i ? '0' : null, started: i + 1, repo: 'atlas' });
const members = (n = 24) => Array.from({ length: n }, (_, i) => member(i));
const NETS = Array.from({ length: 8 }, (_, i) => ({ id: `t${i}`, ends: [`s:${i + 1}`, `s:${i + 13}`] }));
const RULE = { ...G5, nets: NETS, circuit: true };

const STRAY = '13';
const astray = (kept) => {
  const at = kept.seats.get(STRAY);
  kept.seats.set(STRAY, { ...at, x: at.x + 115 });
  return kept;
};

const laidFrom = (seats) => ({
  sessions: new Map([...graph.nodes.values()].filter((n) => n.sess).flatMap((n) => {
    const ground = seats.get(n.sess.repo), at = ground?.seats.get(n.id.slice(2));
    return at ? [[n.id, { x: (ground.at?.x || 0) + at.x, z: (ground.at?.z || 0) + at.z }]] : [];
  })),
  islands: [...seats].map(([repo, g]) => ({ repo, x: g.at?.x || 0, z: g.at?.z || 0, R: g.size })),
});

const drawn = [];
const camera = { fov: 18, position: new V.THREE.Vector3(0, 800, 800), matrixWorld: {}, matrixWorldInverse: {}, projectionMatrix: {}, getWorldDirection: (v) => v.set(0, -0.7, -0.7), lookAt() {}, updateMatrixWorld() {} };
const controls = { target: new V.THREE.Vector3() };
const host = env.doc.querySelector('#scene');
host.getBoundingClientRect = () => ({ left: 0, top: 0, right: 800, bottom: 500, width: 800, height: 500 });
host.contains = () => true;

function scene() {
  forgetTidy();
  if (graph.tidy) Object.assign(graph.tidy, { stamp: 0, at: null });
  const kept = astray(members().reduce((k, _, i) => circuitKept(members(i + 1), RULE, k), undefined));
  kept.at = { x: 0, z: 0 };
  const nodes = new Map(), aviz = new Map(), towers = [], links = new Map();
  for (const s of members()) {
    const seat = kept.seats.get(s.chain), n = { id: s.id, sess: { repo: 'atlas' }, x: seat.x, y: 9, z: seat.z, fx: seat.x, fz: seat.z };
    nodes.set(s.id, n);
    aviz.set(s.id, { n, grp: { position: { set() {} }, visible: true }, sph: { scale: { x: 1 } } });
    towers.push({ id: s.id, repo: 'atlas', x: seat.x, z: seat.z, r: 4 });
  }
  for (const net of NETS) {
    nodes.set(net.id, { id: net.id, fil: { id: net.id }, x: 0, y: 0, z: 0 });
    for (const end of net.ends) links.set(`${end}>${net.id}`, { source: nodes.get(end), target: nodes.get(net.id) });
  }
  Object.assign(graph, {
    V, host, nodes, aviz, links, hviz: new Map(), tviz: new Map(), labels: new Map(), seats: new Map([['atlas', kept]]), g5Memory: null,
    G: { camera: () => camera, controls: () => controls, scene: () => ({ add: (m) => drawn.push(m), remove: (m) => drawn.splice(drawn.indexOf(m), 1) }), graphData: () => ({ nodes: [], links: [] }), pauseAnimation() {} },
    filterBar: { update() {} }, sceneThreads: [], circuitBoard: null, circuitBoardAsked: '', circuitWorker: undefined, circuitLaying: false, circuitWaiting: null, circuitRouter: null, circuitLines: null, circuitLinesSig: '', netEnds: null,
    circuitChoice: null, hoverNode: null, hoverAt: null, hlNode: null, sheetSession: null, circuitNear: false, framedDistance: 0,
    circuitAsk: { towers, plots: [], nets: NETS, how: {} }, circuitArgs: [towers, []],
  });
  drawn.length = 0;
  camera.position.set(0, 800, 800);
  const before = structuredClone(kept.seats);
  noteTidy(members(23), NETS, null, laidFrom);
  noteTidy(members(), NETS);
  return { nodes, before, towers };
}

const glidingFor = (ms) => { const made = scene(); frames(5200); answer(); frames(ms); return made; };
const stopsOn = (nodes, look, undo) => {
  look();
  frames(400);
  const at = places(nodes);
  frames(2000);
  assert.deepEqual(places(nodes), at);
  undo();
  frames(1200);
  assert.notDeepEqual(places(nodes), at);
};
let replaced = 0;
const step = () => stepTidy(() => { replaced++; });
const frames = (ms) => { for (let t = 0; t < ms; t += 16) { clock += 16; step(); } };
const asked = () => workers.flatMap((w) => (w.over ? [] : w.asked.filter((d) => d.tidy).map((d) => [w, d]))).at(-1);
const route = (w) => {
  const d = w.asked.at(-1);
  if (d.tidy) return null;
  const router = trackRouter(d.towers, d.plots, d.nets, d.kept, { ...d.how, untangle: d.untangle });
  router.lay();
  w.on.message({ data: { asked: d.asked, board: router.board, draft: false } });
  return router.board;
};
const answer = () => { const [w, d] = asked(); w.on.message({ data: answerTidy(d) }); return route(w); };
const answerPlans = () => {
  let answered = false;
  for (const w of workers) for (const d of w.asked) {
    if (w.over || !d.plan) continue;
    const m = g5Model(d.entry, { nets: d.nets, replay: false });
    const made = searchCircuitPlan(m);
    w.on.message({ data: { plan: circuitPlanKey(m), laid: made.laid, centers: made.centers } });
    answered = true;
  }
  if (answered) setG5();
};
const places = (nodes) => [...nodes.values()].filter((n) => n.sess).map((n) => [n.x, n.z]);
const seat = (id) => graph.seats.get('atlas').seats.get(id.slice(2));
const settled = (nodes) => [...nodes.values()].filter((n) => n.sess).every((n) => Math.hypot(n.x - seat(n.id).x, n.z - seat(n.id).z) < 1e-6);

test('5 seconds after a change the towers glide, once their tracks are laid', () => {
  const { nodes } = scene(), start = places(nodes);
  frames(4900);
  const count = () => workers.flatMap((w) => w.asked.filter((d) => d.tidy)).length, was = count();
  frames(300);
  assert.equal(count(), was + 1);
  frames(3000);
  assert.deepEqual(places(nodes), start, 'nothing moves before the answer');
  const board = answer();
  frames(3000);
  assert.notDeepEqual(places(nodes), start);
  assert.equal(settled(nodes), false);
  frames(5000);
  assert.equal(settled(nodes), true);
  assert.ok(board.size > 0);
  assert.equal(graph.circuitBoard, board);
  const end = places(nodes);
  frames(600_000);
  assert.deepEqual(places(nodes), end);
  assert.equal(count(), was + 1);
});

test('under the pointer the glide stops within 0.3 s, even across a layout, and goes on after', () => {
  const { nodes } = scene();
  frames(5200);
  answer();
  frames(3000);
  graph.hoverNode = { sess: {} };
  frames(320);
  const stopped = places(nodes);
  for (const n of nodes.values()) if (n.sess) n.fx = seat(n.id).x;
  frames(3000);
  assert.deepEqual(places(nodes), stopped);
  assert.deepEqual([...nodes.values()].filter((n) => n.sess).map((n) => n.fx), stopped.map(([x]) => x));
  graph.hoverNode = null;
  frames(900);
  assert.deepEqual(places(nodes), stopped);
  frames(9000);
  assert.equal(settled(nodes), true);
});

test('a session arrived during a glide keeps its seat, and the glide ends', () => {
  const { nodes } = scene();
  frames(5200);
  answer();
  frames(3000);
  graph.circuitChoice = { sess: {} };
  frames(1000);
  noteTidy(members(25), NETS);
  graph.seats.get('atlas').seats.set('24', { x: 7, z: 7, team: '24', tree: '24' });
  assert.ok(graph.tidyGlide, 'the arrival does not cut the movement');
  graph.circuitChoice = null;
  frames(9000);
  assert.equal(graph.tidyGlide, null);
  assert.equal(settled(nodes), true);
  assert.deepEqual(seat('s:24'), { x: 7, z: 7, team: '24', tree: '24' });
});

test('leaving the view cancels the tidying, and nothing is asked before the first read on return', () => {
  const { nodes } = glidingFor(2000);
  const at = places(nodes), count = asks();
  restScene();
  frames(60_000);
  assert.equal(graph.circuitGlide, null);
  assert.deepEqual(places(nodes), at);
  assert.equal(asks(), count);
  assert.notEqual(graph.tidy.pending.since, null, 'the change still waits');
  graph.away = null;
});

test('one slow frame does not end the glide', () => {
  const { nodes } = glidingFor(2000);
  clock += 1200;
  step();
  assert.equal(settled(nodes), false);
});

test('a choice, an open sheet, a pointer down and a near tower each stop the glide', () => {
  const { nodes } = glidingFor(1500);
  stopsOn(nodes, () => { graph.circuitChoice = { sess: {} }; }, () => { graph.circuitChoice = null; });
  stopsOn(nodes, () => { graph.sheetSession = 1; }, () => { graph.sheetSession = null; });
  stopsOn(nodes, () => fire('pointerdown', { pointerId: 7 }), () => fire('pointerup', { pointerId: 7 }));
});

test('a tower of 14 px stops it only when the camera is well under the overview', () => {
  const { nodes } = glidingFor(1500);
  graph.circuitNear = true;
  graph.framedDistance = camera.position.distanceTo(controls.target);
  const at = places(nodes);
  frames(500);
  assert.notDeepEqual(places(nodes), at, 'at the overview it glides');
  stopsOn(nodes, () => camera.position.set(0, 300, 300), () => camera.position.set(0, 800, 800));
});

test('the names say whether a tower of 14 px is on screen', () => {
  scene();
  const n = { id: 's:near', sess: {}, x: 0, y: 0.5, z: 0, __width: 1e4 };
  Object.assign(graph, { aviz: new Map([[n.id, { n, grp: { visible: true, add() {} } }]]), nodes: new Map([[n.id, n]]), circuitRinged: new Set(), circuitAsked: null, circuitLeft: null });
  const read = () => resolveCircuitNames([], 800, 500, null, []);
  read();
  assert.equal(graph.circuitNear, true);
  n.__width = 1e-4;
  read();
  assert.equal(graph.circuitNear, false);
});

test('a tower that glides under a still pointer stops it', () => {
  const { nodes } = glidingFor(1500);
  const target = nodes.get('s:3');
  camera.position.set(0, 800, 800);
  stopsOn(nodes, () => {
    graph.G.camera = () => ({ ...camera, position: camera.position });
    target.__width = 1e6;
    graph.tidy.at = { x: 400, y: 250 };
  }, () => { target.__width = 0; graph.tidy.at = null; });
});

test('a click goes to the tower the pointer settled on, though it drifted since', () => {
  const { nodes } = glidingFor(1500);
  const rested = nodes.get('s:3');
  graph.hoverAt = { x: 100, y: 100, node: rested };
  assert.equal(screenTarget(101, 100, false), rested);
  assert.notEqual(screenTarget(140, 100, false), rested);
  assert.notEqual(screenTarget(101, 100, true), rested, 'a finger has no hover');
  circuitHover(null, null);
  assert.equal(graph.hoverAt, null);
});

test('a hand that stirs by a point keeps the tower it rested on, and just after the glide too', () => {
  const { nodes } = glidingFor(1500);
  const rested = nodes.get('s:3');
  graph.hoverAt = { x: 100, y: 100, node: rested };
  circuitHover(101, 101);
  assert.deepEqual([graph.hoverAt.x, graph.hoverNode], [100, rested]);
  forgetTidy();
  clock += 500;
  assert.equal(screenTarget(101, 100, false), rested);
  clock += 600;
  assert.notEqual(screenTarget(101, 100, false), rested);
});

const winding = (board) => new Map([...board].map(([id, laid], n) => [id, n ? laid : { ...laid, tracks: laid.tracks.map((t) => ({ ...t, drawn: undefined,
  points: t.points.map((p, i, all) => (i && i < all.length - 1 ? { x: p.x + 400, z: p.z + 400 } : p)) })) }]));

test('the tracks are built once, moved by the card, the old ones fading into the new', () => {
  const { nodes, towers } = scene();
  const router = trackRouter(towers, [], NETS, new Map(), {});
  router.lay();
  graph.circuitBoard = winding(router.board);
  frames(5200);
  answer();
  frames(16);
  drawCircuitThreads();
  const lines = [...graph.circuitLines];
  assert.ok(lines.every((m) => m.geometry.attributes.aMove.count === m.geometry.attributes.position.count));
  assert.ok(lines.some((m) => m.geometry.attributes.aMove.array.some((v) => v !== 0)));
  const fading = graph.circuitGlide.faded;
  assert.deepEqual([...new Set(fading.map((f) => f.phase))].sort(), ['new', 'old']);
  const of = (phase) => fading.find((f) => f.phase === phase);
  assert.deepEqual([of('old').material.opacity, of('new').material.opacity], [of('old').base, 0]);
  const shown = () => graph.circuitLines.every((m, i) => m === lines[i]);
  const hubs = () => NETS.map((n) => standOf(n.id));
  const first = hubs();
  frames(3600);
  drawCircuitThreads();
  assert.ok(shown(), 'no mesh is made again');
  assert.ok(of('new').material.opacity > 0 && of('old').material.opacity < of('old').base);
  assert.notDeepEqual(hubs(), first);
  assert.equal(nodes.get('t0').x, standOf('t0').x);
  frames(9000);
  assert.equal(graph.circuitGlide, null);
});

test('a layout or a late board during the glide lays nothing; at k=1 circuitBoardAsked skips redundant reroute unless inputs changed', () => {
  const { nodes, towers } = scene();
  askBoard(towers, []);
  const [laborer, sent] = workers.flatMap((w) => w.asked.filter((d) => !d.tidy).map((d) => [w, d])).at(-1);
  frames(5200);
  answer();
  frames(1500);
  const gliding = graph.circuitBoard;
  for (const draft of [true, false]) laborer.on.message({ data: { asked: sent.asked, board: new Map(), draft } });
  assert.equal(graph.circuitBoard, gliding);
  drawn.length = 0;
  const posted = () => workers.flatMap((w) => w.asked.filter((d) => !d.tidy));
  const was = posted().length, board = graph.circuitBoard;
  askBoard(towers.map((t) => ({ ...t, x: t.x + 50 })), []);
  assert.equal(posted().length, was);
  graph.circuitRouter = { lay: () => assert.fail('nothing is laid during a glide') };
  drawCircuitThreads();
  assert.equal(graph.circuitBoard, board);
  frames(9000);
  assert.equal(posted().length, was, 'unchanged board after glide reuses glide.now via circuitBoardAsked');

  const at = towers.map((t) => ({ ...t, x: nodes.get(t.id).x, z: nodes.get(t.id).z }));
  const { islands } = laidFrom(graph.seats);
  askBoard(at, islands);
  assert.equal(posted().length, was, 'the layout that follows the glide asks for the same tracks');
  askBoard(at.map((t, i) => (i === 0 ? { ...t, r: 22 } : t)), islands);
  assert.equal(posted().length, was + 1);
  graph.circuitLaying = false;
  askBoard(at, islands);
  const back = posted().length;
  graph.circuitLaying = false;
  askBoard(at, islands.map((i) => ({ ...i, R: 500 })));
  assert.equal(posted().length, back + 1, 'the circles are part of the signature');
});

test('tidy only asks for repos whose topology changed, and writes sizes and seats at the end of the glide only', () => {
  const { nodes } = scene();
  const borealKept = circuitKept([
    { id: 'b:0', code: 'b0', chain: 'b0', launcher: null, started: 1, repo: 'boreal' },
    { id: 'b:1', code: 'b1', chain: 'b1', launcher: 'b0', started: 2, repo: 'boreal' },
  ], { ...G5, nets: [], circuit: true });
  graph.seats.set('boreal', borealKept);
  const baseSessions = [...members(), { id: 'b:0', repo: 'boreal' }, { id: 'b:1', repo: 'boreal' }];
  forgetTidy();
  noteTidy(baseSessions, NETS);
  noteTidy([...baseSessions, { id: 'b:2', repo: 'boreal' }], NETS);
  frames(5200);
  const [, sent] = asked();
  assert.deepEqual(sent.repos, ['boreal']);

  const { nodes: n2 } = scene();
  const initSize = graph.seats.get('atlas').size;
  const fromSeats = structuredClone(graph.seats.get('atlas').seats);
  frames(5200);
  const [w, d] = asked();
  const reply = answerTidy(d);
  reply.stands = new Map([['atlas', { size: initSize * 0.7 }]]);
  w.on.message({ data: reply });
  route(w);
  frames(2000);
  assert.equal(graph.seats.get('atlas').size, initSize, 'kept.size unchanged mid-glide');
  for (const [k, v] of fromSeats) assert.deepEqual([seat(`s:${k}`).x, seat(`s:${k}`).z], [v.x, v.z], `seat ${k} not written mid-glide`);
  noteTidy(members(25), NETS);
  assert.ok(graph.tidyGlide, 'an arrival lets the glide go on');
  frames(9000);
  assert.equal(graph.seats.get('atlas').size, initSize * 0.7);
  assert.equal(settled(n2), true);
  assert.ok(nodes.size > 0);
});

test('outside the Circuit or in a replay nothing is asked, and a glide is dropped', () => {
  const count = () => workers.flatMap((w) => w.asked.filter((d) => d.tidy)).length;
  glidingFor(1500);
  selectRendered('partition');
  step();
  selectRendered('circuit');

  scene();
  const bar = createTimeline({ filteredWindow: () => ({ buckets: 4, sessions: [], threads: [], humans: [] }), onReplayChange() {}, isNetworkActive: () => true });
  const was = count();
  bar.querySelector('.ov-reading').click();
  frames(6000);
  assert.equal(count(), was);
  resetReplay();
});

test('a change of members gives up the answer under way', () => {
  scene();
  frames(5200);
  const [worker, sent] = asked();
  noteTidy(members(25), NETS);
  assert.equal(worker.over, true);
  worker.on.message({ data: answerTidy(sent) });
  assert.equal(graph.circuitGlide, null);
});

test('forgetting the layout forgets the tidying under way', () => {
  glidingFor(1500);
  forgetLayout();
  assert.equal(graph.circuitGlide, null);
  assert.equal(graph.tidy.pending.since, null);
});

test('the layout tells the sharing and each frame of the loop steps the tidying', () => {
  scene();
  forgetTidy();
  setG5();
  answerPlans();
  assert.deepEqual(graph.tidy.sessions, []);
  graph.tidy.sessions = null;
  setG5();
  assert.deepEqual(graph.tidy.sessions, []);

  scene();
  clock += 6000;
  const count = () => workers.flatMap((w) => w.asked.filter((d) => d.tidy)).length, was = count();
  graph.boucle = null;
  setCurrent('reseau');
  startSceneLoop();
  try { graph.boucle.reveiller(); frameAsked.at(-1)?.(clock); } catch (partial) { assert.ok(partial instanceof TypeError); }
  assert.equal(count(), was + 1);
});

test('towers that move keep their meshes', () => {
  const { nodes } = scene();
  const part = () => ({ visible: true, position: { y: 0 }, scale: { x: 1, y: 40 }, material: { visible: true, userData: {}, color: new V.THREE.Color(), opacity: 1 } });
  Object.assign(graph, { columnLots: new Map(), courbes: new Map(), geo: {}, towerRises: undefined, roundTowers: undefined });
  for (const v of graph.aviz.values()) Object.assign(v, { colonne: part(), aretes: part() });
  drawColumnLots();
  const towersOf = () => [...graph.columnLots].filter(([kind]) => kind.startsWith('circuit-')).flatMap(([, lot]) => lot.objects);
  const was = towersOf();
  assert.ok(was.length);
  for (const n of nodes.values()) n.x += 25;
  drawColumnLots();
  assert.ok(towersOf().length === was.length && towersOf().every((o, i) => o === was[i]));
});

test('a refresh during a glide redraws the grounds and towers where the glide stands, and the glide ends', () => {
  const { nodes, ground } = drifting();
  const at = graph.g5.islands[0].x, towers = places(nodes);
  Object.assign(graph.G, { d3ReheatSimulation() {}, graphData: () => ({ nodes: [...nodes.values()].filter((n) => n.sess), links: [] }) });
  graph.g5 = { ...graph.g5, islands: graph.g5.islands.map((i) => ({ ...i, x: 0 })) };
  holdTidy();
  assert.equal(graph.g5.islands[0].x, at);
  assert.deepEqual(places(nodes), towers);
  const was = replaced;
  frames(9000);
  assert.equal(graph.circuitGlide, null);
  assert.equal(replaced, was + 1);
  assert.equal(ground.at.x, 300);
  clearTimeout(graph.g5T);
});

test('the towers of a lot follow their places', () => {
  const array = new Float32Array(4), mesh = { geometry: { attributes: Object.fromEntries(['iPlace', 'iRun', 'iState'].map((k) => [k, { array: k === 'iPlace' ? array : new Float32Array(4), itemSize: 4 }])) } };
  moveCircuitTowers(mesh, [{ x: 12, z: -7, h: 3, r: 1 }]);
  assert.deepEqual([array[0], array[1], array[3]], [12, -7, 3]);
});

test('what stands at load is not tidied', () => {
  forgetTidy();
  noteTidy([], []);
  noteTidy(members(), NETS);
  assert.equal(graph.tidy.pending.since, null);
});

test('setG5 passes only island sessions to noteTidy when B2 sharing is active', () => {
  V.THREE.LineLoop ??= class extends V.THREE.Line { computeLineDistances() {} };
  scene();
  forgetTidy();
  const mine = { id: 's:mine', sess: { code: 'mine', repo: 'atlas', started_at: '2026-12-01T00:00:00Z', is_mine: true, liaisons: [] }, x: 0, y: 0, z: 0 };
  const lent = { id: 's:lent', sess: { code: 'lent', repo: 'atlas', started_at: '2026-12-01T00:01:00Z', is_mine: true, liaisons: [{ id: 2 }] }, x: 0, y: 0, z: 0 };
  const ext = { id: 's:ext', sess: { code: 'ext', repo: '', started_at: '2026-12-01T00:02:00Z', is_mine: false, owner_display_name: 'Peer', liaisons: [] }, x: 0, y: 0, z: 0 };
  graph.nodes = new Map([mine, lent, ext].map((n) => [n.id, n]));
  graph.links = new Map();
  graph.b2Model = { teams: [{ id: 2, name: 'Core', peers: [{ name: 'Peer', handle: 'peer' }] }], organization: { name: 'Acme' } };
  graph.G.graphData = () => ({ nodes: [...graph.nodes.values()], links: [] });
  graph.G.d3ReheatSimulation = () => {};
  setG5();
  answerPlans();
  assert.deepEqual(graph.tidy.sessions.map((s) => s.id), ['s:mine']);
  clearTimeout(graph.g5T);
  graph.b2Model = null;
});

test('tidied re-adds askedRepos to dirtyRepos when seats are missing or members changed', () => {
  scene();
  graph.G.d3ReheatSimulation = () => {};
  const borealKept = circuitKept([
    { id: 'b:0', code: 'b0', chain: 'b0', launcher: null, started: 1, repo: 'boreal' },
    { id: 'b:1', code: 'b1', chain: 'b1', launcher: 'b0', started: 2, repo: 'boreal' },
  ], { ...G5, nets: [], circuit: true });
  graph.seats.set('boreal', borealKept);
  graph.tidy.dirtyRepos = new Set(['atlas', 'boreal']);
  graph.tidy.sessions = [...members(), { id: 'b:0', code: 'b0', chain: 'b0', launcher: null, started: 1, repo: 'boreal' }];
  frames(5200);
  const [worker, sent] = asked();
  assert.equal(graph.tidy.dirtyRepos.size, 0);
  const savedSeats = graph.seats;
  graph.seats = null;
  worker.on.message({ data: answerTidy(sent) });
  assert.deepEqual([...graph.tidy.dirtyRepos].sort(), ['atlas', 'boreal']);
  graph.seats = savedSeats;
  graph.tidy.pending.since = graph.tidy.pending.last = clock;
  frames(5200);
  const [w2, sent2] = asked();
  assert.equal(graph.tidy.dirtyRepos.size, 0);
  graph.tidy.sessions.push({ id: 'b:1', code: 'b1', chain: 'b1', launcher: 'b0', started: 2, repo: 'boreal' });
  w2.on.message({ data: answerTidy(sent2) });
  assert.deepEqual([...graph.tidy.dirtyRepos].sort(), ['atlas', 'boreal']);
});

test('setG5 forwards handoff_codes and launcher_code fallback from entryOf so handed-off families stay welded', () => {
  V.THREE.LineLoop ??= class extends V.THREE.Line { computeLineDistances() {} };
  scene();
  forgetTidy();
  forgetLayout();
  const mk = (code, extra = {}) => ({
    id: `s:${code}`,
    sess: { code, chain: code, repo: 'atlas', started_at: '2026-12-01T00:00:00Z', is_mine: true, liaisons: [], ...extra },
    x: 0, y: 0, z: 0,
  });
  const list = [
    mk('lead-2', { handoff_codes: ['lead-1'] }),
    mk('other', { started_at: '2026-12-01T00:01:00Z' }),
    ...Array.from({ length: 6 }, (_, i) => mk(`o${i}`, { live_launcher_code: 'other', started_at: `2026-12-01T00:0${i + 2}:00Z` })),
    mk('child', { live_launcher_code: null, launcher_code: 'lead-1', started_at: '2026-12-01T00:10:00Z' }),
  ];
  graph.nodes = new Map(list.map((n) => [n.id, n]));
  graph.links = new Map();
  graph.G.graphData = () => ({ nodes: [...graph.nodes.values()], links: [] });
  graph.G.d3ReheatSimulation = () => {};
  setG5();
  answerPlans();
  clearTimeout(graph.g5T);
  const leadSeat = graph.seats.get('atlas').seats.get('lead-2');
  const otherSeat = graph.seats.get('atlas').seats.get('other');
  const childSeat = graph.seats.get('atlas').seats.get('child');
  assert.ok(Math.hypot(childSeat.x - leadSeat.x, childSeat.z - leadSeat.z) < Math.hypot(childSeat.x - otherSeat.x, childSeat.z - otherSeat.z));
});

const drifting = () => {
  const { nodes } = scene();
  forgetTidy();
  const ground = graph.seats.get('atlas');
  ground.at = { x: 0, z: 0 };
  graph.g5 = { rule: { x: 0, z: 0 }, floor: 0, sessions: new Map(), threads: new Map(), humans: new Map(),
    islands: [{ repo: 'atlas', x: 0, z: 0, R: ground.size, members: [], n: 0, working: 0 }] };
  graph.g5Memory = { islands: new Map([['atlas', { x: 0, z: 0, R: ground.size }]]), sessions: new Map() };
  const before = places(nodes);
  noteTidy(members(23), NETS, null, laidFrom);
  noteTidy(members(), NETS);
  frames(5200);
  const [w, d] = asked();
  w.on.message({ data: { tidy: d.tidy, moves: [], stands: new Map([['atlas', { size: ground.size, at: { x: 300, z: 0 } }]]) } });
  route(w);
  frames(3500);
  return { nodes, ground, before };
};
const asks = () => workers.flatMap((w) => w.asked.filter((d) => d.tidy)).length;

test('a ground that moves glides with its towers', () => {
  const { nodes, ground, before } = drifting();
  assert.ok(graph.g5.islands[0].x > 0 && graph.g5.islands[0].x < 300);
  const was = replaced;
  frames(9000);
  assert.deepEqual([ground.at.x, graph.g5.islands[0].x], [300, 300]);
  assert.deepEqual([graph.g5Memory, replaced], [null, was + 1]);
  places(nodes).forEach(([x], i) => assert.ok(Math.abs(x - before[i][0] - 300) < 1e-6));
});

test('under a paused glide a data refresh leaves the ground with its towers', () => {
  drifting();
  graph.hoverNode = { sess: {} };
  frames(1000);
  const paused = graph.g5.islands[0].x;
  graph.g5 = { ...graph.g5, gliding: false, islands: graph.g5.islands.map((i) => ({ ...i, x: 0 })) };
  frames(1000);
  graph.hoverNode = null;
  assert.equal(graph.g5.islands[0].x, paused);
});

test('at most two towers are mended after a change, and the others do not move', () => {
  const { nodes } = scene(), start = places(nodes);
  frames(5200);
  answer();
  frames(9000);
  const moved = [...nodes.values()].filter((n) => n.sess).filter((n, i) => Math.hypot(n.x - start[i][0], n.z - start[i][1]) > 1e-6).map((n) => n.id);
  assert.ok(moved.includes(`s:${STRAY}`));
  assert.ok(moved.length <= 2, moved.join());
});

test('a tidying tells how many towers go and the longest way', () => {
  const sent = [], fetched = globalThis.fetch;
  globalThis.fetch = async (_url, { body }) => { sent.push(...JSON.parse(body).events); return { ok: true }; };
  const { nodes } = scene(), start = places(nodes);
  frames(5200);
  recordNetworkTelemetry({ kind: 'network_open_stalled' });
  sent.length = 0;
  answer();
  recordNetworkTelemetry({ kind: 'network_open_stalled' });
  globalThis.fetch = fetched;
  frames(9000);
  const ways = places(nodes).map(([x, z], i) => Math.hypot(x - start[i][0], z - start[i][1])).filter((way) => way > 0.05);
  const { details } = sent.find((event) => event.step === 'tidy_start');
  assert.match(details, new RegExp(`moved=${ways.length} max_travel=${Math.round(Math.max(...ways) * 10) / 10} `));
});

test('tracks laid again fade without a tower moving', () => {
  const { nodes, towers } = scene();
  const how = trackRouter(towers, [], NETS, new Map(), {});
  how.lay();
  graph.circuitBoard = winding(how.board);
  const start = places(nodes);
  frames(5200);
  const [w, d] = asked();
  w.on.message({ data: { tidy: d.tidy, moves: [] } });
  w.on.message({ data: { asked: w.asked.at(-1).asked, board: how.board, draft: false } });
  assert.ok(graph.tidyGlide);
  const was = clock;
  while (graph.tidyGlide && clock - was < 9000) { frames(16); assert.deepEqual(places(nodes), start); }
  assert.ok(clock - was < 5000, `a fade alone is short, ${clock - was}`);
  assert.equal(graph.circuitBoard, how.board);
});

const reordered = () => {
  const { nodes } = scene(), end = structuredClone(graph.seats), leads = [];
  Object.assign(end.get('atlas'), { at: { x: 300, z: 0 }, lent: undefined });
  noteTidy(members(), NETS, null, laidFrom);
  const start = places(nodes), rim = { circle: 500, faced: false, teams: new Map(), peers: new Map() };
  reorder({ seats: end, rim }, (ms) => leads.push([ms, places(nodes)]));
  return { nodes, leads, start, rim };
};

test('Reframe takes the camera and the towers in one movement', () => {
  const { nodes, leads, start, rim } = reordered();
  assert.deepEqual(leads, [], 'the camera waits for the tracks');
  route(graph.tidy.worker);
  assert.deepEqual(leads, [[1600, start]]);
  graph.hoverNode = { sess: {} };
  frames(800);
  assert.notDeepEqual(places(nodes), start, 'the pointer left on the button or a tower does not hold it');
  assert.notEqual(graph.rim, rim);
  frames(900);
  assert.equal(graph.tidyGlide, null);
  assert.equal(graph.rim, rim);
  places(nodes).forEach(([x], i) => assert.ok(Math.abs(x - start[i][0] - 300) < 1e-6));
});

test('when the worker fails, Reframe still puts everything in order and moves the camera', () => {
  const { leads, rim } = reordered(), was = replaced;
  graph.tidy.worker.on.error();
  assert.equal(leads.length, 1);
  assert.deepEqual([graph.seats.get('atlas').at, graph.rim], [{ x: 300, z: 0 }, rim]);
  frames(100);
  assert.equal(replaced, was + 1, 'the scene is laid again, once');
});

test('a session that arrives while Reframe waits for its tracks starts it again with everyone', () => {
  const { leads } = reordered();
  noteTidy(members(25), NETS);
  assert.deepEqual([leads.length, graph.reorder], [0, true]);
  forgetTidy();
  assert.equal(graph.reorder, false);
});
