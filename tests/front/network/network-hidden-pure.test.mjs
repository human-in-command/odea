import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  RETURN_VEIL_STATES,
  RETURN_VEIL_TIMEOUT_MS,
  createNetworkHiddenState,
  createReturnVeil,
  networkIsBackground,
  nextReturnVeilState,
  planNetworkLoad,
  takeNetworkCatchUp,
} from '../../../web/js/network/network-hidden-pure.ts';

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

function fakeTimers() {
  let nextId = 1;
  const active = new Map();
  return {
    setTimeout(fn, ms) {
      const id = nextId++;
      active.set(id, { fn, ms });
      return id;
    },
    clearTimeout(id) {
      active.delete(id);
    },
    fireAll() {
      for (const [id, entry] of [...active.entries()]) {
        active.delete(id);
        entry.fn();
      }
    },
    active,
  };
}

test('return veil: closed list of states and non-veiled first visit', () => {
  assert.deepEqual(RETURN_VEIL_STATES, ['idle', 'armed', 'veiled']);
  assert.equal(nextReturnVeilState('idle', 'return', { hasScene: true, blocked: false }), 'idle');
  assert.equal(nextReturnVeilState('idle', 'leave', { hasScene: false, blocked: false }), 'idle');
  assert.equal(nextReturnVeilState('idle', 'leave', { hasScene: true, blocked: true }), 'idle');
});

test('return veil: arms on leave with a scene, veils on return, and reveals on fresh update', () => {
  const timers = fakeTimers();
  const seen = [];
  const veil = createReturnVeil({
    setTimeout: timers.setTimeout,
    clearTimeout: timers.clearTimeout,
    onChange: (s) => seen.push(s),
  });

  assert.equal(veil.send('leave', { hasScene: true, blocked: false }), 'armed');
  assert.equal(timers.active.size, 0);
  assert.equal(veil.send('return', { hasScene: true, blocked: false }), 'veiled');
  assert.equal(timers.active.size, 1);
  assert.equal([...timers.active.values()][0].ms, RETURN_VEIL_TIMEOUT_MS);

  assert.equal(veil.send('updated'), 'idle');
  assert.equal(timers.active.size, 0);
  assert.deepEqual(seen, ['armed', 'veiled', 'idle']);
});

test('return veil: lifts immediately on no_refresh, failed, or blocked exits', () => {
  for (const exit of ['no_refresh', 'failed', 'blocked']) {
    const timers = fakeTimers();
    const veil = createReturnVeil({
      setTimeout: timers.setTimeout,
      clearTimeout: timers.clearTimeout,
      onChange: () => {},
    });
    assert.equal(veil.send('leave', { hasScene: true, blocked: false }), 'armed');
    assert.equal(veil.send('return', { hasScene: true, blocked: false }), 'veiled');
    assert.equal(veil.send(exit), 'idle');
    assert.equal(timers.active.size, 0, `${exit} disarms safety timer`);
  }
});

test('return veil: does not veil when blocked on return (Partition, sceneHidden, or notice)', () => {
  const timers = fakeTimers();
  const veil = createReturnVeil({
    setTimeout: timers.setTimeout,
    clearTimeout: timers.clearTimeout,
    onChange: () => {},
  });
  assert.equal(veil.send('leave', { hasScene: true, blocked: false }), 'armed');
  assert.equal(veil.send('return', { hasScene: true, blocked: true }), 'idle');
  assert.equal(timers.active.size, 0);
});

test('return veil: safety timeout fallback guarantees the veil never stays stuck', () => {
  const timers = fakeTimers();
  const seen = [];
  const veil = createReturnVeil({
    setTimeout: timers.setTimeout,
    clearTimeout: timers.clearTimeout,
    onChange: (s) => seen.push(s),
  });
  veil.send('leave', { hasScene: true, blocked: false });
  veil.send('return', { hasScene: true, blocked: false });
  assert.equal(veil.state(), 'veiled');
  timers.fireAll();
  assert.equal(veil.state(), 'idle');
  assert.deepEqual(seen, ['armed', 'veiled', 'idle']);
});

test('return veil: leaving again while veiled re-arms and disarms the active timer', () => {
  const timers = fakeTimers();
  const veil = createReturnVeil({
    setTimeout: timers.setTimeout,
    clearTimeout: timers.clearTimeout,
    onChange: () => {},
  });
  veil.send('leave', { hasScene: true, blocked: false });
  veil.send('return', { hasScene: true, blocked: false });
  assert.equal(timers.active.size, 1);
  assert.equal(veil.send('leave', { hasScene: true, blocked: false }), 'armed');
  assert.equal(timers.active.size, 0);
  assert.equal(veil.send('return', { hasScene: true, blocked: false }), 'veiled');
  assert.equal(timers.active.size, 1);
});
