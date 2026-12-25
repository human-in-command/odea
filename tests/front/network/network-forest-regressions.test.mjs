import { test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';

const env = { phone: false, hidden: false, forestOn: '1', timers: new Map(), nextId: 1, frames: [], classes: [] };

const universal = () => new Proxy(function stub() {}, {
  get: (_target, key) => (key === Symbol.toPrimitive ? () => '0' : key === 'then' ? undefined : universal()),
  apply: () => universal(),
  construct: () => universal(),
  set: () => true,
});
const classList = {
  add: (name) => env.classes.push(`+${name}`),
  remove: (name) => env.classes.push(`-${name}`),
};

globalThis.addEventListener = () => {};
globalThis.removeEventListener = () => {};
globalThis.fetch = () => new Promise(() => {});
globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
globalThis.window = { matchMedia: () => ({ matches: env.phone, addEventListener() {} }), addEventListener() {}, removeEventListener() {} };
globalThis.document = {
  get hidden() { return env.hidden; },
  addEventListener() {}, querySelector: () => null, getElementById: () => null, querySelectorAll: () => [],
  createElement: () => universal(),
  documentElement: { classList, dataset: {} },
  head: { appendChild() {} },
};
const store = new Map();
globalThis.localStorage = { getItem: (key) => (store.has(key) ? store.get(key) : null), setItem: (key, value) => store.set(key, String(value)) };
globalThis.setInterval = (fn) => { const id = env.nextId++; env.timers.set(id, fn); return id; };
globalThis.clearInterval = (id) => { env.timers.delete(id); };
globalThis.requestAnimationFrame = (fn) => { env.frames.push(fn); return env.nextId++; };
globalThis.cancelAnimationFrame = () => {};
globalThis.devicePixelRatio = 1;

const { graph } = await import('../../../web/js/network/network-graph.js');
const { setCurrent } = await import('../../../web/js/shell/state.js');
const renders = await import('../../../web/js/network/network-renders.js');
const forest = await import('../../../web/js/network/network-forest.js');
const { applyRendered } = await import('../../../web/js/network/network-render-switch.js');
const { sieveCounts } = await import('../../../web/js/network/network-filter-counts.js');
const { updateCaption } = await import('../../../web/js/network/network-caption.js');

function scene(/** @type {string[]} */ states) {
  const updates = [];
  const calls = [];
  graph.G = {
    pauseAnimation: () => calls.push('pauseAnimation'),
    resumeAnimation: () => calls.push('resumeAnimation'),
  };
  graph.boucle = { arreter: () => calls.push('arreter'), reveiller: () => calls.push('reveiller') };
  graph.host = universal();
  graph.V = { THREE: universal(), aviz: new Map() };
  graph.aviz = new Map();
  graph.dernierOv = { window: { sessions: [] } };
  graph.nodes = new Map(states.map((state, i) => [`s${i}`, { id: `s${i}`, sess: { id: `s${i}`, state, code: `c${i}`, repo: 'r' } }]));
  graph.links = new Map();
  graph.filterBar = { update: (/** @type {unknown} */ counts, /** @type {unknown} */ replaying) => updates.push({ counts, replaying }) };
  return { updates, calls };
}

beforeEach(() => {
  env.phone = false;
  env.hidden = false;
  env.forestOn = null;
  store.clear();
  store.set('odea_forest_new', '1');
  env.timers.clear();
  env.frames.length = 0;
  env.classes.length = 0;
  setCurrent('reseau');
  renders.selectRendered('forest');
});

test('the new forest is the default: no setting means the new view', () => {
  store.clear();
  assert.equal(forest.newOn(), true);
  store.set('odea_forest_new', '0');
  assert.equal(forest.newOn(), false);
});

test('a lost graphics context: the City is shown through the fallback, after the feed stops the view', async () => {
  const { calls } = scene(['working']);
  graph.V.THREE = { WebGLRenderer: function failing() { throw new Error('no context'); }, Color: function color() {} };
  let fallbacks = 0;
  forest.setForestLostFallback(() => { fallbacks += 1; });
  forest.feedForestNew();
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(fallbacks, 1, 'the fallback runs once the view has stopped');
  assert.ok(calls.includes('resumeAnimation') || calls.includes('reveiller'), 'the former scene resumes');
});

test('a choice without keep does not change the kept rendering', () => {
  renders.selectRendered('forest');
  const before = new Map(store);
  renders.selectRendered('city', { keep: false });
  assert.deepEqual([...store], [...before], 'the kept choice is the same as before');
});

test('applyRendered without keep leaves the kept choice', () => {
  scene(['working']);
  renders.selectRendered('forest');
  const before = new Map(store);
  try {
    applyRendered('city', undefined, { keep: false });
  } catch {
  }
  assert.deepEqual([...store], [...before]);
});

test('a choice that keeps the rendering removes the note of the new forest from the host', () => {
  scene(['working']);
  let removed = 0;
  const realQuery = globalThis.document.querySelectorAll;
  globalThis.document.querySelectorAll = (/** @type {string} */ selector) => (selector === '.forest-new-note-host' ? [{ remove: () => { removed += 1; } }] : []);
  try {
    applyRendered('city');
  } catch (/** @type {any} */ error) {
    assert.match(String(error && error.message), /scene/);
  } finally {
    globalThis.document.querySelectorAll = realQuery;
  }
  assert.equal(removed, 1);
});

test('the counts module counts the sessions of the scene', () => {
  scene(['working', 'working']);
  assert.equal(sieveCounts(false).counts.all, 2);
});

test('the forest line of the legend shows in the forest only', () => {
  scene(['working']);
  graph.legendAct = { textContent: '' };
  graph.legendPause = { textContent: '' };
  graph.legendForest = { hidden: true };
  renders.selectRendered('forest');
  updateCaption([], {});
  assert.equal(graph.legendForest.hidden, false, 'shown in the forest');
  renders.selectRendered('city');
  updateCaption([], {});
  assert.equal(graph.legendForest.hidden, true, 'hidden in the City');
});
