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

const { graph } = await load('network/network-graph.ts');
const { sessionTag } = await load('network/network-tags.ts');
const { threadTag } = await load('network/network-names.ts');
const { resolveCircuitNames } = await load('network/network-circuit-names.ts');
const { selectRendered } = await load('network/network-renders.ts');
const { forgetPalette } = await load('network/network-palette.ts');
selectRendered('circuit');

const { THREE: BaseT } = createFakeVendor3D();

class Matrix4 {
  constructor(vals) {
    this.elements = new Float32Array(vals || [
      1, 0, 0, 0,
      0, 1, 0, 0,
      0, 0, 1, 0,
      0, 0, 0, 1,
    ]);
  }
}

class Vector4 {
  constructor(x, y, z, w) { this.x = x; this.y = y; this.z = z; this.w = w; }
  applyMatrix4(m) {
    const e = m && m.elements ? m.elements : [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1];
    const { x, y, z, w } = this;
    this.x = e[0] * x + e[4] * y + e[8] * z + e[12] * w;
    this.y = e[1] * x + e[5] * y + e[9] * z + e[13] * w;
    this.z = e[2] * x + e[6] * y + e[10] * z + e[14] * w;
    this.w = e[3] * x + e[7] * y + e[11] * z + e[15] * w;
    return this;
  }
}

const T = { ...BaseT, Matrix4, Vector4 };

function installRealisticProject() {
  const orig = BaseT.Vector3.prototype.project;
  BaseT.Vector3.prototype.project = function (cam) {
    const px = cam?.position?.x || 0;
    const pz = cam?.position?.z || 0;
    const m0 = cam?.projectionMatrix?.elements?.[0] ?? 2;
    this.x = ((this.x - px * 0.08) / 500) * (m0 / 2);
    this.y = ((this.z - pz * 0.08) / 400) * (m0 / 2);
    this.z = 0.5;
    return this;
  };
  return () => { BaseT.Vector3.prototype.project = orig; };
}

function makeScene(clockRef) {
  const camera = {
    fov: 18,
    position: new T.Vector3(0, 760, 820),
    matrixWorldInverse: new Matrix4(),
    projectionMatrix: new Matrix4([2, 0, 0, 0, 0, 2, 0, 0, 0, 0, -1, -1, 0, 0, -2, 0]),
  };
  const host = env.doc.querySelector('#scene');
  host.getBoundingClientRect = () => ({ left: 0, top: 0, right: 1200, bottom: 800, width: 1200, height: 800 });
  Object.assign(graph, {
    V: { THREE: T },
    G: { camera: () => camera, scene: () => new T.Group() },
    host,
    zone: { t: clockRef.now + 1e9, haut: 44, bas: 32 },
    nodes: new Map(),
    aviz: new Map(),
    hviz: new Map(),
    tviz: new Map(),
    labels: new Map(),
    hlNode: null,
    nbrs: new Set(),
    sheetSession: null,
    circuitGoldIds: new Set(),
    circuitRinged: new Set(),
    circuitRings: new Map(),
    circuitLife: { motions: new Map() },
    circuitLeft: {},
    circuitAsked: null,
    circuitChoseAt: 0,
    circuitNear: false,
    circuitNamesCache: null,
    curvesRead: { readAt: Date.now(), inFlight: false },
    dayCurvesRead: { readAt: Date.now(), inFlight: false },
  });
  return { camera, host };
}

function makeTower(key, { x, y = 70, z = 0, lit = true, width = 0.5, head = false, rank = 0, state = 'working', agentType = 'claude-code', motionSign = 'working', nx = 300, ny = 220 }) {
  const sess = {
    session_id: Number(key.replace(/\D/g, '')) || 1,
    code: key,
    agent_handle: `${key}@host`,
    agent_type: agentType,
    state,
    messages: 4,
    recent: lit ? 2 : 0,
    threads: [1],
    metrics: { percent: 30, context_used: 30000, context_limit: 100000 },
  };
  const node = { id: key, x, y, z, sess, __lit: lit, __width: width, __head: head, __rank: rank };
  const visual = { n: node, grp: new T.Group(), dim: false };
  graph.nodes.set(key, node);
  graph.aviz.set(key, visual);
  graph.circuitLife.motions.set(key, { sign: motionSign });
  const el = env.doc.createElement('div');
  sessionTag(el, sess);
  return { key, el, node, visual, pending: { key, el, nx, ny, y: ny - 10 } };
}

function makeThread(key, { x = 0, z = 0, nx = 260, ny = 300, gold = false, ringed = true, circuitRing = false }) {
  const fil = { id: Number(key.replace(/\D/g, '')) || 1, subject: `Thread ${key}`, state: 'open' };
  const node = { id: key, x, y: 10, z, fil };
  graph.nodes.set(key, node);
  if (gold) graph.circuitGoldIds.add(key);
  if (ringed) graph.circuitRinged.add(key);
  if (circuitRing) graph.circuitRings.set(key, { x, z, level: 0 });
  const el = env.doc.createElement('div');
  threadTag(el, fil);
  return { key, el, node, pending: { key, el, nx, ny, y: ny - 10 } };
}

function makeHuman(key, { x = 0, z = 80, nx = 600, ny = 520, invite = false, teammate = false, online = true, scaleX = 18 }) {
  const node = { id: key, x, y: 19, z, invite, teammate, presence: { state: online ? 'online' : 'offline', online } };
  const visual = { n: node, sph: { scale: { x: scaleX } } };
  graph.nodes.set(key, node);
  graph.hviz.set(key, visual);
  const el = env.doc.createElement('div');
  el.textContent = key;
  return { key, el, node, visual, pending: { key, el, hum: true, nx, ny, y: ny - 20 } };
}

function instrumentWrites(pending, aviz) {
  const counts = { style: 0, dataset: 0, signDataset: 0, classList: 0, sprite: 0, reflow: 0 };
  for (const p of pending) {
    for (const prop of ['overflow', 'transition', 'opacity', 'transform']) {
      let val = p.el.style[prop];
      Object.defineProperty(p.el.style, prop, {
        configurable: true,
        get() { return val; },
        set(next) { counts.style += 1; val = next; },
      });
    }
    const rawDataset = p.el.dataset;
    p.el.dataset = new Proxy(rawDataset, {
      set(target, prop, value) { counts.dataset += 1; target[prop] = value; return true; },
      deleteProperty(target, prop) { counts.dataset += 1; delete target[prop]; return true; },
    });
    const nameEl = p.el.querySelector('.gl-name');
    if (nameEl) {
      const rawNameDs = nameEl.dataset;
      nameEl.dataset = new Proxy(rawNameDs, {
        set(target, prop, value) { counts.signDataset += 1; target[prop] = value; return true; },
        deleteProperty(target, prop) { counts.signDataset += 1; delete target[prop]; return true; },
      });
    }
    const origToggle = p.el.classList.toggle;
    p.el.classList.toggle = (...args) => { counts.classList += 1; return origToggle(...args); };
    let w = p.el.offsetWidth;
    let h = p.el.offsetHeight;
    Object.defineProperty(p.el, 'offsetWidth', { configurable: true, get() { counts.reflow += 1; return w; }, set(v) { w = v; } });
    Object.defineProperty(p.el, 'offsetHeight', { configurable: true, get() { counts.reflow += 1; return h; }, set(v) { h = v; } });
  }
  for (const v of aviz.values()) {
    const sp = v.circuitSign;
    if (!sp) continue;
    let vis = sp.visible;
    Object.defineProperty(sp, 'visible', { configurable: true, get() { return vis; }, set(val) { counts.sprite += 1; vis = val; } });
    const origScale = sp.scale.set.bind(sp.scale);
    sp.scale.set = (...a) => { counts.sprite += 1; return origScale(...a); };
    const origPos = sp.position.set.bind(sp.position);
    sp.position.set = (...a) => { counts.sprite += 1; return origPos(...a); };
    let dt = sp.material.depthTest;
    Object.defineProperty(sp.material, 'depthTest', { configurable: true, get() { return dt; }, set(val) { counts.sprite += 1; dt = val; } });
    let op = sp.material.opacity;
    Object.defineProperty(sp.material, 'opacity', { configurable: true, get() { return op; }, set(val) { counts.sprite += 1; op = val; } });
  }
  return counts;
}

function captureVisibleState(pending, aviz) {
  return {
    circuitNear: !!graph.circuitNear,
    labels: pending.map((p) => ({
      key: p.key,
      opacity: p.el.style.opacity || '',
      transform: p.el.style.transform || '',
      transition: p.el.style.transition || '',
      overflow: p.el.style.overflow || '',
      circuit: p.el.dataset.circuit || '',
      tie: p.el.dataset.tie ?? null,
      sign: p.el.querySelector('.gl-name')?.dataset.sign ?? null,
      hovered: p.el.classList.contains('hovered'),
      on: !!p.el.__on,
    })),
    sprites: [...aviz.entries()].map(([id, v]) => ({
      id,
      exists: !!v.circuitSign,
      visible: v.circuitSign?.visible ?? null,
      scale: v.circuitSign ? [v.circuitSign.scale.x, v.circuitSign.scale.y, v.circuitSign.scale.z] : null,
      position: v.circuitSign ? [v.circuitSign.position.x, v.circuitSign.position.y, v.circuitSign.position.z] : null,
      depthTest: v.circuitSign?.material.depthTest ?? null,
      opacity: v.circuitSign?.material.opacity ?? null,
    })),
  };
}

test('idle Circuit frames skip placement with zero DOM, style, dataset, classList, reflow, or sprite writes', () => {
  const restoreProject = installRealisticProject();
  const realNow = performance.now;
  const clock = { now: 1000 };
  performance.now = () => clock.now;
  try {
    makeScene(clock);
    const t1 = makeTower('s:1', { x: -160, z: -80, nx: 220, ny: 200 });
    const t2 = makeTower('s:2', { x: 140, z: -60, lit: false, state: 'listening', motionSign: 'cold', nx: 560, ny: 220 });
    const h1 = makeHuman('h:me', { x: 0, z: 120, nx: 400, ny: 520 });
    const th1 = makeThread('t:10', { x: -80, z: 80, nx: 260, ny: 420, gold: true });
    const pending = [t1.pending, t2.pending, h1.pending, th1.pending];
    const plates = [{ g: 40, d: 140, h2: 60, b: 86 }];

    resolveCircuitNames(pending, 1200, 800, null, plates);
    const settledAt = graph.circuitNamesCache.computedAtMs;
    assert.equal(settledAt, 1000);

    const counts = instrumentWrites(pending, graph.aviz);
    for (let i = 0; i < 5; i++) {
      clock.now += 16;
      resolveCircuitNames(pending, 1200, 800, null, plates);
    }
    assert.equal(graph.circuitNamesCache.computedAtMs, settledAt, 'no recomputation on idle frames');
    assert.deepEqual(counts, { style: 0, dataset: 0, signDataset: 0, classList: 0, sprite: 0, reflow: 0 });

    clock.now += 16;
    resolveCircuitNames(pending, 1200, 800, null, [{ g: 41, d: 141, h2: 60, b: 86 }]);
    assert.equal(graph.circuitNamesCache.computedAtMs, clock.now, 'plate change triggers recomputation');
    assert.deepEqual(counts, { style: 0, dataset: 0, signDataset: 0, classList: 0, sprite: 0, reflow: 0 },
      'unchanged DOM and sprite properties are not rewritten even on a dirty frame');
  } finally {
    performance.now = realNow;
    restoreProject();
  }
});

test('every invalidation cause triggers a new Circuit placement, including off-pending towers and mock matrices', () => {
  const restoreProject = installRealisticProject();
  const realNow = performance.now;
  const clock = { now: 2000 };
  performance.now = () => clock.now;
  try {
    const { camera } = makeScene(clock);
    const t1 = makeTower('s:1', { x: -120, z: -40, nx: 260, ny: 220 });
    const tOff = makeTower('s:99', { x: 240, z: -40, nx: 900, ny: 220 });
    const hMe = makeHuman('h:me', { x: 0, z: 140, nx: 600, ny: 560 });
    const hPeer = makeHuman('h:peer', { x: 180, z: 140, nx: 840, ny: 560, teammate: true, online: true });
    const th1 = makeThread('t:1', { x: -40, z: 100, nx: 420, ny: 420, gold: false, ringed: true });
    let pending = [t1.pending, hMe.pending, hPeer.pending, th1.pending];
    let width = 1200, height = 800, hover = null;
    let plates = [{ g: 20, d: 120, h2: 60, b: 84 }];

    const run = () => {
      clock.now += 20;
      resolveCircuitNames(pending, width, height, hover, plates);
      return graph.circuitNamesCache.computedAtMs === clock.now;
    };
    const assertInvalidates = (label, mutate) => {
      run();
      assert.equal(run(), false, `${label}: steady frame before mutation must hit cache`);
      mutate();
      assert.equal(run(), true, `${label}: mutation must invalidate cache`);
    };

    assertInvalidates('camera.fov', () => { camera.fov = 22; });
    assertInvalidates('camera.position', () => { camera.position.x = 15; });
    assertInvalidates('camera.matrixWorldInverse.elements', () => { camera.matrixWorldInverse.elements[12] = 4; });
    assertInvalidates('camera.projectionMatrix.elements', () => { camera.projectionMatrix.elements[0] = 2.2; });
    assertInvalidates('mock empty matrix object', () => { camera.matrixWorldInverse = {}; camera.projectionMatrix = {}; });
    assertInvalidates('mock matrix replacement', () => { camera.projectionMatrix = {}; });
    assertInvalidates('missing undefined matrices', () => { camera.matrixWorldInverse = undefined; camera.projectionMatrix = undefined; });
    camera.matrixWorldInverse = new Matrix4();
    camera.projectionMatrix = new Matrix4([2, 0, 0, 0, 0, 2, 0, 0, 0, 0, -1, -1, 0, 0, -2, 0]);

    assertInvalidates('width', () => { width = 1100; });
    assertInvalidates('height', () => { height = 740; });
    assertInvalidates('zone.haut', () => { graph.zone = { t: clock.now + 1e9, haut: 64, bas: 32 }; });
    assertInvalidates('zone.bas', () => { graph.zone = { t: clock.now + 1e9, haut: 64, bas: 52 }; });

    assertInvalidates('hover', () => { hover = 's:1'; });
    assertInvalidates('hover clear', () => { hover = null; });
    assertInvalidates('hlNode', () => { graph.hlNode = t1.node; });
    assertInvalidates('hlNode clear', () => { graph.hlNode = null; });
    assertInvalidates('sheetSession', () => { graph.sheetSession = 1; });
    assertInvalidates('nbrs', () => { graph.nbrs.add('t:1'); });
    assertInvalidates('theHuman id', () => { hMe.node.teammate = true; });
    hMe.node.teammate = false;

    assertInvalidates('pending order', () => { pending = [hMe.pending, t1.pending, hPeer.pending, th1.pending]; });
    assertInvalidates('pending.nx', () => { th1.pending.nx += 5; });
    assertInvalidates('pending.ny', () => { th1.pending.ny += 5; });
    assertInvalidates('pending.y', () => { hMe.pending.y += 5; });
    assertInvalidates('pending.hum', () => { th1.pending.hum = true; });
    th1.pending.hum = false;
    assertInvalidates('pending.el identity', () => {
      const replacement = env.doc.createElement('div');
      replacement.textContent = hMe.el.textContent;
      hMe.pending.el = replacement;
    });

    assertInvalidates('off-pending tower x', () => { tOff.node.x += 12; });
    assertInvalidates('off-pending tower y', () => { tOff.node.y += 12; });
    assertInvalidates('off-pending tower z', () => { tOff.node.z += 12; });
    assertInvalidates('off-pending tower __lit', () => { tOff.node.__lit = false; });
    assertInvalidates('off-pending tower __width', () => { tOff.node.__width = 0.7; });
    assertInvalidates('off-pending tower __head', () => { tOff.node.__head = true; });
    assertInvalidates('off-pending tower __rank', () => { tOff.node.__rank = 3; });
    assertInvalidates('off-pending tower sess.state', () => { tOff.node.sess.state = 'listening'; });
    assertInvalidates('off-pending tower sessionSceneState (hibernated)', () => { tOff.node.sess.hibernated = true; });
    assertInvalidates('off-pending tower sess.agent_type', () => { tOff.node.sess.agent_type = 'gemini-cli'; });
    assertInvalidates('off-pending tower grp.visible', () => { tOff.visual.grp.visible = false; });
    tOff.visual.grp.visible = true;
    assertInvalidates('off-pending tower dim', () => { tOff.visual.dim = true; });
    assertInvalidates('off-pending tower circuitSign cleared', () => { tOff.visual.circuitSign = undefined; });
    assertInvalidates('off-pending tower circuitLife motion sign', () => { graph.circuitLife.motions.set('s:99', { sign: 'cold' }); });

    assertInvalidates('circuitGoldIds', () => { graph.circuitGoldIds.add('t:1'); });
    assertInvalidates('circuitRinged', () => { graph.circuitRinged.delete('t:1'); });
    assertInvalidates('circuitRings', () => { graph.circuitRings.set('t:1', { x: 0, z: 0, level: 0 }); });

    assertInvalidates('label className', () => { th1.el.classList.add('fil-actif'); });
    assertInvalidates('label .gl-name text', () => { t1.el.querySelector('.gl-name').textContent = 'Renamed'; });
    assertInvalidates('label plain textContent', () => { th1.el.textContent = 'Renamed thread'; });
    assertInvalidates('label dataset.circuit', () => { th1.el.dataset.circuit = 'stale'; });
    assertInvalidates('label dataset.sign', () => { t1.el.querySelector('.gl-name').dataset.sign = 'stale'; });
    assertInvalidates('label dataset.tie', () => { th1.el.dataset.tie = 'left'; });
    assertInvalidates('label style.overflow', () => { th1.el.style.overflow = 'visible'; });

    assertInvalidates('human presence', () => { hPeer.node.presence = { state: 'offline', online: false }; });
    assertInvalidates('human invite', () => { hPeer.node.invite = true; });
    assertInvalidates('human teammate', () => { hPeer.node.teammate = false; });
    assertInvalidates('hviz scale', () => { hMe.visual.sph.scale.x = 28; });

    assertInvalidates('plates', () => { plates = [{ g: 25, d: 125, h2: 60, b: 84 }]; });

    assertInvalidates('palette light/dark', () => {
      env.doc.documentElement.dataset.theme = 'clair';
      forgetPalette();
    });
    env.doc.documentElement.dataset.theme = 'sombre';
    forgetPalette();

    assertInvalidates('language', () => { setAppLanguage('fr'); });
    setAppLanguage('en');
  } finally {
    performance.now = realNow;
    restoreProject();
  }
});

test('hidden names return on time via nextDueMs for both NAME_RETURN_WAIT_MS and CHOOSE_MS on a still scene', () => {
  const restoreProject = installRealisticProject();
  const realNow = performance.now;
  const clock = { now: 1000 };
  performance.now = () => clock.now;
  try {
    makeScene(clock);
    const a = makeThread('t:1', { nx: 300, ny: 300, gold: true });
    const b = makeThread('t:2', { nx: 520, ny: 300, gold: true });
    const pending = [a.pending, b.pending];

    resolveCircuitNames(pending, 1200, 800, null, []);
    assert.equal(a.el.style.opacity, '');
    assert.equal(b.el.style.opacity, '');

    clock.now = 1500;
    b.pending.nx = 300;
    resolveCircuitNames(pending, 1200, 800, null, []);
    assert.equal(b.el.style.opacity, '0');
    assert.equal(graph.circuitLeft['t:2'], 1500);

    clock.now = 1700;
    b.pending.nx = 520;
    resolveCircuitNames(pending, 1200, 800, null, []);
    assert.equal(b.el.style.opacity, '0', 'b stays hidden during cooldown');
    assert.equal(graph.circuitNamesCache.nextDueMs, 2200);

    const counts = instrumentWrites(pending, graph.aviz);
    for (const t of [1850, 2000, 2199]) {
      clock.now = t;
      resolveCircuitNames(pending, 1200, 800, null, []);
      assert.equal(graph.circuitNamesCache.computedAtMs, 1700, `t=${t} must skip`);
      assert.equal(b.el.style.opacity, '0');
    }
    assert.equal(counts.style, 0);

    clock.now = 2200;
    resolveCircuitNames(pending, 1200, 800, null, []);
    assert.equal(graph.circuitNamesCache.computedAtMs, 2200);
    assert.equal(b.el.style.opacity, '', 'b returns right at leftAt + 700ms');
    assert.equal(graph.circuitNamesCache.nextDueMs, null, 'no more pending wakeups');

    const afterStyle = counts.style;
    for (const t of [2216, 2600, 10000]) {
      clock.now = t;
      resolveCircuitNames(pending, 1200, 800, null, []);
      assert.equal(graph.circuitNamesCache.computedAtMs, 2200);
    }
    assert.equal(counts.style, afterStyle);

    const c = makeThread('t:3', { nx: -500, ny: 300, gold: true });
    pending.push(c.pending);
    clock.now = 3000;
    resolveCircuitNames(pending, 1200, 800, null, []);
    assert.equal(c.el.style.opacity, '0', 'off-screen label starts hidden');

    clock.now = 3100;
    c.pending.nx = 740;
    resolveCircuitNames(pending, 1200, 800, null, []);
    assert.equal(c.el.style.opacity, '0');
    assert.equal(graph.circuitNamesCache.nextDueMs, 3350);

    clock.now = 3349;
    resolveCircuitNames(pending, 1200, 800, null, []);
    assert.equal(graph.circuitNamesCache.computedAtMs, 3100);
    assert.equal(c.el.style.opacity, '0');

    clock.now = 3350;
    resolveCircuitNames(pending, 1200, 800, null, []);
    assert.equal(c.el.style.opacity, '', 'c appears right at circuitChoseAt + CHOOSE_MS');
    assert.equal(graph.circuitNamesCache.nextDueMs, null);

    clock.now = 3400;
    c.pending.nx = 300;
    resolveCircuitNames(pending, 1200, 800, null, []);
    assert.equal(c.el.style.opacity, '', 'c stays shown before next choose slot');
    assert.equal(graph.circuitNamesCache.nextDueMs, 3700);
    clock.now = 3700;
    resolveCircuitNames(pending, 1200, 800, null, []);
    assert.equal(c.el.style.opacity, '0', 'overlapping c hides at circuitChoseAt + CHOOSE_MS');
  } finally {
    performance.now = realNow;
    restoreProject();
  }
});

test('cached placement matches forced full recomputation identically at rest, during camera motion, and on hover', () => {
  const restoreProject = installRealisticProject();
  const realNow = performance.now;

  function runSequence(forceRecompute) {
    const clock = { now: 5000 };
    performance.now = () => clock.now;
    const { camera } = makeScene(clock);
    const items = [
      makeTower('s:1', { x: -180, z: -90, lit: true, width: 0.6, nx: 260, ny: 220 }),
      makeTower('s:2', { x: -40, z: -80, lit: false, state: 'listening', motionSign: 'cold', width: 0.5, nx: 390, ny: 220 }),
      makeTower('s:3', { x: 160, z: -60, lit: false, state: 'hibernated', motionSign: 'hibernated', width: 0.45, nx: 620, ny: 240 }),
      makeHuman('h:me', { x: 0, z: 140, nx: 600, ny: 560 }),
      makeThread('t:1', { x: -90, z: 60, nx: 340, ny: 400, gold: true }),
      makeThread('t:2', { x: 90, z: 60, nx: 380, ny: 400, gold: true }),
    ];
    const pending = items.map((x) => x.pending);
    const plates = [{ g: 40, d: 150, h2: 60, b: 86 }, { g: 820, d: 940, h2: 400, b: 426 }];
    const frames = [];

    const step = (dt, hover = null) => {
      clock.now += dt;
      if (forceRecompute) graph.circuitNamesCache = null;
      resolveCircuitNames(pending, 1200, 800, hover, plates);
      frames.push(captureVisibleState(pending, graph.aviz));
    };

    step(0);
    for (let i = 0; i < 6; i++) step(16);
    for (let i = 1; i <= 12; i++) {
      camera.position.x = i * 18;
      camera.position.z = 820 - i * 12;
      camera.matrixWorldInverse.elements[12] = -camera.position.x;
      pending[4].nx = 340 + i * 6;
      step(40);
    }
    step(16, 's:2');
    for (let i = 0; i < 4; i++) step(16, 's:2');
    step(16, null);
    for (let i = 0; i < 12; i++) step(100, null);
    return frames;
  }

  try {
    const cachedFrames = runSequence(false);
    const freshFrames = runSequence(true);
    assert.equal(cachedFrames.length, freshFrames.length);
    for (let i = 0; i < cachedFrames.length; i++) {
      assert.deepEqual(cachedFrames[i], freshFrames[i], `frame #${i} must match forced recomputation`);
    }
  } finally {
    performance.now = realNow;
    restoreProject();
  }
});

test('toggling dataset.ctxNature without changing text invalidates the dirty-check cache', () => {
  const restoreProject = installRealisticProject();
  const realNow = performance.now;
  const clock = { now: 8000 };
  performance.now = () => clock.now;

  try {
    makeScene(clock);
    const tower = makeTower('s:1', { x: -120, z: -60, lit: true, width: 0.6, nx: 300, ny: 240 });
    tower.el.dataset.ctxNature = 'fill';
    const pending = [tower.pending];
    const plates = [{ g: 40, d: 150, h2: 60, b: 86 }];

    resolveCircuitNames(pending, 1200, 800, null, plates);
    const firstSnap = graph.circuitNamesCache.snapshot;
    assert.equal(firstSnap.pending[0].datasetCtxNature, 'fill');

    clock.now += 16;
    resolveCircuitNames(pending, 1200, 800, null, plates);
    assert.equal(graph.circuitNamesCache.snapshot, firstSnap, 'unchanged ctxNature should hit cache');

    clock.now += 16;
    tower.el.dataset.ctxNature = 'cumulative';
    resolveCircuitNames(pending, 1200, 800, null, plates);
    const secondSnap = graph.circuitNamesCache.snapshot;
    assert.notEqual(secondSnap, firstSnap, 'toggling ctxNature must invalidate dirty-check cache');
    assert.equal(secondSnap.pending[0].datasetCtxNature, 'cumulative');
  } finally {
    performance.now = realNow;
    restoreProject();
  }
});
