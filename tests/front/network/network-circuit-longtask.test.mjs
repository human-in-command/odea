import test from 'node:test';
import assert from 'node:assert/strict';

import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const env = installFakeDom();
env.mountNetworkDom();
localStorage.setItem('odea_circuit_new', '1');
localStorage.setItem('odea-network-rendering', 'circuit');

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
await load('network/network.ts');
const { graph } = await load('network/network-graph.ts');
const { drawColumnLots } = await load('network/network-circuit-batches.ts');
const { glows, moveGlows } = await load('network/network-circuit-towers.ts');
const { drawCircuitMessages } = await load('network/network-circuit-threads.ts');
const { circuitTracks } = await load('network/network-circuit-tracks.ts');
const { followIslands } = await load('network/network-follow.ts');
const { resolveCircuitNames } = await load('network/network-circuit-names.ts');
const { dressThread } = await load('network/network-viz.ts');
const { forgetPalette } = await load('network/network-palette.ts');
const { hasStandingSeat, wantsWholePlan } = await load('network/network-g5-layout-pure.ts');
const { g5Model } = await load('network/network-g5-window-pure.ts');

const { THREE: BaseT } = createFakeVendor3D();

function makeCountedThree() {
  const counts = { shader: 0, instGeo: 0, bufGeo: 0, basicMat: 0, mesh: 0 };
  class InstancedBufferGeometry extends BaseT.BufferGeometry {
    constructor() {
      super();
      counts.instGeo += 1;
      this.instanceCount = 0;
    }
  }
  class InstancedBufferAttribute extends BaseT.BufferAttribute {
    constructor(array, size) {
      super(array, size);
      this.usage = null;
    }
    setUsage(u) { this.usage = u; }
  }
  class BufferGeometry extends BaseT.BufferGeometry {
    constructor() {
      super();
      counts.bufGeo += 1;
      this.drawRange = { start: 0, count: Infinity };
    }
    setDrawRange(start, count) {
      this.drawRange = { start, count };
      return this;
    }
  }
  class ShaderMaterial extends BaseT.ShaderMaterial {
    constructor(opts) {
      super(opts);
      counts.shader += 1;
    }
  }
  class MeshBasicMaterial extends BaseT.MeshBasicMaterial {
    constructor(opts) {
      super(opts);
      counts.basicMat += 1;
    }
  }
  class Mesh extends BaseT.Mesh {
    constructor(g, m) {
      super(g, m);
      counts.mesh += 1;
    }
  }
  class Color extends BaseT.Color {
    constructor(v = 0xffffff) {
      super(v);
      this.hex = typeof v === 'number' ? v : 0x336699;
      this.r = ((this.hex >> 16) & 255) / 255;
      this.g = ((this.hex >> 8) & 255) / 255;
      this.b = (this.hex & 255) / 255;
    }
    getHex() { return this.hex; }
  }
  return {
    counts,
    THREE: {
      ...BaseT,
      Color,
      InstancedBufferGeometry,
      InstancedBufferAttribute,
      BufferGeometry,
      ShaderMaterial,
      MeshBasicMaterial,
      Mesh,
      DynamicDrawUsage: 35048,
      FrontSide: 0,
    },
  };
}

test('moveGlows and drawColumnLots update glows in place with zero ShaderMaterial or geometry allocations', () => {
  const { THREE, counts } = makeCountedThree();
  const sceneObj = new THREE.Group();
  const node = {
    id: 's:1',
    x: 20,
    y: 50,
    z: 30,
    __lit: true,
    sess: { session_id: 1, code: 'a1', state: 'working', agent_type: 'claude-code', metrics: { context_used: 40000 } },
  };
  const part = () => ({
    visible: true,
    position: { y: 0 },
    scale: { x: 1, y: 40 },
    material: { visible: true, userData: {}, color: new THREE.Color(0x4488cc), opacity: 1 },
  });
  const col = part();
  const aviz = new Map([['s:1', { n: node, grp: { visible: true, position: { y: 0 } }, dim: false, colonne: col, aretes: part() }]]);
  const hviz = new Map([['h:me', { n: { id: 'h:me', x: 0, y: 0, z: 0 }, grp: { visible: true }, dim: false }]]);
  Object.assign(graph, {
    V: { THREE },
    G: { scene: () => sceneObj },
    aviz,
    hviz,
    columnLots: new Map(),
    columnLotsOwner: undefined,
    circuitLife: { motions: new Map(), drawn: 0, opening: null },
    courbes: new Map(),
    curvesRead: { readAt: Date.now(), inFlight: false },
  });

  drawColumnLots();
  const firstGlowMesh = graph.columnLots.get('glow')?.objects?.[0];
  assert.ok(firstGlowMesh);
  assert.equal(firstGlowMesh.geometry.instanceCount, 3);
  const shadersAfterFirst = counts.shader;
  const instGeoAfterFirst = counts.instGeo;

  for (let i = 1; i <= 5; i++) {
    node.x = 20 + i * 7;
    col.scale.y = 40 + i * 5;
    drawColumnLots();
    assert.equal(graph.columnLots.get('glow').objects[0], firstGlowMesh);
  }
  assert.equal(counts.shader, shadersAfterFirst);
  assert.equal(counts.instGeo, instGeoAfterFirst);
  assert.equal(firstGlowMesh.geometry.attributes.iPlace.needsUpdate, true);
  assert.equal(firstGlowMesh.geometry.attributes.iPlace.array[0], 55);

  const tiny = glows(THREE, [{ x: 1, y: 2, z: 3, size: 10, flat: true, color: { r: 0.2, g: 0.4, b: 0.6 }, opacity: 0.5 }], true, 2);
  assert.equal(moveGlows(tiny, []), true);
  assert.equal(tiny.visible, false);
  assert.equal(tiny.geometry.instanceCount, 0);
  assert.equal(moveGlows(tiny, [
    { x: 1, y: 2, z: 3, size: 10, flat: false, color: { r: 0.1, g: 0.2, b: 0.3 }, opacity: 0.4 },
    { x: 4, y: 5, z: 6, size: 12, flat: true, color: { r: 0.5, g: 0.6, b: 0.7 }, opacity: 0.8 },
    { x: 7, y: 8, z: 9, size: 14, flat: true, color: { r: 0.8, g: 0.7, b: 0.6 }, opacity: 0.9 },
  ]), false);
});

test('drawCircuitMessages pools its 3 layer meshes with zero per-frame geometry or material allocations', () => {
  const { THREE, counts } = makeCountedThree();
  const sceneObj = new THREE.Group();
  const G1 = { scene: () => sceneObj };
  const s1 = { id: 's:1', x: 0, y: 0, z: 0, sess: { code: 'a1' } };
  const t1 = { id: 't:1', x: 60, y: 0, z: 0, fil: { id: 1, state: 'open' } };
  const link = { source: s1, target: t1 };
  Object.assign(graph, {
    V: { THREE },
    G: G1,
    nodes: new Map([['s:1', s1], ['t:1', t1]]),
    links: new Map([['t1|s:1', link]]),
    circuitHubs: new Map([['t:1', { x: 60, z: 0 }]]),
    circuitWays: new Map([['t:1|s:1', [{ x: 0, z: 0 }, { x: 30, z: 0 }, { x: 60, z: 0 }]]]),
    netEnds: new Map([['t:1', new Set(['s:1'])]]),
    circuitGoldIds: new Set(['t:1']),
    ringColors: new Map([['t:1', new THREE.Color(0xffaa00)]]),
    circuitMessagePool: null,
    circuitMessages: [],
  });

  drawCircuitMessages([{ lien: 't1|s:1', sens: 'envoi', p: 0.2 }], [{ thread: 't:1', invite: false }], 0.3);
  assert.equal(counts.bufGeo, 3);
  assert.equal(counts.basicMat, 3);
  assert.equal(counts.mesh, 3);
  assert.equal(graph.circuitMessages.length, 3);
  const poolMeshes = [...graph.circuitMessagePool.layers.map((l) => l.mesh)];

  for (let i = 1; i <= 5; i++) {
    drawCircuitMessages([{ lien: 't1|s:1', sens: 'envoi', p: 0.2 + i * 0.12 }], [{ thread: 't:1', invite: false }], 0.3 + i * 0.1);
    assert.equal(counts.bufGeo, 3);
    assert.equal(counts.basicMat, 3);
    assert.equal(counts.mesh, 3);
    assert.equal(graph.circuitMessages.length, 3);
    for (let k = 0; k < 3; k++) {
      assert.equal(graph.circuitMessages[k], poolMeshes[k]);
      assert.ok(poolMeshes[k].geometry.drawRange.count > 0);
    }
  }

  drawCircuitMessages([], [], 0);
  assert.equal(graph.circuitMessages.length, 0);
  for (const m of poolMeshes) {
    assert.equal(m.visible, false);
    assert.equal(m.geometry.drawRange.count, 0);
  }
  assert.equal(counts.bufGeo, 3);
  assert.equal(counts.basicMat, 3);

  const scene2 = new THREE.Group();
  graph.G = { scene: () => scene2 };
  drawCircuitMessages([{ lien: 't1|s:1', sens: 'envoi', p: 0.5 }], [], 0);
  assert.equal(poolMeshes[0].geometry.disposed, true);
  assert.equal(counts.bufGeo, 6);
  assert.equal(scene2.children.length, 3);
});

test('circuitTracks caches CSS token lookups per palette version', () => {
  const { THREE } = makeCountedThree();
  const prevTheme = env.doc.documentElement.dataset.theme;
  const prevPalette = env.doc.documentElement.dataset.palette;
  const realComputed = globalThis.getComputedStyle;
  let cssReads = 0;
  globalThis.getComputedStyle = (...args) => {
    cssReads += 1;
    return realComputed(...args);
  };
  try {
    env.doc.documentElement.dataset.theme = 'clair';
    env.doc.documentElement.dataset.palette = 'claude';
    env.setStyle({ '--scene-fond': '#f4f1ea', '--view-ground': '#f4f1ea', '--view-human': '#c88814' });
    forgetPalette();
    Object.assign(graph, {
      V: { THREE },
      nodes: new Map([
        ['t:1', { id: 't:1', x: 50, y: 0, z: 0 }],
        ['t:2', { id: 't:2', x: 150, y: 0, z: 0 }],
        ['s:1', { id: 's:1', x: 0, y: 0, z: 0, sess: { session_id: 1 } }],
        ['s:2', { id: 's:2', x: 100, y: 0, z: 0, sess: { session_id: 2 } }],
      ]),
      circuitBoard: new Map([
        ['t:1', { pad: null, spot: 0.5, tracks: [{ points: [{ x: 0, z: 0 }, { x: 100, z: 0 }], end: 's:1' }] }],
        ['t:2', { pad: null, spot: 0.5, tracks: [{ points: [{ x: 100, z: 0 }, { x: 200, z: 0 }], end: 's:2' }] }],
      ]),
      circuitGoldIds: new Set(['t:1', 't:2']),
      netRepos: new Map([['t:1', new Set(['r'])], ['t:2', new Set(['r'])]]),
      netEnds: new Map([['t:1', new Set(['s:1', 's:2'])], ['t:2', new Set(['s:1', 's:2'])]]),
      circuitHubs: new Map([['t:1', { x: 50, z: 0 }], ['t:2', { x: 150, z: 0 }]]),
      aviz: new Map(),
      repoTints: new Map(),
    });
    circuitTracks(graph, { THREE }, { forward: () => 0, said: () => 1 });
    const afterFirst = cssReads;
    circuitTracks(graph, { THREE }, { forward: () => 1, said: () => 1 });
    assert.equal(cssReads, afterFirst);
    forgetPalette();
    circuitTracks(graph, { THREE }, { forward: () => 0, said: () => 1 });
    assert.ok(cssReads > afterFirst);
  } finally {
    globalThis.getComputedStyle = realComputed;
    if (prevTheme === undefined) delete env.doc.documentElement.dataset.theme;
    else env.doc.documentElement.dataset.theme = prevTheme;
    if (prevPalette === undefined) delete env.doc.documentElement.dataset.palette;
    else env.doc.documentElement.dataset.palette = prevPalette;
    forgetPalette();
  }
});

test('followIslands caches host/dock rects and orgEl size across steady frames and invalidates on change', () => {
  env.mountNetworkDom();
  const view = env.doc.querySelector('#view-reseau');
  const host = env.doc.querySelector('#scene');
  const dock = env.doc.createElement('aside');
  dock.className = 'ov-sharing-dock';
  dock.id = 'ov-sharing-dock';
  dock.hidden = true;
  view.appendChild(dock);

  let hostRectCalls = 0, dockRectCalls = 0, orgWidthReads = 0;
  host.getBoundingClientRect = () => {
    hostRectCalls += 1;
    return { left: 0, top: 0, right: 1200, bottom: 800, width: 1200, height: 800 };
  };
  dock.getBoundingClientRect = () => {
    dockRectCalls += 1;
    return { left: 960, top: 60, right: 1180, bottom: 420, width: 220, height: 360 };
  };
  const orgEl = env.doc.createElement('div');
  orgEl.textContent = 'Acme Org';
  Object.defineProperty(orgEl, 'offsetWidth', { get: () => { orgWidthReads += 1; return 140; } });
  Object.defineProperty(orgEl, 'offsetHeight', { get: () => 22 });

  const cam = {
    matrixWorld: {},
    position: new BaseT.Vector3(0, 800, 800),
    getWorldDirection: (v) => v.set(0, 0, -1),
  };
  const mat = { opacity: 1 };
  const plaque = { position: new BaseT.Vector3(), scale: new BaseT.Vector3(1, 1, 1), center: new BaseT.Vector2(), material: mat, renderOrder: 10 };
  Object.assign(graph, {
    V: { THREE: BaseT },
    G: { camera: () => cam, scene: () => new BaseT.Group() },
    host,
    b2OrgEl: orgEl,
    g5: { b2: { orgR: 260, rOut: 240, quarters: [] } },
    iles: [{ il: { repo: 'alpha', x: 0, z: 0, R: 20, working: 1, n: 1, members: [], fade: 1 }, grp: { visible: true }, plaque, opacities: [[mat, 1]], w: 4, h: 1 }],
    nodes: new Map(),
    aviz: new Map(),
    hviz: new Map(),
    tviz: new Map(),
    b2Badges: [],
    zone: { t: performance.now() + 1e9, haut: 40, bas: 30 },
  });

  followIslands(cam, 400, 1200);
  followIslands(cam, 400, 1200);
  assert.equal(hostRectCalls, 0);
  assert.equal(dockRectCalls, 0);
  assert.equal(orgWidthReads, 1);

  dock.hidden = false;
  dock.dataset.open = 'false';
  followIslands(cam, 400, 1200);
  followIslands(cam, 400, 1200);
  followIslands(cam, 400, 1200);
  assert.equal(hostRectCalls, 1);
  assert.equal(dockRectCalls, 1);
  assert.equal(orgWidthReads, 1);

  dock.dataset.open = 'true';
  followIslands(cam, 400, 1200);
  assert.equal(hostRectCalls, 2);
  assert.equal(dockRectCalls, 2);

  orgEl.textContent = 'Acme Org Renamed';
  followIslands(cam, 400, 1200);
  assert.equal(orgWidthReads, 2);

  env.win.dispatchEvent({ type: 'resize' });
  followIslands(cam, 400, 1200);
  assert.equal(hostRectCalls, 3);
  assert.equal(dockRectCalls, 3);
  assert.equal(orgWidthReads, 3);
});

test('resolveCircuitNames reads stale non-hovered label sizes before mutating the hovered label', () => {
  const host = env.doc.querySelector('#scene');
  const camera = { fov: 18, position: new BaseT.Vector3(0, 800, 800), matrixWorldInverse: {}, projectionMatrix: {} };
  Object.assign(graph, {
    V: { THREE: BaseT },
    G: { camera: () => camera, scene: () => new BaseT.Group() },
    host,
    zone: { t: performance.now() + 1e9, haut: 40, bas: 30 },
    nodes: new Map(),
    aviz: new Map(),
    hviz: new Map(),
    tviz: new Map(),
    hlNode: null,
    nbrs: new Set(),
    sheetSession: null,
    circuitGoldIds: new Set(['t:a', 't:b']),
    circuitRinged: new Set(['t:a', 't:b']),
    circuitLife: { motions: new Map() },
    circuitLeft: {},
    circuitAsked: null,
    circuitChoseAt: 0,
    circuitNamesCache: null,
  });

  const events = [];
  const makeLabel = (key, text) => {
    const el = env.doc.createElement('div');
    el.textContent = text;
    Object.defineProperty(el, 'offsetWidth', { get: () => { events.push(`read:${key}`); return 90; } });
    Object.defineProperty(el, 'offsetHeight', { get: () => 18 });
    const origToggle = el.classList.toggle;
    el.classList.toggle = (cls, force) => {
      events.push(`write:${key}:${cls}`);
      return origToggle(cls, force);
    };
    graph.nodes.set(key, { id: key, x: 0, y: 0, z: 0 });
    return { key, el, nx: key === 't:a' ? 200 : 500, ny: 250, y: 250 };
  };

  const a = makeLabel('t:a', 'Alpha');
  const b = makeLabel('t:b', 'Beta');
  resolveCircuitNames([a, b], 800, 500, null, []);
  events.length = 0;

  a.el.textContent = 'Alpha updated';
  resolveCircuitNames([a, b], 800, 500, 't:b', []);
  assert.deepEqual(events, ['read:t:a', 'write:t:b:hovered', 'read:t:b']);
});

test('dressThread skips redundant material mutations when thread look is unchanged', () => {
  const { THREE } = makeCountedThree();
  Object.assign(graph, { V: { THREE }, labels: new Map() });
  let colorSets = 0;
  const makeColor = () => ({ set() { colorSets += 1; } });
  const v = {
    n: { id: 't:1', fil: { id: 1, state: 'open', messages: 4, recent: 1 }, __humanWrote: false },
    faces: { visible: false, material: { color: makeColor(), opacity: 1 } },
    edges: { isSprite: true, material: { color: makeColor(), opacity: 1 } },
    extras: [],
    anneauH: null,
    gleam: null,
    base: 4,
    dim: false,
    state: null,
    clos: null,
  };
  dressThread(v);
  assert.equal(colorSets, 2);

  dressThread(v);
  assert.equal(colorSets, 2);

  v.dim = true;
  dressThread(v);
  assert.equal(colorSets, 4);

  v.n.fil.state = 'closed';
  dressThread(v);
  assert.equal(colorSets, 6);

  forgetPalette();
  dressThread(v);
  assert.equal(colorSets, 8);
});

test('hasStandingSeat matches !wantsWholePlan fast-path across solo, empty, foreign and lent sessions', () => {
  const seated = new Map([['repo-a', { size: 40, at: { x: 0, z: 0 }, seats: new Map([['c1', { x: 0, z: 0, team: 'c1', tree: 'c1' }]]) }]]);
  const solo = {
    sessions: [{ id: 's:1', chain: 'c1', repo: 'repo-a', working: true, pct: 50, isMine: true }],
    threads: [],
    humans: [],
  };
  assert.equal(hasStandingSeat(solo, seated), true);
  assert.equal(wantsWholePlan(g5Model(solo, { seats: seated })), false);
  assert.equal(hasStandingSeat(solo, undefined), false);
  assert.equal(wantsWholePlan(g5Model(solo, {})), true);

  const foreignOnly = {
    sessions: [{ id: 's:2', chain: 'c1', repo: 'repo-a', working: true, pct: 50, isMine: false }],
    threads: [],
    humans: [],
    sharing: { teams: [{ id: 1, name: 'T' }], organization: null },
  };
  assert.equal(hasStandingSeat(foreignOnly, seated), false);
  assert.equal(wantsWholePlan(g5Model(foreignOnly, { seats: seated })), true);
});
