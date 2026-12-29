import test from 'node:test';
import assert from 'node:assert/strict';

import { installFakeDom } from './network-test-helpers.mjs';

const env = installFakeDom();
env.mountNetworkDom();

let rafQueue = [];
globalThis.requestAnimationFrame = (fn) => {
  const id = rafQueue.length + 1;
  rafQueue.push({ id, fn });
  return id;
};
globalThis.cancelAnimationFrame = (id) => {
  rafQueue = rafQueue.filter((item) => item.id !== id);
};

function flushRaf() {
  const pending = rafQueue;
  rafQueue = [];
  for (const item of pending) item.fn(0);
}

const load = (p) => import(new URL(`../../../web/js/${p}`, import.meta.url));
const { setCurrent } = await load('shell/state.ts');
const { graph } = await load('network/network-graph.ts');
const { selectRendered } = await load('network/network-renders.ts');
const bundle = await load('network/network-bundle.ts');

const wrap = () => env.doc.getElementById('graph-wrap');
const fakeG = { pauseAnimation() {}, resumeAnimation() {} };

function resetState({ withScene = true, mode = 'circuit', narrow = false } = {}) {
  env.setMedia((q) => narrow && q === '(max-width: 899px)');
  setCurrent('reseau');
  env.doc.hidden = false;
  selectRendered(mode, { keep: false });
  graph.ok = true;
  graph.G = withScene ? fakeG : null;
  const notice = wrap().querySelector('.scene-notice');
  if (notice) notice.remove();
  rafQueue = [];
  bundle.clearReturnVeil('blocked');
}

test('return veil activates on leave + return when a 3D scene exists and lifts after rAF', () => {
  resetState({ withScene: true, mode: 'circuit' });
  assert.equal(wrap().classList.contains('return-veiled'), false);

  bundle.pauseScene();
  assert.equal(wrap().classList.contains('return-veiled'), false);

  bundle.resumeScene();
  assert.equal(wrap().classList.contains('return-veiled'), true);

  bundle.revealReturnVeil();
  assert.equal(wrap().classList.contains('return-veiled'), true, 'waits for next animation frame');
  flushRaf();
  assert.equal(wrap().classList.contains('return-veiled'), false);
});

test('return veil does not activate without an existing 3D scene', () => {
  resetState({ withScene: false, mode: 'circuit' });
  bundle.pauseScene();
  bundle.resumeScene();
  assert.equal(wrap().classList.contains('return-veiled'), false);
});

test('return veil lifts immediately on no_refresh or failed exits', () => {
  resetState({ withScene: true, mode: 'circuit' });
  bundle.pauseScene();
  bundle.resumeScene();
  assert.equal(wrap().classList.contains('return-veiled'), true);
  bundle.clearReturnVeil('no_refresh');
  assert.equal(wrap().classList.contains('return-veiled'), false);

  bundle.pauseScene();
  bundle.resumeScene();
  assert.equal(wrap().classList.contains('return-veiled'), true);
  bundle.clearReturnVeil('failed');
  assert.equal(wrap().classList.contains('return-veiled'), false);
});

test('return veil stays off in Partition mode, mobile sceneHidden, or when .scene-notice is shown', () => {
  resetState({ withScene: true, mode: 'partition' });
  bundle.pauseScene();
  bundle.resumeScene();
  assert.equal(wrap().classList.contains('return-veiled'), false);

  resetState({ withScene: true, mode: 'city', narrow: true });
  bundle.pauseScene();
  bundle.resumeScene();
  assert.equal(wrap().classList.contains('return-veiled'), false);

  resetState({ withScene: true, mode: 'circuit', narrow: false });
  const notice = env.doc.createElement('div');
  notice.className = 'scene-notice';
  wrap().appendChild(notice);
  bundle.pauseScene();
  bundle.resumeScene();
  assert.equal(wrap().classList.contains('return-veiled'), false);
  notice.remove();
});

test('visibilitychange hidden then visible arms and veils the scene', () => {
  resetState({ withScene: true, mode: 'circuit' });
  env.doc.hidden = true;
  env.doc.dispatchEvent({ type: 'visibilitychange' });
  assert.equal(wrap().classList.contains('return-veiled'), false);

  env.doc.hidden = false;
  env.doc.dispatchEvent({ type: 'visibilitychange' });
  assert.equal(wrap().classList.contains('return-veiled'), true);
  bundle.clearReturnVeil('no_refresh');
  assert.equal(wrap().classList.contains('return-veiled'), false);
});
