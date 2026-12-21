// Unit and behavior tests for Network scene resizing: pure decision (`nextHostResize`)
// and live `ResizeObserver` wiring in `network-init.js` (ignoring 0x0 hidden hosts,
// resizing G on real changes, and reframing without overriding user camera control).
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-resize.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const { nextHostResize } = await import(STATIC + 'js/network/network-framing-pure.js');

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
    graph.tailleHote = null;
    initGraph(() => {});

    const observer = env.resizeObservers.find((o) => o.targets.includes(dom.scene));
    assert.ok(observer, 'a ResizeObserver observes the scene host');

    // Hidden area (0 x 0): writes nothing
    state.widths.length = 0;
    state.heights.length = 0;
    dom.scene.clientWidth = 0;
    dom.scene.clientHeight = 0;
    observer.trigger();
    assert.deepEqual(state.widths, [], '0 x 0 host writes no width');
    assert.deepEqual(state.heights, [], '0 x 0 host writes no height');

    // Real resize: updates G dimensions and schedules non-forced reframe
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
  } finally {
    globalThis.setTimeout = savedSetTimeout;
    globalThis.clearTimeout = savedClearTimeout;
    env.restore();
  }
});
