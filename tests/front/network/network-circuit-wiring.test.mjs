import test from 'node:test';
import assert from 'node:assert/strict';

import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const env = installFakeDom();
env.mountNetworkDom();
localStorage.setItem('odea_circuit_new', '1');
localStorage.setItem('odea-network-rendering', 'circuit');

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
await load('network/network.ts');
const { setCurrent } = await load('shell/state.ts');
const { graph } = await load('network/network-graph.ts');
const { stepCircuitCamera } = await load('network/network-circuit-camera.ts');
const { resolveCircuitNames } = await load('network/network-circuit-names.ts');
const { CITY, CIRCUIT } = await load('network/network-render-views.ts');
const { buildGeometries } = await load('network/network-geometries.ts');
const { forgetPalette } = await load('network/network-palette.ts');
const { PALETTES } = await load('shell/theme-pure.ts');
const { activateNode, cityHover, onNodeHover } = await load('network/network-pointer.ts');
const { followIslands } = await load('network/network-follow.ts');
const { readZoom } = await load('network/network-city-heads.ts');
const { PLATE_MIN_PX } = await load('network/network-g5-facts.ts');
const { plateUnder } = await load('network/network-repo-colors.ts');
const { threadTag } = await load('network/network-names.ts');

const V = createFakeVendor3D();
const T = V.THREE || V;

function scene() {
  env.mountNetworkDom();
  const flights = [];
  const controls = { enabled: true, enableRotate: true, enableZoom: true, enablePan: true, target: new T.Vector3(0, 0, 0) };
  const camera = { fov: 18, position: new T.Vector3(0, 800, 800), matrixWorldInverse: {}, projectionMatrix: {}, lookAt() {}, updateMatrixWorld() {} };
  const host = env.doc.querySelector('#scene');
  host.getBoundingClientRect = () => ({ left: 0, top: 0, right: 800, bottom: 500, width: 800, height: 500 });
  Object.assign(graph, {
    V: { THREE: T }, host, zone: undefined, hlNode: null, circuitChoice: null, hoverNode: null, links: new Map(), hviz: new Map(), tviz: new Map(), labels: new Map(), circuitCamera: null, nbrs: new Set(), aviz: new Map(), netEnds: new Map(), nodes: new Map(),
    G: { camera: () => camera, controls: () => controls, cameraPosition: (at, to, ms) => flights.push({ at, to, ms }) },
  });
  return { flights, controls, host };
}

const session = { id: 's:one', sess: { session_id: 1 }, x: 120, y: 90, z: 40 };

test('the camera of the Circuit stays enabled, flies to a choice and halts at a gesture', () => {
  const { flights, controls, host } = scene();
  stepCircuitCamera(16);
  assert.deepEqual([controls.enabled, controls.enableRotate, controls.enableZoom, controls.enablePan], [true, false, false, false]);
  activateNode(session, false, null);
  stepCircuitCamera(16);
  assert.equal(flights.length, 1);
  assert.equal(flights[0].to.z, 40);
  assert.ok(flights[0].ms > 0);
  for (const [type, ev] of [['pointerdown', { pointerId: 1, clientX: 5, clientY: 5 }], ['wheel', { deltaY: -100, deltaMode: 0, clientX: 400, clientY: 250, preventDefault() {} }]]) {
    const before = flights.length;
    if (type === 'wheel') graph.circuitCamera.x = ev.clientX, graph.circuitCamera.y = ev.clientY, graph.circuitCamera.left = 0.1, graph.circuitCamera.pivot = { x: 0, y: 0, z: 0 };
    host.dispatchEvent(Object.assign({ type }, ev));
    assert.equal(flights.length, before + 1, type);
    assert.equal(flights.at(-1).ms, 0, type);
  }
});

test('a hover moves nothing, and leaves the choice alone', () => {
  const { flights } = scene();
  stepCircuitCamera(16);
  onNodeHover(session);
  stepCircuitCamera(16);
  assert.equal(flights.length, 0);
  onNodeHover(null);
  activateNode(session, false, null);
  stepCircuitCamera(16);
  for (const over of [{ ...session, id: 's:two' }, null]) {
    onNodeHover(over);
    stepCircuitCamera(16);
    assert.equal(graph.circuitChoice, session);
    assert.equal(graph.hlNode, session);
  }
  assert.equal(flights.length, 1);
});

test('Escape closes the open sheet first, and releases the choice next', () => {
  scene();
  setCurrent('reseau');
  stepCircuitCamera(16);
  const drawer = env.doc.querySelector('#ov-drawer');
  const escape = () => {
    const ev = { type: 'keydown', key: 'Escape', defaultPrevented: false, preventDefault() { this.defaultPrevented = true; } };
    env.doc.dispatchEvent(ev);
  };
  activateNode(session, false, null);
  drawer.hidden = false;
  escape();
  assert.equal(drawer.hidden, true);
  assert.equal(graph.circuitChoice, session);
  escape();
  assert.equal(graph.circuitChoice, session);
  escape();
  assert.equal(graph.circuitChoice, null);
  assert.equal(graph.hlNode, null);
});

test('a thread without a ring is not named, and the name of the human leaves with the globe', () => {
  scene();
  const named = (key, node, extra = {}) => {
    const el = env.doc.createElement('div');
    graph.nodes.set(key, { id: key, ...node });
    resolveCircuitNames([{ key, el, nx: 400, ny: 250, y: 250, ...extra }], 800, 500, key, []);
    return el.style.opacity !== '0';
  };
  graph.circuitRinged = new Set(['t:ringed']);
  graph.cityRings = new Map();
  assert.equal(named('t:ringed', { x: 0, y: 0, z: 0 }), true);
  assert.equal(named('t:bare', { x: 0, y: 0, z: 0 }), false);
  assert.equal(named('h:me', { x: 0.2, y: 0.1, z: 0.5 }, { hum: true }), true);
  assert.equal(named('h:me', { x: 3, y: 0, z: 0.5 }, { hum: true }), false);
});

test('no name is written on the ground of the human', () => {
  scene();
  const label = (key, extra) => {
    graph.nodes.set(key, { id: key, x: 0, y: 0, z: 0 });
    return { key, el: env.doc.createElement('div'), nx: 400, ny: 250, y: 250, ...extra };
  };
  graph.circuitRinged = new Set(['t:ringed']);
  graph.cityRings = new Map();
  const thread = label('t:ringed', { ny: 300, y: 300 });
  resolveCircuitNames([thread], 800, 500, null, []);
  assert.notEqual(thread.el.style.opacity, '0', 'alone, the thread is named');
  const human = label('h:me', { hum: true, y: 210 });
  resolveCircuitNames([thread, human], 800, 500, null, []);
  assert.equal(thread.el.style.opacity, '0', 'the name of the thread leaves the human alone');
});

test('the human of a Circuit is the orb and ring of City', () => {
  assert.equal(CIRCUIT.humain, CITY.humain);
});

test('the human marker records its depth across all six palettes, including guests, teammates and dimmed state', () => {
  scene();
  buildGeometries(graph.V);
  const prevPalette = env.doc.documentElement.dataset.palette;
  try {
    for (const palette of PALETTES) {
      env.doc.documentElement.dataset.palette = palette;
      forgetPalette();
      for (const node of [
        { id: 'h:me', humain: { handle: 'me' } },
        { id: 'h:guest', humain: { handle: 'g', active: true }, invite: true },
        { id: 'h:peer', humain: { handle: 'p' }, teammate: true },
      ]) {
        const built = CIRCUIT.humain(node, 11);
        const depthWriters = built.grp.children.filter((c) => c.material?.depthWrite === true);
        assert.ok(depthWriters.length > 0, `${palette} ${node.id}: at least one child must write depth`);
        if (palette !== 'editorial') {
          const mask = depthWriters.find((c) => c.isSprite);
          assert.ok(mask, `${palette} ${node.id}: depth writer is a sprite mask`);
          assert.equal(mask.material.colorWrite, false);
          assert.ok(mask.material.alphaTest > 0);
          assert.ok(mask.renderOrder > 0 && mask.renderOrder < 1);
          const v = { n: node, ...built, base: 11, dim: true, pbr: !!built.pbr };
          CIRCUIT.peindreHumain(v);
          assert.equal(mask.material.opacity, 1);
        }
      }
    }
  } finally {
    if (prevPalette === undefined) delete env.doc.documentElement.dataset.palette;
    else env.doc.documentElement.dataset.palette = prevPalette;
    forgetPalette();
  }
});

function rgbThree() {
  const hex = (s) => [1, 3, 5].map((i) => parseInt(s.slice(i, i + 2), 16));
  class Rgb {
    constructor(v) {
      const h = typeof v === 'number' ? [(v >> 16) & 255, (v >> 8) & 255, v & 255]
        : typeof v === 'string' && /^#[0-9a-f]{6}$/i.test(v) ? hex(v) : [0, 0, 0];
      [this.r, this.g, this.b] = h;
    }
    clone() { const c = new Rgb(0); c.r = this.r; c.g = this.g; c.b = this.b; return c; }
    multiplyScalar(s) { this.r *= s; this.g *= s; this.b *= s; return this; }
    lerp(o, t) { this.r += (o.r - this.r) * t; this.g += (o.g - this.g) * t; this.b += (o.b - this.b) * t; return this; }
    getHexString() { return [this.r, this.g, this.b].map((c) => Math.max(0, Math.min(255, Math.round(c))).toString(16).padStart(2, '0')).join(''); }
  }
  class StdMat extends T.MeshStandardMaterial {
    constructor(opts = {}) { super(opts); this.color = opts.color instanceof Rgb ? opts.color : new Rgb(opts.color); }
  }
  return { THREE: { ...T, Color: Rgb, MeshStandardMaterial: StdMat } };
}

test('a gold track of the human lightens when its thread is set forward by a hover, and not at rest', async () => {
  const { circuitTracks } = await load('network/network-circuit-tracks.ts');
  const V = rgbThree();
  const tracks = (way, said) => {
    scene();
    const points = [{ x: 0, z: 0 }, { x: 60, z: 0 }, { x: 120, z: 0 }, { x: 180, z: 0 }];
    graph.nodes.set('h:me', { id: 'h:me', x: 0, y: 0, z: 0 });
    graph.cityBoard = new Map([['h:me', { pad: true, spot: 0.5, tracks: [{ points, end: 'e:1' }] }]]);
    graph.cityGoldIds = new Set(['h:me']);
    graph.netRepos = new Map(); graph.netEnds = new Map([['h:me', new Set(['e:1'])]]);
    graph.cityHubs = new Map(); graph.aviz = new Map(); graph.repoTints = new Map();
    const meshes = circuitTracks(graph, V, { forward: () => way, said: () => said });
    return meshes.filter((m) => m.material instanceof T.MeshStandardMaterial).map((m) => m.material.color.getHexString());
  };
  const [rest] = tracks(0, 0);
  const [hovered] = tracks(1, 0);
  const lum = (h) => [0, 2, 4].reduce((s, i) => s + parseInt(h.slice(i, i + 2), 16), 0);
  assert.ok(lum(hovered) > lum(rest), `hovered ${hovered} is lighter than ${rest}`);
});

test('ring holes read paletteScene().fond rather than --view-ground', async () => {
  const { circuitTracks } = await load('network/network-circuit-tracks.ts');
  const { forgetPalette } = await load('network/network-palette.ts');
  env.doc.documentElement.dataset.theme = 'clair';
  env.doc.documentElement.dataset.palette = 'editorial';
  env.setStyle({ '--scene-fond': '#f4f1ea', '--view-ground': '#000000', '--view-human': '#c88814' });
  forgetPalette();
  scene();
  const V = rgbThree();
  const points = [{ x: 0, z: 0 }, { x: 100, z: 0 }];
  graph.nodes.set('t:1', { id: 't:1', x: 50, y: 0, z: 0 });
  graph.nodes.set('s:1', { id: 's:1', x: 0, y: 0, z: 0 });
  graph.nodes.set('s:2', { id: 's:2', x: 100, y: 0, z: 0 });
  graph.cityBoard = new Map([['t:1', { pad: null, spot: 0.5, tracks: [{ points, end: 's:1' }] }]]);
  graph.cityGoldIds = new Set(['t:1']);
  graph.netRepos = new Map([['t:1', new Set(['r'])]]);
  graph.netEnds = new Map([['t:1', new Set(['s:1', 's:2'])]]);
  graph.cityHubs = new Map([['t:1', { x: 50, z: 0 }]]);
  graph.aviz = new Map(); graph.repoTints = new Map();
  const meshes = circuitTracks(graph, V, { forward: () => 0, said: () => 0 });
  const hole = meshes.find((m) => Math.floor(m.renderOrder) === 2);
  assert.equal(hole.material.uniforms.uC.value.getHexString(), 'f4f1ea');
  env.doc.documentElement.dataset.theme = 'sombre';
  env.doc.documentElement.dataset.palette = 'editorial';
  forgetPalette();
});

test('3D chamfered PBR meshes use MeshStandardMaterial with normals and opaque hover masks', async () => {
  const { circuitTracks } = await load('network/network-circuit-tracks.ts');
  const { MeshStandardMaterial } = T;
  scene();
  const points = [{ x: 0, z: 0 }, { x: 100, z: 0 }];
  graph.nodes.set('t:1', { id: 't:1', x: 50, y: 0, z: 0 });
  graph.nodes.set('s:1', { id: 's:1', x: 0, y: 0, z: 0, sess: { session_id: 1 } });
  graph.nodes.set('s:2', { id: 's:2', x: 100, y: 0, z: 0, sess: { session_id: 2 } });
  graph.nodes.set('h:me', { id: 'h:me', x: 0, y: 0, z: 0 });
  graph.cityBoard = new Map([['t:1', { pad: null, spot: 0.5, tracks: [{ points, end: 's:1' }] }]]);
  graph.cityGoldIds = new Set(['t:1']);
  graph.netRepos = new Map([['t:1', new Set(['r'])]]);
  graph.netEnds = new Map([['t:1', new Set(['s:1', 's:2'])]]);
  graph.cityHubs = new Map([['t:1', { x: 50, z: 0 }]]);
  graph.aviz = new Map(); graph.repoTints = new Map();
  const meshes = circuitTracks(graph, V, { forward: () => 0, said: () => 8 });
  const trackMesh = meshes.find((m) => m.renderOrder >= 1 && m.renderOrder < 1.1);
  const padMask = meshes.find((m) => Math.round(m.renderOrder * 10) === 12);
  const padMesh = meshes.find((m) => Math.round(m.renderOrder * 10) === 13);
  const footMask = meshes.find((m) => Math.round(m.renderOrder * 10) === 14);
  const footMesh = meshes.find((m) => Math.round(m.renderOrder * 10) === 16);
  const ringMesh = meshes.find((m) => Math.floor(m.renderOrder) === 3);
  for (const m of [trackMesh, padMesh, footMesh, ringMesh]) {
    assert.ok(m, 'metallic PBR mesh exists');
    assert.ok(m.material instanceof MeshStandardMaterial, 'uses MeshStandardMaterial PBR');
    assert.ok(m.material.metalness >= 0.8, `metalness ${m.material.metalness} >= 0.8`);
    assert.ok(m.material.roughness <= 0.16, `gold/silver track roughness ${m.material.roughness} <= 0.16`);
    assert.ok(m.material.envMapIntensity > 1.35, `gold/silver track envMapIntensity ${m.material.envMapIntensity} > 1.35`);
    assert.equal(m.material.customProgramCacheKey(), 'circuit-pbr-track');
    assert.equal(typeof m.material.onBeforeCompile, 'function');
    assert.ok(m.geometry.attributes.normal, '3D normal attribute bound');
    assert.equal(m.geometry.attributes.normal.itemSize, 3);
  }
  assert.ok(padMask && footMask, 'paper masks emitted beneath tower pads and human base');
  assert.equal(padMask.material.opacity, 1, 'tower pad mask stays opaque');
  const dimMeshes = circuitTracks(graph, V, { forward: () => -1, said: () => 0 });
  const dimPadMask = dimMeshes.find((m) => Math.round(m.renderOrder * 10) === 12);
  assert.equal(dimPadMask.material.opacity, 1, 'tower pad mask remains opaque when dimmed on hover');
  const pos = ringMesh.geometry.attributes.position.array;
  const radii = [];
  for (let i = 0; i < pos.length; i += 3) radii.push(Math.hypot(pos[i] - 50, pos[i + 2]));
  assert.equal(pos.length, 48 * 4 * 6 * 3, '48-piece 3D chamfered via ring');
  assert.ok(Math.abs(Math.max(...radii) - 4.8) < 1e-4, `ring out ${Math.max(...radii)}`);
  assert.ok(Math.abs(Math.min(...radii) - 2.9) < 1e-4, `ring in ${Math.min(...radii)}`);
  const padPos = padMesh.geometry.attributes.position.array;
  const padRadii = [];
  for (let i = 0; i < padPos.length; i += 3) padRadii.push(Math.hypot(padPos[i], padPos[i + 2]));
  assert.ok(Math.abs(Math.min(...padRadii) - 3.0) < 1e-4, `tower pad in ${Math.min(...padRadii)}`);
  assert.ok(padRadii.some((r) => Math.abs(r - 5.8) < 1e-4), 'tower pad out 5.8');
});

test('threadClearancePx keeps overview offset and clears zoomed via radius', async () => {
  const { threadClearancePx } = await load('network/network-circuit-names-pure.ts');
  const tan = Math.tan(9 * Math.PI / 180);
  assert.equal(threadClearancePx(4.8, 2400, tan, 900, 13, 6), 13);
  const zoomed = threadClearancePx(4.8, 300, tan, 900, 13, 6);
  assert.ok(zoomed > 48 && zoomed < 56, `zoomed clearance ${zoomed}`);
});

test('Circuit teammates and guests pass anti-collision and offline teammates hide under 600 px', () => {
  scene();
  const label = (key, extra = {}) => {
    const el = env.doc.createElement('div');
    el.textContent = key;
    Object.defineProperty(el, 'offsetWidth', { get: () => 90 });
    Object.defineProperty(el, 'offsetHeight', { get: () => 18 });
    graph.nodes.set(key, { id: key, x: 0, y: 0, z: 0, ...extra });
    return { key, el, nx: 200, ny: 250, y: 250, hum: true };
  };
  const me = label('h:me', { invite: false, teammate: false });
  const peerOn = label('h:peer-on', { teammate: true, presence: { state: 'online', online: true } });
  const peerOff = label('h:peer-off', { teammate: true, presence: { state: 'offline', last_seen_at: '2026-01-01T00:00:00Z' } });
  const guest = label('h:guest', { invite: true });
  graph.circuitAsked = null;
  resolveCircuitNames([me, peerOn, peerOff, guest], 390, 700, null, []);
  assert.equal(me.el.dataset.circuit, 'me');
  assert.notEqual(me.el.style.opacity, '0');
  assert.equal(peerOff.el.style.opacity, '0', 'offline teammate hidden below 600 px');
  assert.equal(peerOn.el.style.opacity, '0', 'online teammate overlapping me yields via anti-collision');
  assert.equal(guest.el.style.opacity, '0', 'guest overlapping me yields via anti-collision');

  peerOn.nx = 320; peerOn.ny = 120; peerOn.y = 120;
  graph.circuitAsked = null;
  resolveCircuitNames([me, peerOn, peerOff], 390, 700, null, []);
  assert.notEqual(peerOn.el.style.opacity, '0', 'non-overlapping online teammate is shown');
  assert.equal(peerOff.el.style.opacity, '0', 'offline teammate stays hidden below 600 px');

  resolveCircuitNames([me, peerOn, peerOff], 390, 700, 'h:peer-off', []);
  assert.notEqual(peerOff.el.style.opacity, '0', 'hovered offline teammate is shown even below 600 px');
});

test('cold tower icon badges use STILL_SIGN opacity like hibernated towers', () => {
  scene();
  const coldNode = { id: 's:cold', x: 0, y: 80, z: 0, sess: { session_id: 1, agent_type: 'claude', state: 'idle' }, __width: 0.35 };
  const warmNode = { id: 's:warm', x: 100, y: 80, z: 0, sess: { session_id: 2, agent_type: 'claude', state: 'idle' }, __width: 0.35 };
  graph.nodes.set('s:cold', coldNode);
  graph.nodes.set('s:warm', warmNode);
  graph.aviz.set('s:cold', { n: coldNode, grp: new T.Group(), dim: false });
  graph.aviz.set('s:warm', { n: warmNode, grp: new T.Group(), dim: false });
  graph.circuitLife = { motions: new Map([['s:cold', { sign: 'cold' }], ['s:warm', { sign: 'warm' }]]) };
  const pending = [
    { key: 's:cold', el: env.doc.createElement('div'), nx: 200, ny: 200 },
    { key: 's:warm', el: env.doc.createElement('div'), nx: 400, ny: 200 },
  ];
  resolveCircuitNames(pending, 1200, 800, null, []);
  assert.equal(graph.aviz.get('s:cold').circuitSign.material.opacity, 0.72);
  assert.equal(graph.aviz.get('s:warm').circuitSign.material.opacity, 1);
  graph.circuitLife = undefined;
});

test('two fingers slide what is looked at, as they zoom', () => {
  const { controls, host } = scene();
  stepCircuitCamera(16);
  host.setPointerCapture = () => {};
  host.clientHeight = 500;
  const finger = (type, pointerId, clientX, clientY) => host.dispatchEvent({ type, pointerId, clientX, clientY, shiftKey: false, buttons: 1 });
  finger('pointerdown', 1, 300, 250);
  finger('pointerdown', 2, 500, 250);
  finger('pointermove', 1, 300, 300);
  finger('pointermove', 2, 500, 300);
  assert.ok(Math.hypot(controls.target.x, controls.target.z) > 1);
});

test('a phone keeps the scene, except in the former City', async () => {
  const { sceneHidden } = await load('network/network-bundle.ts');
  const { selectRendered } = await load('network/network-renders.ts');
  env.setMedia((q) => q === '(max-width: 899px)');
  assert.equal(sceneHidden(), false);
  selectRendered('city');
  assert.equal(sceneHidden(), true);
  selectRendered('circuit');
});

test('names are chosen at a pace, and a label is measured when what it says changes', () => {
  scene();
  let reads = 0;
  const label = (key, text) => {
    const el = env.doc.createElement('div');
    el.textContent = text;
    Object.defineProperty(el, 'offsetWidth', { get: () => { reads += 1; return 100; } });
    graph.nodes.set(key, { id: key, x: 0, y: 0, z: 0 });
    return el;
  };
  graph.circuitRinged = new Set(['t:a', 't:b']);
  graph.circuitAsked = null;
  const pending = [{ key: 't:a', el: label('t:a', 'a'), nx: 100, ny: 250 }, { key: 't:b', el: label('t:b', 'b'), nx: 400, ny: 250 }];
  const run = () => resolveCircuitNames(pending, 800, 500, null, []);
  graph.cityGoldIds = new Set(['t:a', 't:b']);
  run();
  run();
  const settled = reads;
  pending[1].nx = 100;
  run();
  assert.equal(reads, settled);
  assert.deepEqual(pending.map((p) => p.el.style.opacity), ['', '']);
});

test('a tower takes no more corners than its lobes need, so that 189 of them stay light', async () => {
  const { outlineOf, CIRCUIT_LEVELS } = await load('network/network-circuit-towers.ts');
  for (const level of CIRCUIT_LEVELS) assert.equal(outlineOf(level).length, 72, level);
});

test('theHuman finds the human in nodes before hviz populates, and initial Circuit update places human on ground and frames at once', async () => {
  const { theHuman } = await load('network/network-city-rings.ts');
  const { updateGraph } = await load('network/network-update.ts');
  const { buildGeometries } = await load('network/network-geometries.ts');
  const { CIRCUIT_HUMAN } = await load('network/network-circuit-tracks-pure.ts');
  const { vendor, graphApi, state } = createFakeVendor3D();
  const host = env.doc.querySelector('#scene');
  Object.assign(graph, {
    ok: true, V: vendor, G: graphApi, host,
    nodes: new Map(), links: new Map(), aviz: new Map(), hviz: new Map(), tviz: new Map(),
    labels: new Map(), labelLayer: env.doc.createElement('div'),
    byCode: new Map(), byHum: new Map(), nouveaux: new Set(), epingles: new Set(), mobiles: new Set(),
    lkeysConnus: new Set(), framed: false, userMoved: false, dragging: false,
    g5Memory: null, seats: undefined, pastSeats: undefined, cityRings: undefined, tidy: undefined,
    contextMode: undefined, periodH: undefined, shownLayers: undefined,
  });
  buildGeometries(vendor);
  graph.nodes.set('h:guest', { id: 'h:guest', humain: { handle: 'g' }, invite: true, teammate: false });
  graph.nodes.set('h:peer', { id: 'h:peer', humain: { handle: 'p' }, invite: false, teammate: true });
  graph.nodes.set('h:me', { id: 'h:me', humain: { handle: 'me' }, invite: false, teammate: false });
  assert.equal(theHuman()?.id, 'h:me');

  graph.nodes.clear();
  state.cameraCalls.length = 0;
  updateGraph({
    window: {
      hours: 24,
      buckets: 12,
      bucket_min: 120,
      sessions: [
        { session_id: 1, code: 's1', agent_handle: 'claude@h', repo: 'alpha', state: 'working', messages: 4, recent: 2 },
        { session_id: 2, code: 's2', agent_handle: 'gemini@h', repo: 'beta', state: 'idle', messages: 3, recent: 0 },
      ],
      threads: [
        { id: 10, subject: 'Shared', state: 'open', messages: 5, recent: 2, sessions: [{ code: 's1', messages: 2 }, { code: 's2', messages: 2 }], humans: [{ handle: 'me@h', messages: 1 }] },
      ],
      humans: [{ handle: 'me@h', name: 'Me', display_name: 'Me', messages: 1, threads: [{ thread_id: 10, messages: 1 }] }],
      guests: [],
    },
  });
  try {
    assert.equal(graph.hviz.size, 0, 'hviz is still empty synchronously after graphData');
    const me = graph.nodes.get('h:me@h');
    assert.equal(me?.y, CIRCUIT_HUMAN, 'human stands on the Circuit ground on first layout');
    assert.equal(graph.cityGoldIds?.has('t:10'), true, 'human thread stays on ground tracks');
    assert.equal(graph.cityRings?.size || 0, 0, 'no hanging gold rings created');
    assert.equal(graph.framed, true, 'initial G5 update frames immediately');
    assert.equal(graph.cadrageProvisoire, true, 'refines once labels and envelopes measure');
    assert.ok(graph.framedDistance > 0 && state.camera.position.z !== 480, 'camera snapped immediately to framed overview');
    assert.equal(state.cameraCalls.length, 0, 'snaps directly without waiting for fitT or tween');
  } finally {
    clearTimeout(graph.fitT);
    clearTimeout(graph.g5T);
    clearTimeout(graph.decayT);
    clearTimeout(graph.fondT);
  }
});

test('liveCircuit completes opening after 2.7s on slow frames and measures reach from theHuman before hviz populates', async () => {
  const { liveCircuit } = await load('network/network-circuit-life.ts');
  scene();
  graph.circuitLife = undefined;
  graph.nodes.set('h:me', { id: 'h:me', x: 200, y: 19, z: 0, invite: false, teammate: false });
  const columns = [
    { v: { n: { id: 's:near', x: 200, y: 0, z: 0, sess: { session_id: 1, agent_type: 'claude', state: 'idle' }, __lit: false }, grp: { position: { y: 0 } }, dim: false }, shaft: { w: 1, x: 200, z: 0 } },
    { v: { n: { id: 's:far', x: 250, y: 0, z: 0, sess: { session_id: 2, agent_type: 'claude', state: 'idle' }, __lit: false }, grp: { position: { y: 0 } }, dim: false }, shaft: { w: 1, x: 250, z: 0 } },
  ];
  const realNow = performance.now;
  let clock = 1000;
  performance.now = () => clock;
  const draw = () => liveCircuit(graph, columns, { then: null, still: false, light: false, V: { THREE: T }, unborn: new Set(), colorOf: () => new T.Color() });
  try {
    draw();
    clock += 600;
    draw();
    assert.ok(Math.abs(graph.circuitLife.reach - (0.6 / 1.9) * 50) < 1e-6, `reach uses theHuman at x=200 and full 0.6s dt (got ${graph.circuitLife.reach})`);
    for (let i = 0; i < 4; i++) { clock += 600; draw(); }
    assert.equal(graph.circuitLife.opening, null, 'opening ends after 3.0s (> 2.7s) across five 0.6s frames');
    assert.equal(graph.circuitLife.reach, 1e5, 'full scene is revealed once opening ends');
  } finally {
    performance.now = realNow;
    graph.circuitLife = undefined;
  }
});

test('wide Circuit view keeps the full banner of armed wakeups, with their date or time and subject, whatever the number of projects', async () => {
  scene();
  const makeLabel = (key, text) => {
    const el = env.doc.createElement('div');
    el.className = 'glabel entree';
    el.textContent = text;
    Object.defineProperty(el, 'offsetWidth', { get: () => 140 });
    Object.defineProperty(el, 'offsetHeight', { get: () => 20 });
    return el;
  };
  const cam = graph.G.camera();
  cam.position.set(0, 1600, 1600);
  graph.framedDistance = Math.hypot(1600, 1600);
  readZoom();

  const worker = { id: 's:work', x: -100, y: 80, z: 0, __lit: true, __width: 0.4, sess: { session_id: 1, code: 'w1', agent_type: 'claude', state: 'working' } };
  const wake = { id: 't:wake', x: 0, y: 0, z: 0, fil: { id: 10, subject: 'Daily check', state: 'open', next_wakeup: { at: '2026-12-27T09:00:00Z' } } };
  const wakeAway = { id: 't:wake2', x: 100, y: 0, z: 0, fil: { id: 11, subject: 'Nightly', state: 'open', next_wakeup: { at: '2026-12-27T21:00:00Z' } } };
  graph.nodes.set(worker.id, worker);
  graph.nodes.set(wake.id, wake);
  graph.nodes.set(wakeAway.id, wakeAway);
  graph.aviz.set(worker.id, { n: worker, grp: new T.Group(), dim: false });
  graph.cityGoldIds = new Set([wake.id, wakeAway.id]);
  graph.circuitRinged = new Set([wake.id, wakeAway.id]);
  graph.cityRings = new Map();
  graph.iles = Array.from({ length: 10 }, (_, i) => ({ il: { repo: `r${i}`, working: i === 0 ? 1 : 0, n: 1 }, grp: { visible: true } }));

  const wEl = makeLabel(worker.id, 'worker-1');
  const kEl = makeLabel(wake.id, '');
  threadTag(kEl, wake.fil);
  const k2El = makeLabel(wakeAway.id, '');
  threadTag(k2El, wakeAway.fil);
  const pending = [
    { key: worker.id, el: wEl, nx: 400, ny: 250 },
    { key: wake.id, el: kEl, nx: 400, ny: 230 },
    { key: wakeAway.id, el: k2El, nx: 600, ny: 250 },
  ];
  const origProject = T.Vector3.prototype.project;
  T.Vector3.prototype.project = function () {
    this.x = (this.x === 100 ? 0.5 : this.x === -100 ? -0.5 : 0);
    this.y = 0.05;
    this.z = 0.5;
    return this;
  };
  try {
    for (const visibleProjects of [10, 4]) {
      graph.visibleProjects = visibleProjects;
      graph.circuitAsked = null;
      resolveCircuitNames(pending, 800, 500, null, []);
      assert.equal(wEl.style.opacity, '', 'working session keeps its label');
      assert.equal(kEl.style.opacity, '', `wakeup banner renders with ${visibleProjects} projects`);
      assert.equal(k2El.style.opacity, '', `wakeup banner renders with ${visibleProjects} projects`);
      assert.equal(k2El.classList.contains('compact'), false, 'no compact marker');
      assert.ok(k2El.querySelector('.gl-wakeup'), 'the wake-up date or time is shown');
      assert.match(k2El.textContent, /Nightly/, 'the subject is shown after the wake-up');
    }
  } finally {
    T.Vector3.prototype.project = origProject;
    graph.framedDistance = undefined;
    graph.visibleProjects = undefined;
    graph.iles = [];
    readZoom();
  }
});

test('wide Circuit view compacts dormant project plates without PLATE_MIN_PX or platesLift wall and restores on hover or zoom', () => {
  scene();
  const cam = graph.G.camera();
  cam.getWorldDirection = (v) => v.set(0, 0, -1);
  cam.position.set(0, 1600, 1600);
  graph.framedDistance = Math.hypot(1600, 1600);
  readZoom();
  const makeIsland = (repo, x, z, working, n, members = []) => {
    const mat = { opacity: 1 };
    const plaque = { position: new T.Vector3(), scale: new T.Vector3(1, 1, 1), center: new T.Vector2(), material: mat, renderOrder: 10 };
    return { il: { repo, x, z, R: 20, working, n, members, fade: 1 }, grp: { visible: true }, plaque, opacities: [[mat, 1]], w: 4, h: 0.01 };
  };
  const activeA = makeIsland('active-a', -200, 0, 1, 2);
  const activeB = makeIsland('active-b', -198, 0, 1, 2);
  const dormant = Array.from({ length: 8 }, (_, i) => makeIsland(`dormant-${i}`, 200 + i * 0.5, 0, 0, 1, [`s:d${i}`]));
  for (let i = 0; i < 8; i++) graph.nodes.set(`s:d${i}`, { id: `s:d${i}`, sess: { session_id: 100 + i, repo: `dormant-${i}`, recent: 0, state: 'hibernated' } });
  graph.iles = [activeA, activeB, ...dormant];
  try {
    followIslands(cam, 250, 1200);
    assert.equal(Math.round(activeA.plaque.scale.y * 250), PLATE_MIN_PX);
    assert.ok(activeA.plaque.center.y !== 0 || activeB.plaque.center.y !== 0, 'overlapping active plates still lift');
    for (const d of dormant) {
      assert.ok(Math.round(d.plaque.scale.y * 250) < PLATE_MIN_PX, `${d.il.repo} avoids PLATE_MIN_PX upscaling`);
      assert.equal(d.plaque.center.y, 0, `${d.il.repo} skips platesLift stack`);
      assert.ok(d.plaque.material.opacity < 0.7, `${d.il.repo} is subdued`);
      assert.ok(d.onScreen, `${d.il.repo} keeps clickable screen bounds`);
    }
    const rect0 = dormant[0].onScreen;
    const cx = (rect0.g + rect0.d) / 2, cy = (rect0.h2 + rect0.b) / 2;
    assert.equal(plateUnder(cx, cy), 'dormant-0');
    cityHover(cx, cy);
    followIslands(cam, 250, 1200);
    assert.equal(Math.round(dormant[0].plaque.scale.y * 250), PLATE_MIN_PX, 'hovering dormant plate expands to full PLATE_MIN_PX');
    assert.equal(dormant[0].plaque.material.opacity, 1, 'hovering dormant plate restores full opacity');

    cityHover(null, null);
    cam.position.set(0, 600, 600);
    readZoom();
    followIslands(cam, 250, 1200);
    assert.equal(Math.round(dormant[1].plaque.scale.y * 250), PLATE_MIN_PX, 'zooming in restores full dormant plate');
    assert.equal(dormant[1].plaque.material.opacity, 1);

    cam.position.set(0, 1600, 1600);
    readZoom();
    graph.iles = [activeA, dormant[0], dormant[1], dormant[2]];
    followIslands(cam, 250, 1200);
    assert.equal(Math.round(dormant[0].plaque.scale.y * 250), PLATE_MIN_PX, 'small account keeps PLATE_MIN_PX on dormant plates');
    assert.equal(dormant[0].plaque.material.opacity, 1);
  } finally {
    cityHover(null, null);
    graph.framedDistance = undefined;
    graph.iles = [];
    readZoom();
  }
});

test('liveCircuit keeps cumulative-only sessions bounded and marks their tower state distinctly from fill and absent readings', async () => {
  const { liveCircuit } = await load('network/network-circuit-life.ts');
  const { BLOCK_HEIGHT, CUMULATIVE_HEIGHT } = await load('network/network-circuit-size-pure.ts');
  const { circuitTowers, moveCircuitTowers } = await load('network/network-circuit-towers.ts');
  scene();
  graph.circuitLife = undefined;
  const makeCol = (id, x, sess) => ({
    v: { n: { id, x, y: 0, z: 0, sess, __lit: true }, grp: { position: { y: 0 } }, dim: false },
    shaft: { w: 1, x, z: 0 },
  });
  const columns = [
    makeCol('s:cumul', 0, { session_id: 1, state: 'working', metrics: { context_used: 950_000, nature: 'cumulative' } }),
    makeCol('s:fill', 40, { session_id: 2, state: 'working', metrics: { context_used: 300_000, nature: 'fill' } }),
    makeCol('s:absent', 80, { session_id: 3, state: 'working', metrics: null }),
    makeCol('s:hib-cumul', 120, { session_id: 4, state: 'hibernated', hibernated: true, metrics: { context_used: 950_000, nature: 'cumulative' } }),
  ];
  const { towers } = liveCircuit(graph, columns, {
    then: null,
    still: true,
    light: false,
    V: { THREE: T },
    unborn: new Set(),
    colorOf: () => new T.Color('#4488cc'),
  });
  const byX = new Map(towers.map((t) => [t.x, t]));
  assert.equal(byX.get(0).h, CUMULATIVE_HEIGHT);
  assert.equal(byX.get(0).cumulative, true);
  assert.equal(byX.get(40).h, 105);
  assert.equal(byX.get(40).cumulative, false);
  assert.equal(byX.get(80).h, BLOCK_HEIGHT);
  assert.equal(byX.get(80).cumulative, false);
  assert.equal(byX.get(120).h, BLOCK_HEIGHT);
  assert.equal(byX.get(120).cumulative, false);

  const towerThree = {
    InstancedBufferGeometry: class {
      constructor() { this.attributes = {}; this.instanceCount = 0; }
      setAttribute(name, attr) { this.attributes[name] = attr; }
      setIndex(idx) { this.index = idx; }
    },
    Float32BufferAttribute: class { constructor(arr, size) { this.array = arr; this.size = size; } },
    InstancedBufferAttribute: class {
      constructor(arr, size) { this.array = arr; this.size = size; this.needsUpdate = false; }
      setUsage() {}
    },
    DynamicDrawUsage: 1,
    Mesh: class { constructor(geometry, material) { this.geometry = geometry; this.material = material; } },
    ShaderMaterial: class { constructor(opts) { Object.assign(this, opts); } },
    Color: T.Color,
    DoubleSide: 2,
    FrontSide: 0,
  };
  for (const light of [false, true]) {
    for (const glass of [false, true]) {
      const items = [byX.get(0), byX.get(40)].map((t) => ({ ...t, color: { r: 0.2, g: 0.5, b: 0.8 }, glass }));
      const mesh = circuitTowers(towerThree, items, { glass, light, paper: light ? '#f4f1ea' : '#0d0e10' });
      assert.equal(mesh.geometry.attributes.iState.array[1], 1, `cumulative flag encoded (light=${light}, glass=${glass})`);
      assert.equal(mesh.geometry.attributes.iState.array[5], 0, `fill flag encoded (light=${light}, glass=${glass})`);
      const flipped = [{ ...items[0], cumulative: false }, { ...items[1], cumulative: true }];
      moveCircuitTowers(mesh, flipped);
      assert.equal(mesh.geometry.attributes.iState.array[1], 0);
      assert.equal(mesh.geometry.attributes.iState.array[5], 1);
    }
  }
  graph.circuitLife = undefined;
});

test('a Circuit thread is matte when cold, metallic when warm and brighter when hot, each tier on its own material', async () => {
  const { circuitTracks } = await load('network/network-circuit-tracks.ts');
  const onBoard = (count) => {
    scene();
    const points = [{ x: 0, z: 0 }, { x: 100, z: 0 }];
    graph.nodes.set('t:1', { id: 't:1', x: 50, y: 0, z: 0 });
    graph.nodes.set('s:1', { id: 's:1', x: 0, y: 0, z: 0, sess: { session_id: 1 } });
    graph.nodes.set('s:2', { id: 's:2', x: 100, y: 0, z: 0, sess: { session_id: 2 } });
    graph.nodes.set('h:me', { id: 'h:me', x: 0, y: 0, z: 0 });
    graph.cityBoard = new Map([['t:1', { pad: null, spot: 0.5, tracks: [{ points, end: 's:1' }] }]]);
    graph.cityGoldIds = new Set(['t:1']);
    graph.netRepos = new Map([['t:1', new Set(['r'])]]);
    graph.netEnds = new Map([['t:1', new Set(['s:1', 's:2'])]]);
    graph.cityHubs = new Map([['t:1', { x: 50, z: 0 }]]);
    graph.aviz = new Map(); graph.repoTints = new Map();
    const meshes = circuitTracks(graph, V, { forward: () => 0, said: () => count });
    return meshes.find((m) => m.renderOrder >= 1 && m.renderOrder < 1.1).material;
  };
  const [cold, warm, hot] = [0, 8, 30].map(onBoard);
  assert.ok(cold.roughness > warm.roughness && warm.roughness > hot.roughness, `roughness ${cold.roughness} ${warm.roughness} ${hot.roughness}`);
  assert.ok(cold.metalness < warm.metalness && warm.metalness <= hot.metalness, `metalness ${cold.metalness} ${warm.metalness} ${hot.metalness}`);
  assert.ok(cold.envMapIntensity < warm.envMapIntensity && warm.envMapIntensity < hot.envMapIntensity, 'env reflection rises with heat');
  assert.ok(cold.opacity < warm.opacity && warm.opacity < hot.opacity, `opacity ${cold.opacity} ${warm.opacity} ${hot.opacity}`);
});

test('a cold thread brought forward keeps its track, pad and hub at full opacity', async () => {
  const { circuitTracks } = await load('network/network-circuit-tracks.ts');
  const { MeshStandardMaterial } = T;
  scene();
  const points = [{ x: 0, z: 0 }, { x: 100, z: 0 }];
  graph.nodes.set('t:1', { id: 't:1', x: 50, y: 0, z: 0 });
  graph.nodes.set('s:1', { id: 's:1', x: 0, y: 0, z: 0, sess: { session_id: 1 } });
  graph.nodes.set('s:2', { id: 's:2', x: 100, y: 0, z: 0, sess: { session_id: 2 } });
  graph.nodes.set('h:me', { id: 'h:me', x: 0, y: 0, z: 0 });
  graph.cityBoard = new Map([['t:1', { pad: null, spot: 0.5, tracks: [{ points, end: 's:1' }] }]]);
  graph.cityGoldIds = new Set(['t:1']);
  graph.netRepos = new Map([['t:1', new Set(['r'])]]);
  graph.netEnds = new Map([['t:1', new Set(['s:1', 's:2'])]]);
  graph.cityHubs = new Map([['t:1', { x: 50, z: 0 }]]);
  graph.aviz = new Map(); graph.repoTints = new Map();
  const meshes = circuitTracks(graph, V, { forward: () => 1, said: () => 0 });
  const trackMesh = meshes.find((m) => m.renderOrder >= 1 && m.renderOrder < 1.1);
  const padMesh = meshes.find((m) => m.renderOrder >= 1.3 && m.renderOrder < 1.4);
  const hubMesh = meshes.find((m) => m.renderOrder >= 3 && m.renderOrder < 4);
  for (const m of [trackMesh, padMesh, hubMesh]) {
    assert.ok(m, 'mesh exists');
    assert.ok(m.material instanceof MeshStandardMaterial, 'uses MeshStandardMaterial PBR');
    assert.equal(m.material.opacity, 1, `way > 0 keeps full opacity at renderOrder ${m.renderOrder}`);
  }
});
