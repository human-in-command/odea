import { test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';

const env = { phone: true, hidden: false, forestOn: '1', timers: new Map(), nextId: 1, frames: [], classes: [] };

const universal = () => new Proxy(function stub() {}, {
  get: (_target, key) => (key === Symbol.toPrimitive ? () => '0' : key === 'then' ? undefined : universal()),
  apply: () => universal(),
  construct: () => universal(),
  set: () => true,
});
const created = [];
const element = () => {
  const target = { isConnected: true, offsetParent: {}, listeners: new Map() };
  const el = new Proxy(target, {
    get: (t, key) => {
      if (key in t) return t[key];
      if (key === 'then') return undefined;
      if (key === 'addEventListener') {
        return (type, fn) => { t.listeners.set(type, [...(t.listeners.get(type) || []), fn]); };
      }
      if (key === 'append') {
        return (...kids) => { for (const k of kids) if (k && typeof k === 'object') k.parentNode = el; };
      }
      return universal();
    },
    set: (t, key, value) => { t[key] = value; return true; },
  });
  created.push(el);
  return el;
};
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
  createElement: () => element(),
  documentElement: { classList, dataset: {} },
  head: { appendChild() {} },
};
globalThis.localStorage = { getItem: (key) => (key === 'odea_forest_new' ? env.forestOn : null), setItem() {} };
globalThis.setInterval = (fn) => { const id = env.nextId++; env.timers.set(id, fn); return id; };
globalThis.clearInterval = (id) => { env.timers.delete(id); };
globalThis.requestAnimationFrame = (fn) => { env.frames.push(fn); return env.nextId++; };
globalThis.cancelAnimationFrame = () => {};
globalThis.devicePixelRatio = 1;

const cameras = [];
class PerspectiveCamera {
  constructor() {
    cameras.push(this);
    this.position = { set: (x, y, z) => { this.eye = [x, y, z]; }, copy() { return this; } };
    this.aspect = 1;
    this.matrixWorld = universal();
  }
  updateProjectionMatrix() {}
  lookAt() {}
  updateMatrixWorld() {}
}
const renderers = [];
class WebGLRenderer {
  constructor() { renderers.push(this); }
  setPixelRatio() {}
  setSize() {}
  render() {}
  dispose() {}
  forceContextLoss() {}
  setClearColor() {}
  get domElement() { return element(); }
}
const THREE = new Proxy({ PerspectiveCamera, WebGLRenderer, LinearSRGBColorSpace: 'srgb-linear' }, { get: (t, key) => (key in t ? t[key] : universal()) });

const scene = await import('../../../web/js/network/network-forest-scene.js');

let now = 0;
const run = (frames) => {
  for (let i = 0; i < frames; i++) {
    const next = env.frames.shift();
    if (!next) return;
    now += 16;
    next(now);
  }
};
const eyeNear = (eye, want) => want.forEach((v, i) => assert.ok(Math.abs(eye[i] - v) < 1, `${eye} != ${want}`));

beforeEach(() => {
  env.frames.length = 0;
  env.classes.length = 0;
});

test('Reframe in the Forest reports nothing done while no Forest view is mounted', () => {
  assert.equal(scene.reframeForest(), false);
});

test('Reframe in the Forest flies the camera back to the opening view after "View from above"', () => {
  const ok = scene.frameForestNew({ THREE, host: element(), first: -840, fail: () => {} });
  assert.equal(ok, true);
  run(5);
  const opening = cameras.at(-1).eye;
  eyeNear(opening, [0, 3816, 5389]);
  const sky = created.find((el) => el.className === 'forest-new-sky');
  for (const click of sky.listeners.get('click')) click();
  run(10);
  eyeNear(cameras.at(-1).eye, [0, 8253, 990]);
  assert.equal(scene.reframeForest(), true);
  run(10);
  eyeNear(cameras.at(-1).eye, [0, 3816, 5389]);
  assert.equal(env.frames.length, 0, 'settled view stops requesting animation frames');
  scene.closeForestNew();
});

test('on-demand render skips redraw on identical model frames and uses LinearSRGBColorSpace', () => {
  const host = element();
  const ok = scene.frameForestNew({ THREE, host, first: -840, fail: () => {} });
  assert.equal(ok, true);
  assert.equal(renderers.at(-1).outputColorSpace, 'srgb-linear');
  run(5);
  assert.equal(env.frames.length, 0, 'idle after initial render');
  scene.frameForestNew({ THREE, host, first: -840, fail: () => {} });
  assert.equal(env.frames.length, 0, 'no frame queued when nothing changed');
  assert.equal(scene.reframeForest(), true);
  assert.equal(env.frames.length, 1, 'reframe wakes the loop');
  run(5);
  assert.equal(env.frames.length, 0, 'idle again after reframe settles');
  scene.closeForestNew();
});
