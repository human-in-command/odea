import { test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';

const env = {
  phone: false,
  hidden: false,
  forestOn: '1',
  timers: new Map(),
  nextId: 1,
  frames: [],
  listeners: new Map(),
  createdMaterials: [],
  createdTextures: [],
  geometries: [],
  nodes: [],
};

const universal = () => new Proxy(function stub() {}, {
  get: (_target, key) => (key === Symbol.toPrimitive ? () => '0' : key === 'then' ? undefined : universal()),
  apply: () => universal(),
  construct: () => universal(),
  set: () => true,
});

const canvas2d = () => new Proxy({ getImageData: (_x, _y, w, h) => ({ data: new Uint8ClampedArray(w * h * 4) }) }, {
  get: (target, key) => (key in target ? target[key] : () => {}),
  set: () => true,
});

class FakeNode {
  constructor(tag = 'div') {
    env.nodes.push(this);
    this.getContext = () => canvas2d();
    const elListeners = new Map();
    const attrs = new Map();
    const classes = new Set();
    this.tagName = tag.toUpperCase();
    this.className = '';
    this.textContent = '';
    this.hidden = false;
    this.disabled = false;
    this.isConnected = true;
    this.offsetParent = {};
    this.offsetWidth = 40;
    this.offsetHeight = 16;
    this.clientWidth = 800;
    this.clientHeight = 600;
    this.parentNode = null;
    this.style = {};
    this.dataset = {};
    this.children = [];
    this.classList = {
      add: (c) => classes.add(c),
      remove: (c) => classes.delete(c),
      toggle: (c, on) => (on ? classes.add(c) : classes.delete(c)),
      contains: (c) => classes.has(c),
    };
    this.setAttribute = (k, v) => attrs.set(k, v);
    this.getAttribute = (k) => attrs.get(k);
    this.append = (...nodes) => {
      for (const n of nodes) {
        if (n && typeof n === 'object') n.parentNode = this;
        this.children.push(n);
      }
    };
    this.appendChild = (n) => {
      if (n && typeof n === 'object') n.parentNode = this;
      this.children.push(n);
      return n;
    };
    this.remove = () => {};
    this.replaceChildren = (...nodes) => {
      this.children.length = 0;
      this.append(...nodes);
    };
    this.insertBefore = (n, ref) => {
      if (n && typeof n === 'object') n.parentNode = this;
      const at = this.children.indexOf(ref);
      if (at < 0) this.children.push(n);
      else this.children.splice(at, 0, n);
      return n;
    };
    this.closest = () => null;
    this.querySelector = () => null;
    this.querySelectorAll = () => [];
    this.addEventListener = (type, fn) => {
      const list = elListeners.get(type) || [];
      list.push(fn);
      elListeners.set(type, list);
    };
    this.removeEventListener = () => {};
    this.setPointerCapture = () => {};
    this.dispatch = (type, ev) => {
      for (const fn of elListeners.get(type) || []) fn({ target: this, ...ev, type });
    };
    this.click = () => {
      for (const fn of elListeners.get('click') || []) fn({ target: this });
    };
    this.getBoundingClientRect = () => ({ left: 0, top: 0, width: 0, height: 0 });
  }
}

function makeEl(tag = 'div') {
  return new FakeNode(tag);
}

class Vector2 {
  constructor(x = 0, y = 0) { this.x = x; this.y = y; }
  set(x, y) { this.x = x; this.y = y; return this; }
}

class Vector3 {
  constructor(x = 0, y = 0, z = 0) { this.x = x; this.y = y; this.z = z; }
  set(x, y, z) { this.x = x; this.y = y; this.z = z; return this; }
  project() { return new Vector3(this.x / 250, 0, 0); }
  unproject() { return new Vector3(0, 0, 1); }
  sub() { return this; }
  normalize() { return this; }
}

class DataTexture {
  constructor(data) {
    this.image = { data };
    this.needsUpdate = false;
    env.createdTextures.push(this);
  }
  dispose() {}
}

class ShaderMaterial {
  constructor(opts = {}) {
    this.uniforms = opts.uniforms || {};
    env.createdMaterials.push(this);
  }
  dispose() {}
}

class BufferAttribute {
  constructor(array) { this.array = array; this.needsUpdate = false; }
  setUsage() { return this; }
}

class InstancedBufferAttribute extends BufferAttribute {
  constructor(array, itemSize) { super(array); this.itemSize = itemSize; }
}

class BufferGeometry {
  constructor() {
    this.attributes = new Map();
    this.userData = { arrays: {} };
    this.instanceCount = 0;
    this.disposed = false;
    env.geometries.push(this);
  }
  setAttribute(name, attr) { this.attributes.set(name, attr); }
  getAttribute(name) { return this.attributes.get(name) || new BufferAttribute(new Float32Array(4096)); }
  setIndex() {}
  dispose() { this.disposed = true; }
}

const THREE = new Proxy({
  Vector2,
  Vector3,
  DataTexture,
  ShaderMaterial,
  BufferGeometry,
  InstancedBufferGeometry: BufferGeometry,
  BufferAttribute,
  InstancedBufferAttribute,
  Float32BufferAttribute: BufferAttribute,
  InterleavedBuffer: class { constructor(array) { this.array = array; } },
  InterleavedBufferAttribute: class {},
  Color: class {
    set() { return this; }
    getHexString() { return '336699'; }
    clone() { return this; }
  },
  PerspectiveCamera: class {
    constructor() { this.position = new Vector3(); }
    lookAt() {}
    updateMatrixWorld() {}
    updateProjectionMatrix() {}
  },
  Scene: class { add() {} },
  Group: class { add() {} clear() {} },
  Mesh: class { constructor(g, m) { this.geometry = g; this.material = m; this.visible = true; } },
  WebGLRenderer: class {
    constructor() { this.domElement = makeEl('canvas'); }
    setPixelRatio() {}
    setClearColor() {}
    setSize() {}
    render() {}
    dispose() {}
    forceContextLoss() {}
  },
  DoubleSide: 2,
  AdditiveBlending: 2,
  NormalBlending: 1,
  RGBAFormat: 1,
  FloatType: 1,
  LinearFilter: 1,
  NearestFilter: 1,
}, {
  get: (target, key) => (key in target ? target[key] : universal()),
});

globalThis.addEventListener = (type, fn) => {
  const list = env.listeners.get(type) || [];
  list.push(fn);
  env.listeners.set(type, list);
};
globalThis.removeEventListener = () => {};
globalThis.dispatchEvent = (ev) => {
  for (const fn of env.listeners.get(ev.type) || []) fn(ev);
  return true;
};
globalThis.Event = class { constructor(type) { this.type = type; } };
const activityPayload = () => ({
  now: new Date().toISOString(),
  machines: [{
    machine: 'workstation',
    sessions: [
      { id: 1, agent: 'odea-gemini', state: 'working', activity: { state: 'working', updated_at: new Date().toISOString() } },
      { id: 2, agent: 'odea-gemini', state: 'idle', activity: { state: 'idle', updated_at: new Date().toISOString() } },
    ],
  }],
});

const historyPayload = () => {
  const at = new Date(Date.now() - 300000).toISOString();
  const opened = new Date(Date.now() - 3600000).toISOString();
  return {
    since: new Date(Date.now() - 3600000).toISOString(),
    until: new Date().toISOString(),
    truncated: false,
    next_until: null,
    messages: [
      { id: 901, at, thread_id: 7, author_code: 'c2', author_human: false, reader_codes: ['c2'] },
      { id: 902, at, thread_id: 8, author_code: 'c1', author_human: false, reader_codes: ['c1'] },
    ],
    threads: [
      { thread_id: 7, opened_at: opened, closed_at: null },
      { thread_id: 8, opened_at: opened, closed_at: null },
    ],
    context: null,
    lives: { sessions: [] },
  };
};

globalThis.fetch = async (url) => {
  const data = String(url).includes('/api/v3/ui/message-history') ? historyPayload() : activityPayload();
  return {
    ok: true,
    status: 200,
    headers: { get: (k) => (String(k).toLowerCase() === 'content-type' ? 'application/json' : null) },
    text: async () => JSON.stringify(data),
    json: async () => data,
  };
};
globalThis.getComputedStyle = () => ({ getPropertyValue: () => '#112233' });
globalThis.window = {
  matchMedia: () => ({ matches: env.phone, addEventListener() {} }),
  addEventListener: globalThis.addEventListener,
  removeEventListener: () => {},
};
globalThis.Node = FakeNode;
globalThis.document = {
  get hidden() { return env.hidden; },
  addEventListener() {},
  querySelector: () => null,
  querySelectorAll: () => [],
  createElement: (tag) => makeEl(tag),
  createTextNode: (v) => Object.assign(makeEl('#text'), { textContent: String(v) }),
  documentElement: { classList: makeEl().classList, dataset: {} },
  head: { appendChild() {} },
};
globalThis.localStorage = { getItem: (key) => (key === 'odea_forest_new' ? env.forestOn : null), setItem() {} };
globalThis.setInterval = (fn) => { const id = env.nextId++; env.timers.set(id, fn); return id; };
globalThis.clearInterval = (id) => { env.timers.delete(id); };
globalThis.requestAnimationFrame = (fn) => { env.frames.push(fn); return env.nextId++; };
globalThis.cancelAnimationFrame = () => {};
globalThis.devicePixelRatio = 1;

const { graph } = await import('../../../web/js/network/network-graph.js');
const { setCurrent } = await import('../../../web/js/shell/state.js');
const renders = await import('../../../web/js/network/network-renders.js');
const { createFilterBar } = await import('../../../web/js/network/network-filter.js');
const { readActivity } = await import('../../../web/js/activity/activity.js');
const { livesAnswer } = await import('../../../web/js/network/network-forest-time.js');
const { doSessionName } = await import('../../../web/js/core/core-ident.js');
const forest = await import('../../../web/js/network/network-forest.js');
const { candidatesOf, makeNames } = await import('../../../web/js/network/network-forest-names.js');
const { pickAt } = await import('../../../web/js/network/network-forest-picking.js');

async function untilLives() {
  for (let i = 0; i < 100 && livesAnswer() !== 'ok'; i++) await new Promise((resolve) => setImmediate(resolve));
  assert.equal(livesAnswer(), 'ok', 'the history answered the lives of the sessions');
}

function resetFilterToAll() {
  const bar = createFilterBar('test-bar');
  bar.el.children[0].click();
  return bar;
}

beforeEach(() => {
  env.phone = false;
  env.hidden = false;
  env.forestOn = '1';
  env.timers.clear();
  env.frames.length = 0;
  env.createdMaterials.length = 0;
  env.createdTextures.length = 0;
  env.geometries.length = 0;
  env.nodes.length = 0;
  setCurrent('reseau');
  renders.selectRendered('forest');
  resetFilterToAll();
});

test('candidatesOf excludes dimmed columns and threads with all participants dimmed', () => {
  const names = makeNames(makeEl());
  const now = Date.UTC(2026, 11, 24, 12, 0);
  const columns = [
    { chain: [{ code: 'a', startMs: now - 60000, endMs: Infinity, sess: { code: 'a', repo: 'r1', label: 'alpha' } }], place: { x: 0, z: 0 } },
    { chain: [{ code: 'b', startMs: now - 60000, endMs: Infinity, sess: { code: 'b', repo: 'r2', label: 'beta' } }], place: { x: 200, z: 0 } },
  ];
  const threads = [
    { thread: 1, webs: [{ y0Ms: now - 60000, y1Ms: now + 60000, talkedMs: now, node: { x: 0, z: 20 }, h: 10, people: ['a'] }] },
    { thread: 2, webs: [{ y0Ms: now - 60000, y1Ms: now + 60000, talkedMs: now, node: { x: 200, z: 20 }, h: 10, people: ['b'] }] },
  ];
  const baseData = {
    atMs: now,
    at: 0,
    camera: { x: 0, y: 100, z: 500 },
    distance: 1000,
    width: 800,
    height: 600,
    columns,
    threads,
    subjects: new Map([['1', 'Thread A'], ['2', 'Thread B']]),
    islands: [],
    works: new Map([['a', true], ['b', false]]),
    chosen: null,
    links: { people: new Map(), threads: new Set() },
  };
  const project = (x, y, z) => ({ x: 400 + x, y: 300 - y, z: 0.5 + z * 0 });

  const all = candidatesOf(names, { ...baseData, keptColumns: null }, project);
  assert.deepEqual(all.inputs.map((i) => i.id).sort(), ['sa', 'sb', 't1', 't2']);

  const filtered = candidatesOf(names, { ...baseData, keptColumns: new Set(['a']) }, project);
  assert.deepEqual(filtered.inputs.map((i) => i.id).sort(), ['sa', 't1']);
});

test('pickAt ignores dimmed columns and picks kept columns', () => {
  const now = Date.UTC(2026, 11, 24, 12, 0);
  const v = {
    THREE: {
      Vector3: class {
        constructor(x, y, z) { this.x = x; this.y = y; this.z = z; }
        project() { return { x: this.x / 400, y: -this.z / 300, z: 0 }; }
      },
    },
    root: makeEl(),
    width: 800,
    height: 600,
    state: { at: 0, pick: null },
    currentChoice: null,
    places: new Map([['a', { x: -200, z: 0 }], ['b', { x: 0, z: 0 }]]),
    names: { els: new Map() },
    msg: { threads: [] },
    columns: [
      { chain: [{ code: 'a', startMs: now - 60000, endMs: Infinity }], place: { x: -200, z: 0 } },
      { chain: [{ code: 'b', startMs: now - 60000, endMs: Infinity }], place: { x: 0, z: 0 } },
    ],
    keptColumns: null,
  };

  assert.equal(pickAt(v, 400, 300), 'b', 'without filter, clicking b picks b');
  v.keptColumns = new Set(['a']);
  assert.equal(pickAt(v, 400, 300), null, 'with filter keeping only a, clicking dimmed b returns null');
  assert.equal(pickAt(v, 200, 300), 'a', 'with filter keeping a, clicking a still picks a');
});

test('odea:network-filter triggers feedForestNew immediately and dims out-of-filter columns', async () => {
  const updates = [];
  const s1 = { id: '1', session_id: 1, state: 'idle', code: 'c1', repo: 'r1', started_at: new Date(Date.now() - 600000).toISOString() };
  const s2 = { id: '2', session_id: 2, state: 'idle', code: 'c2', repo: 'r2', started_at: new Date(Date.now() - 600000).toISOString() };
  await readActivity();
  graph.host = makeEl();
  graph.V = { THREE, aviz: new Map() };
  graph.aviz = new Map([
    ['s1', { sph: { userData: { col: '#ff0000' } }, n: { sess: s1, x: -100, z: 0 } }],
    ['s2', { sph: { userData: { col: '#00ff00' } }, n: { sess: s2, x: 100, z: 0 } }],
  ]);
  graph.nodes = new Map([
    ['s1', { id: 's1', sess: s1 }],
    ['s2', { id: 's2', sess: s2 }],
  ]);
  graph.links = new Map();
  graph.sceneThreads = [];
  graph.dernierOv = { window: { sessions: [s1, s2], since: new Date(Date.now() - 3600000).toISOString() } };
  graph.filterBar = { update: (counts, replaying) => updates.push({ counts, replaying }) };
  const frame = (/** @type {number} */ at) => env.frames.at(-1)(at);

  const bar = createFilterBar('test-bar');
  forest.feedForestNew();
  await untilLives();
  forest.feedForestNew();
  assert.equal(updates.length, 2);
  assert.ok(env.frames.length >= 1);

  frame(1000);
  const colShader = env.createdMaterials.find((m) => m.uniforms?.uFilter !== undefined && m.uniforms?.tState);
  assert.ok(colShader, 'columns shader exposes uFilter');
  assert.equal(colShader.uniforms.uN.value, 2, 'the two sessions are two columns of the forest');
  assert.equal(colShader.uniforms.tState.value.image.data.length, 16, 'two columns, two rows of four values each');
  assert.equal(colShader.uniforms.uFilter.value, 0, 'uFilter is 0 when no filter is active');
  const drawn = () => env.geometries.filter((g) => !g.disposed)
    .reduce((sum, g) => sum + g.instanceCount + (g.userData.arrays.iA ? g.userData.arrays.iA.length / 4 : 0), 0);
  const drawnAll = drawn();
  assert.ok(drawnAll > 0, 'the discussions are drawn');

  const before = updates.length;
  bar.el.children[1].click();
  assert.equal(updates.length, before + 1, 'odea:network-filter refreshes feedForestNew immediately');

  frame(1016);
  assert.equal(colShader.uniforms.uFilter.value, 1, 'uFilter is 1 when Working filter is active');
  const tState = colShader.uniforms.tState.value.image.data;
  assert.equal(tState[3], 1, 'kept column c1 has lit = 1');
  assert.equal(tState[7], 0, 'dimmed column c2 has lit = 0');

  const heads = env.geometries.filter((g) => g.attributes.has('iC') && g.instanceCount === 2).at(-1);
  assert.ok(heads, 'the two heads are drawn');
  const headLit = heads.attributes.get('iC').array;
  assert.equal(headLit[3], 1, 'head of kept c1 is lit (columnLit wired in the heads)');
  assert.equal(headLit[7], 0, 'head of dimmed c2 is not lit (columnLit wired in the heads)');

  assert.ok(drawn() < drawnAll, 'the discussion of the dimmed session is not drawn (filterDiscussion wired)');

  const dimmedName = doSessionName(s2);
  const namedOn = env.nodes
    .filter((n) => n.className.includes('forest-new-name-session') && n.classList.contains('on'))
    .map((n) => n.textContent);
  assert.ok(!namedOn.includes(dimmedName), 'the dimmed session gets no name (keptColumns wired to the names)');

  const root = graph.host.children[0];
  const c1x = (heads.attributes.get('iA').array[0] / 250 + 1) / 2 * 800;
  root.dispatch('pointerdown', { clientX: c1x, clientY: 300, button: 0, pointerId: 1, shiftKey: false });
  root.dispatch('pointerup', { clientX: c1x, clientY: 300, button: 0, pointerId: 1, shiftKey: false });
  for (let t = 1032; t <= 3000; t += 16) frame(t);
  assert.equal(colShader.uniforms.uFocus.value, 1, 'a click on the kept column c1 picks it');

  bar.el.children[0].click();
  bar.el.children[3].click();
  for (let t = 3016; t <= 6000; t += 16) frame(t);
  assert.equal(colShader.uniforms.uFocus.value, 0, 'the pick is cleared when the filter drops its column (keptPick wired)');

  bar.el.children[0].click();
  frame(6016);
  assert.equal(colShader.uniforms.uFilter.value, 0, 'clearing filter restores uFilter = 0 immediately');
});
