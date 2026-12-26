import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  createNetworkHiddenState, networkIsBackground, planNetworkLoad, takeNetworkCatchUp,
} from '../../../web/js/network/network-hidden-pure.js';

test('background is the document tab hidden or the app container hidden', () => {
  assert.equal(networkIsBackground(false, false), false);
  assert.equal(networkIsBackground(true, false), true);
  assert.equal(networkIsBackground(false, true), true);
  assert.equal(networkIsBackground(true, true), true);
});

test('a visible load runs at once, is timestamped, and clears any pending deferral', () => {
  const st = createNetworkHiddenState();
  assert.equal(planNetworkLoad(st, true, 1000), 'defer');
  assert.equal(planNetworkLoad(st, false, 2000), 'load');
  assert.equal(st.pending, false);
  assert.equal(st.lastFetchAt, 2000);
});

test('a hidden burst defers every load and keeps a single pending catch-up', () => {
  const st = createNetworkHiddenState();
  for (let i = 0; i < 30; i++) assert.equal(planNetworkLoad(st, true, 1000 + i), 'defer');
  assert.equal(st.pending, true);
  assert.equal(st.lastFetchAt, null);
});

test('returning to the tab fires exactly one catch-up when updates arrived while hidden', () => {
  const st = createNetworkHiddenState();
  assert.equal(planNetworkLoad(st, false, 0), 'load');
  assert.equal(planNetworkLoad(st, true, 60000), 'defer');
  assert.equal(planNetworkLoad(st, true, 120000), 'defer');
  const input = { isBackground: false, networkActive: true, visibleAtMs: 180000 };
  assert.equal(takeNetworkCatchUp(st, input), true);
  assert.equal(takeNetworkCatchUp(st, input), false);
});

test('no catch-up fires on return when nothing arrived while hidden', () => {
  const st = createNetworkHiddenState();
  assert.equal(planNetworkLoad(st, false, 0), 'load');
  assert.equal(takeNetworkCatchUp(st, { isBackground: false, networkActive: true, visibleAtMs: 60000 }), false);
});

test('a load already started on return counts as the catch-up and is not doubled', () => {
  const st = createNetworkHiddenState();
  assert.equal(planNetworkLoad(st, true, 1000), 'defer');
  assert.equal(planNetworkLoad(st, false, 5000), 'load');
  const st2 = createNetworkHiddenState();
  assert.equal(planNetworkLoad(st2, true, 1000), 'defer');
  st2.lastFetchAt = 5000;
  assert.equal(takeNetworkCatchUp(st2, { isBackground: false, networkActive: true, visibleAtMs: 5000 }), false);
  assert.equal(st.pending, false);
});

test('the catch-up stays pending while still in the background', () => {
  const st = createNetworkHiddenState();
  assert.equal(planNetworkLoad(st, true, 1000), 'defer');
  assert.equal(takeNetworkCatchUp(st, { isBackground: true, networkActive: true, visibleAtMs: 2000 }), false);
  assert.equal(st.pending, true);
  assert.equal(takeNetworkCatchUp(st, { isBackground: false, networkActive: true, visibleAtMs: 3000 }), true);
});

test('returning on another view consumes the deferral without a Network catch-up', () => {
  const st = createNetworkHiddenState();
  assert.equal(planNetworkLoad(st, true, 1000), 'defer');
  assert.equal(takeNetworkCatchUp(st, { isBackground: false, networkActive: false, visibleAtMs: 2000 }), false);
  assert.equal(st.pending, false);
  assert.equal(takeNetworkCatchUp(st, { isBackground: false, networkActive: true, visibleAtMs: 3000 }), false);
});
