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

const { reframeClick } = await import('../../../web/js/network/network-toolbar.js');

test('Reframe with the Forest shown and mounted stops at the Forest camera', () => {
  let graphCalls = 0;
  reframeClick(true, () => true, () => { graphCalls += 1; });
  assert.equal(graphCalls, 0);
});

test('Reframe with the Forest shown but not mounted (old Forest, or a failed new one) recentres the graph', () => {
  let graphCalls = 0;
  reframeClick(true, () => false, () => { graphCalls += 1; });
  assert.equal(graphCalls, 1);
});

test('Reframe with another rendering shown recentres the graph and does not touch the Forest', () => {
  let forestCalls = 0;
  let graphCalls = 0;
  reframeClick(false, () => { forestCalls += 1; return true; }, () => { graphCalls += 1; });
  assert.equal(forestCalls, 0);
  assert.equal(graphCalls, 1);
});
