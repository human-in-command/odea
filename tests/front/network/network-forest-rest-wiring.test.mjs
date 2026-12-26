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
const bundle = await import('../../../web/js/network/network-bundle.js');
const loop = await import('../../../web/js/network/network-loop.js');
const forest = await import('../../../web/js/network/network-forest.js');

function fakeScene() {
  const calls = [];
  graph.G = {
    pauseAnimation: () => calls.push('pauseAnimation'),
    resumeAnimation: () => calls.push('resumeAnimation'),
  };
  graph.boucle = { arreter: () => calls.push('arreter'), reveiller: () => calls.push('reveiller') };
  graph.host = universal();
  graph.V = { THREE: universal() };
  graph.dernierOv = { window: { sessions: [] } };
  graph.aviz = new Map();
  return calls;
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

test('the view stays open after leaving the screen and closes when the City shows', () => {
  fakeScene();
  bundle.resumeScene();
  assert.ok(env.classes.includes('+forest-new-on'));
  env.classes.length = 0;
  bundle.pauseScene();
  assert.deepEqual(env.classes, []);
  assert.equal(env.timers.size, 0);
  renders.selectRendered('city');
  fakeScene();
  bundle.resumeScene();
  assert.ok(env.classes.includes('-forest-new-on'));
});

test('a hidden tab rests the former scene and keeps the view open', () => {
  const calls = fakeScene();
  bundle.resumeScene();
  env.classes.length = 0;
  env.hidden = true;
  bundle.resumeScene();
  assert.ok(!calls.includes('resumeAnimation'));
  assert.equal(env.timers.size, 0);
  assert.deepEqual(env.classes, []);
});

test('under 900 px the new forest opens and its feed keeps running', () => {
  fakeScene();
  bundle.resumeScene();
  assert.equal(env.timers.size, 1);
  env.phone = true;
  for (const feed of [...env.timers.values()]) feed();
  assert.equal(env.timers.size, 1);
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
  let touched = false;
  graph.V = new Proxy({}, { get() { touched = true; return undefined; } });
  forest.faceFrame([]);
  assert.equal(touched, false);
});

test('tooltip hides and cityHover bails out immediately while the new forest holds the screen', async () => {
  const tip = { hidden: false };
  const realGet = globalThis.document.getElementById;
  const realQuery = globalThis.document.querySelector;
  globalThis.document.getElementById = () => tip;
  globalThis.document.querySelector = (/** @type {string} */ s) => (s === '#gtip' ? tip : null);
  try {
    const { cityHover } = await import('../../../web/js/network/network-pointer.js');
    fakeScene();
    renders.selectRendered('forest');
    forest.syncForestNew(true);
    assert.equal(tip.hidden, true, 'syncForestNew(true) hides any open tooltip');
    tip.hidden = false;
    cityHover(100, 100);
    assert.equal(tip.hidden, true, 'cityHover suppresses tooltip when forest holds the screen');
  } finally {
    globalThis.document.getElementById = realGet;
    globalThis.document.querySelector = realQuery;
    forest.syncForestNew(false);
  }
});
