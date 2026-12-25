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

const scene = await import('../../../web/js/network/network-forest-scene.js');

beforeEach(() => {
  env.frames.length = 0;
  env.classes.length = 0;
});

test('Reframe in the Forest reports nothing done while no Forest view is mounted', () => {
  assert.equal(scene.reframeForest(), false);
});

test('Reframe in the Forest starts the home flight once the view is mounted', () => {
  const ok = scene.frameForestNew({ THREE: universal(), host: universal(), first: -840, fail: () => {} });
  assert.equal(ok, true);
  assert.equal(scene.reframeForest(), true);
  scene.closeForestNew();
  assert.equal(scene.reframeForest(), false);
});
