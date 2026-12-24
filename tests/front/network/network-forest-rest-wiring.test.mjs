import { test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';

// Browser globals the modules read at load and call time, stubbed before they are imported.
const env = { phone: false, hidden: false, forestOn: '1', timers: new Map(), nextId: 1, frames: [] };
globalThis.addEventListener = () => {};
globalThis.window = { matchMedia: () => ({ matches: env.phone, addEventListener() {} }), addEventListener() {} };
globalThis.document = {
  get hidden() { return env.hidden; },
  addEventListener() {}, querySelector: () => null,
  createElement: () => ({ style: {}, classList: { add() {}, remove() {} }, append() {} }),
  documentElement: { classList: { add() {}, remove() {} } }, head: { appendChild() {} },
};
globalThis.localStorage = { getItem: (key) => (key === 'odea_forest_new' ? env.forestOn : null), setItem() {} };
globalThis.setInterval = (fn) => { const id = env.nextId++; env.timers.set(id, fn); return id; };
globalThis.clearInterval = (id) => { env.timers.delete(id); };
globalThis.requestAnimationFrame = (fn) => { env.frames.push(fn); return env.nextId++; };
globalThis.cancelAnimationFrame = () => {};

const { graph } = await import('../../../web/js/network/network-graph.js');
const { setCurrent } = await import('../../../web/js/shell/state.js');
const renders = await import('../../../web/js/network/network-renders.js');
const bundle = await import('../../../web/js/network/network-bundle.js');
const loop = await import('../../../web/js/network/network-loop.js');
const forest = await import('../../../web/js/network/network-forest.js');

/** A scene stand-in that records the calls the former scene receives. */
function fakeScene() {
  const calls = [];
  graph.G = {
    pauseAnimation: () => calls.push('pauseAnimation'),
    resumeAnimation: () => calls.push('resumeAnimation'),
  };
  graph.boucle = { arreter: () => calls.push('arreter'), reveiller: () => calls.push('reveiller') };
  return calls;
}

beforeEach(() => {
  env.phone = false;
  env.hidden = false;
  env.forestOn = '1';
  env.timers.clear();
  env.frames.length = 0;
  setCurrent('reseau');
  renders.selectRendered('forest');
});

test('the new forest shown: the former scene rests and its feed runs', () => {
  const calls = fakeScene();
  bundle.resumeScene();
  assert.equal(bundle.forestNewHolds(), true);
  assert.ok(calls.includes('pauseAnimation') && calls.includes('arreter'));
  assert.ok(!calls.includes('resumeAnimation') && !calls.includes('reveiller'));
  assert.equal(env.timers.size, 1);
});

test('back to the City: the former scene resumes and the feed timer stops', () => {
  fakeScene();
  bundle.resumeScene();
  renders.selectRendered('city');
  const calls = fakeScene();
  bundle.resumeScene();
  assert.equal(bundle.forestNewHolds(), false);
  assert.ok(calls.includes('resumeAnimation') && calls.includes('reveiller'));
  assert.equal(env.timers.size, 0);
});

test('leaving the screen stops the feed and keeps the scene at rest', () => {
  const calls = fakeScene();
  bundle.resumeScene();
  bundle.pauseScene();
  assert.ok(calls.includes('pauseAnimation'));
  assert.equal(env.timers.size, 0);
});

test('a hidden tab rests the former scene and stops the feed', () => {
  const calls = fakeScene();
  bundle.resumeScene();
  env.hidden = true;
  bundle.resumeScene();
  assert.ok(!calls.includes('resumeAnimation'));
  assert.equal(env.timers.size, 0);
});

test('under 900 px the feed stops on its next tick', () => {
  fakeScene();
  bundle.resumeScene();
  assert.equal(env.timers.size, 1);
  env.phone = true;
  for (const feed of [...env.timers.values()]) feed();
  assert.equal(env.timers.size, 0);
});

test('the scene loop does not start while the new forest is shown', () => {
  fakeScene();
  loop.startSceneLoop();
  assert.equal(env.frames.length, 0);
  renders.selectRendered('city');
  graph.boucle.reveiller();
  assert.equal(env.frames.length, 1);
});

test('the old face view draws nothing under the new one', () => {
  fakeScene();
  graph.host = {};
  graph.dernierOv = { window: { sessions: [] } };
  let touched = false;
  graph.V = new Proxy({}, { get() { touched = true; return undefined; } });
  forest.faceFrame([]);
  assert.equal(touched, false);
});
