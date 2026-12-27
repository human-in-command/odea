import assert from 'node:assert/strict';
import test from 'node:test';

import {
  NETWORK_OPEN_STALL_MS,
  createNetworkOpenTracker,
} from '../../../web/js/network/network-open-telemetry-pure.js';

function createFakeTimers() {
  let clockMs = 1000;
  let nextId = 1;
  /** @type {Map<number, { fn: () => void, at: number }>} */
  const scheduled = new Map();

  return {
    nowMs: () => clockMs,
    /** @param {() => void} fn @param {number} ms */
    setTimeout: (fn, ms) => {
      const id = nextId++;
      scheduled.set(id, { fn, at: clockMs + ms });
      return id;
    },
    /** @param {unknown} id */
    clearTimeout: (id) => {
      if (typeof id === 'number') scheduled.delete(id);
    },
    /** @param {number} ms */
    advanceBy: (ms) => {
      const target = clockMs + ms;
      while (true) {
        let earliestId = null;
        let earliestAt = Infinity;
        for (const [id, item] of scheduled.entries()) {
          if (item.at <= target && item.at < earliestAt) {
            earliestAt = item.at;
            earliestId = id;
          }
        }
        if (earliestId === null) break;
        const item = scheduled.get(earliestId);
        scheduled.delete(earliestId);
        clockMs = earliestAt;
        if (item) item.fn();
      }
      clockMs = target;
    },
    pendingCount: () => scheduled.size,
  };
}

test('normal opening records one network_open entry and ignores subsequent refreshes', () => {
  const timers = createFakeTimers();
  /** @type {Array<{ kind: string, step: string, durationMs: number, details: string }>} */
  const events = [];
  const tracker = createNetworkOpenTracker({
    ...timers,
    onEvent: (ev) => events.push(ev),
  });

  tracker.open({ hidden: false });
  timers.advanceBy(45);
  assert.equal(tracker.stepTo('data_received'), null);
  timers.advanceBy(60);
  assert.equal(tracker.stepTo('library_ready'), null);
  timers.advanceBy(20);
  assert.equal(tracker.stepTo('scene_created'), null);
  timers.advanceBy(25);
  const done = tracker.stepTo('first_image');
  assert.deepEqual(done, {
    kind: 'network_open',
    step: 'first_image',
    durationMs: 150,
    details: 'data_received=45ms library_ready=105ms scene_created=125ms first_image=150ms',
  });
  assert.equal(timers.pendingCount(), 0);

  tracker.open({ hidden: false });
  assert.equal(tracker.stepTo('data_received'), null);
  assert.equal(tracker.stepTo('first_image'), null);
  timers.advanceBy(10000);
  assert.equal(events.length, 1);

  tracker.leave();
  tracker.open({ hidden: false });
  timers.advanceBy(30);
  tracker.stepTo('first_tracks');
  assert.equal(events.length, 2);
  assert.deepEqual(events[1], {
    kind: 'network_open',
    step: 'first_tracks',
    durationMs: 30,
    details: 'first_tracks=30ms',
  });
});

test('late library triggers network_open_stalled at data_received after 5s', () => {
  const timers = createFakeTimers();
  /** @type {Array<{ kind: string, step: string, durationMs: number, details: string }>} */
  const events = [];
  const tracker = createNetworkOpenTracker({
    ...timers,
    onEvent: (ev) => events.push(ev),
  });

  tracker.open({ hidden: false });
  timers.advanceBy(120);
  tracker.stepTo('data_received');

  timers.advanceBy(NETWORK_OPEN_STALL_MS - 121);
  assert.equal(events.length, 0);

  timers.advanceBy(1);
  assert.equal(events.length, 1);
  assert.deepEqual(events[0], {
    kind: 'network_open_stalled',
    step: 'data_received',
    durationMs: NETWORK_OPEN_STALL_MS,
    details: 'data_received=120ms',
  });

  tracker.stepTo('library_ready');
  tracker.stepTo('first_image');
  assert.equal(events.length, 1);
});

test('tab hidden then shown never counts hidden time and restarts the 5s clock', () => {
  const timers = createFakeTimers();
  /** @type {Array<{ kind: string, step: string, durationMs: number, details: string }>} */
  const events = [];
  const tracker = createNetworkOpenTracker({
    ...timers,
    onEvent: (ev) => events.push(ev),
  });

  tracker.open({ hidden: false });
  timers.advanceBy(1000);
  tracker.stepTo('data_received');

  tracker.setHidden(true);
  assert.equal(timers.pendingCount(), 0);
  timers.advanceBy(60000);
  assert.equal(events.length, 0);

  tracker.setHidden(false);
  assert.equal(timers.pendingCount(), 1);
  timers.advanceBy(4999);
  assert.equal(events.length, 0);
  timers.advanceBy(1);
  assert.equal(events.length, 1);
  assert.deepEqual(events[0], {
    kind: 'network_open_stalled',
    step: 'data_received',
    durationMs: NETWORK_OPEN_STALL_MS,
    details: 'data_received',
  });
});

test('frame that never comes stalls at scene_created via timer', () => {
  const timers = createFakeTimers();
  /** @type {Array<{ kind: string, step: string, durationMs: number, details: string }>} */
  const events = [];
  const tracker = createNetworkOpenTracker({
    ...timers,
    onEvent: (ev) => events.push(ev),
  });

  tracker.open({ hidden: false });
  timers.advanceBy(50);
  tracker.stepTo('data_received');
  timers.advanceBy(50);
  tracker.stepTo('library_ready');
  timers.advanceBy(50);
  tracker.stepTo('scene_created');

  timers.advanceBy(NETWORK_OPEN_STALL_MS - 150);
  assert.equal(events.length, 1);
  assert.deepEqual(events[0], {
    kind: 'network_open_stalled',
    step: 'scene_created',
    durationMs: NETWORK_OPEN_STALL_MS,
    details: 'data_received=50ms library_ready=100ms scene_created=150ms',
  });
});

test('view left before the end cancels timer and emits nothing', () => {
  const timers = createFakeTimers();
  /** @type {Array<{ kind: string, step: string, durationMs: number, details: string }>} */
  const events = [];
  const tracker = createNetworkOpenTracker({
    ...timers,
    onEvent: (ev) => events.push(ev),
  });

  tracker.open({ hidden: false });
  timers.advanceBy(200);
  tracker.stepTo('data_received');
  tracker.leave();
  assert.equal(timers.pendingCount(), 0);

  timers.advanceBy(10000);
  assert.equal(events.length, 0);
});
