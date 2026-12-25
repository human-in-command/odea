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
  addEventListener() {}, querySelector: () => null,
  createElement: () => universal(),
  documentElement: { classList, dataset: {} },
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
const forest = await import('../../../web/js/network/network-forest.js');
const { sieveCounts } = await import('../../../web/js/network/network-filter-counts.js');

function scene(/** @type {string[]} */ states) {
  const updates = [];
  graph.host = universal();
  graph.V = { THREE: universal(), aviz: new Map() };
  graph.aviz = new Map();
  graph.dernierOv = { window: { sessions: [] } };
  graph.nodes = new Map(states.map((state, i) => [`s${i}`, { id: `s${i}`, sess: { id: `s${i}`, state, code: `c${i}`, repo: 'r' } }]));
  graph.links = new Map();
  graph.filterBar = { update: (/** @type {unknown} */ counts, /** @type {unknown} */ replaying) => updates.push({ counts, replaying }) };
  return updates;
}

beforeEach(() => {
  env.phone = false;
  env.hidden = false;
  env.forestOn = '1';
  env.timers.clear();
  env.frames.length = 0;
  env.classes.length = 0;
  setCurrent('reseau');
  renders.selectRendered('forest');
});

test('the new forest feed updates the filter bar with the living sessions', () => {
  const updates = scene(['working', 'ended']);
  forest.feedForestNew();
  assert.equal(updates.length, 1, 'the feed updates the bar once per turn');
  assert.equal(updates[0].replaying, false);
  assert.equal(updates[0].counts.all, 1, 'the ended session is a stem: not counted');
});

test('the bar is not updated when the feed does not run', () => {
  const updates = scene(['working']);
  env.forestOn = '0';
  forest.feedForestNew();
  assert.equal(updates.length, 0);
});

test('the counts module counts the sessions of the scene', () => {
  scene(['working', 'working']);
  assert.equal(sieveCounts(false).counts.all, 2);
});
