
import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const { mobileB2NodeIncluded, nextHostResize } = await import(STATIC + 'js/network/network-framing-pure.js');

test('nextHostResize ignores 0x0 hidden host and unchanged sizes', () => {
  assert.deepEqual(nextHostResize(null, 0, 0, { w: 800, h: 500 }), { apply: false, reframe: false, size: null });
  assert.deepEqual(nextHostResize(null, 800, 0, { w: 800, h: 500 }), { apply: false, reframe: false, size: null });
  assert.deepEqual(nextHostResize({ w: 800, h: 500 }, 800, 500, { w: 800, h: 500 }),
    { apply: false, reframe: false, size: null });
});

test('nextHostResize skips reframe on first matching init size and reframes on real size changes', () => {
  assert.deepEqual(nextHostResize(null, 800, 500, { w: 800, h: 500 }),
    { apply: true, reframe: false, size: { w: 800, h: 500 } });
  assert.deepEqual(nextHostResize({ w: 800, h: 500 }, 1024, 640, { w: 800, h: 500 }),
    { apply: true, reframe: true, size: { w: 1024, h: 640 } });
  assert.deepEqual(nextHostResize(null, 1024, 640, { w: 800, h: 500 }),
    { apply: true, reframe: true, size: { w: 1024, h: 640 } });
});

test('mobileB2NodeIncluded tightens mobile (< 600 px) framing to home islands and myCircleR', () => {
  const b2 = { myCircleR: 220 };
  const item = (over) => ({ x: 0, z: 0, peer: false, hasSession: false, mineSession: true, isThread: false, inHome: false, ...over });
  const mine = item({ x: 120, hasSession: true, inHome: true });
  const ext = item({ x: 340, hasSession: true, mineSession: false, inHome: false });
  const lent = item({ x: 320, z: 40, hasSession: true, mineSession: true, inHome: false });
  const peer = item({ x: 330, peer: true });
  const bridgeThread = item({ x: 232, isThread: true });
  const localThread = item({ x: 80, isThread: true });
  const me = item({});

  assert.equal(mobileB2NodeIncluded(mine, b2, 390, true), true);
  assert.equal(mobileB2NodeIncluded(me, b2, 390, true), true);
  assert.equal(mobileB2NodeIncluded(localThread, b2, 390, true), true);
  assert.equal(mobileB2NodeIncluded(ext, b2, 390, true), false);
  assert.equal(mobileB2NodeIncluded(lent, b2, 390, true), false);
  assert.equal(mobileB2NodeIncluded(peer, b2, 390, true), false);
  assert.equal(mobileB2NodeIncluded(bridgeThread, b2, 390, true), false);
  assert.equal(mobileB2NodeIncluded(ext, b2, 1440, true), true);
});

test('initGraph observes #scene with ResizeObserver, ignores 0x0, and reframes without overriding userMoved', async () => {
  const env = installFakeDom();
  const savedSetTimeout = globalThis.setTimeout;
  const savedClearTimeout = globalThis.clearTimeout;
  const timers = [];
  let nextTimerId = 1;
  globalThis.setTimeout = (fn, ms) => {
    const id = nextTimerId++;
    timers.push({ id, fn, ms, cleared: false });
    return id;
  };
  globalThis.clearTimeout = (id) => {
    const entry = timers.find((t) => t.id === id);
    if (entry) entry.cleared = true;
  };

  try {
    const dom = env.mountNetworkDom();
    dom.scene.clientWidth = 800;
    dom.scene.clientHeight = 500;
    const { vendor, state } = createFakeVendor3D();
    env.win.AgoraVendor3D = vendor;

    const { initGraph } = await import(STATIC + 'js/network/network-init.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    setAppLanguage('en');

    graph.G = null;
    graph.hostSize = null;
    initGraph(() => {});

    const observer = env.resizeObservers.find((o) => o.targets.includes(dom.scene));
    assert.ok(observer, 'a ResizeObserver observes the scene host');

    state.widths.length = 0;
    state.heights.length = 0;
    dom.scene.clientWidth = 0;
    dom.scene.clientHeight = 0;
    observer.trigger();
    assert.deepEqual(state.widths, [], '0 x 0 host writes no width');
    assert.deepEqual(state.heights, [], '0 x 0 host writes no height');

    dom.scene.clientWidth = 1024;
    dom.scene.clientHeight = 640;
    graph.nodes.set('s:a', { id: 's:a', x: 0, y: 0, z: 0 });
    graph.userMoved = true;
    state.cameraCalls.length = 0;
    timers.length = 0;
    observer.trigger();

    assert.deepEqual(state.widths, [1024]);
    assert.deepEqual(state.heights, [640]);
    const fitTimer = timers.find((t) => !t.cleared && t.ms === 250);
    assert.ok(fitTimer, 'reframe timer is scheduled after resize');
    fitTimer.fn();
    assert.equal(state.cameraCalls.length, 0, 'non-forced reframe respects userMoved = true');

    let projUpdates = 0;
    state.camera.aspect = 390 / 844;
    state.camera.updateProjectionMatrix = () => { projUpdates += 1; };
    dom.scene.clientWidth = 360;
    dom.scene.clientHeight = 398;
    const { frameView } = await import(STATIC + 'js/network/network-frame.js');
    frameView(true, 0);
    assert.ok(Math.abs(state.camera.aspect - 360 / 398) < 1e-6);
    assert.equal(projUpdates, 1);
  } finally {
    globalThis.setTimeout = savedSetTimeout;
    globalThis.clearTimeout = savedClearTimeout;
    env.restore();
  }
});
