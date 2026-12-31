import assert from 'node:assert/strict';
import test from 'node:test';

import {
  NETWORK_REDRAW_CAUSES,
  NETWORK_REDRAW_COALESCE_MS,
  NETWORK_REDRAW_MAX_PER_WINDOW,
  NETWORK_REDRAW_MIN_INTERVAL_MS,
  NETWORK_REDRAW_STEPS,
  NETWORK_REDRAW_VIEWS,
  NETWORK_REDRAW_WINDOW_MS,
  createNetworkRedrawTracker,
  formatRedrawDetail,
} from '../../../web/js/network/network-redraw-telemetry-pure.ts';

function createFakeTimers() {
  let clockMs = 1000;
  let nextId = 1;
  const scheduled = new Map();

  return {
    nowMs: () => clockMs,
    setTimeout: (fn, ms) => {
      const id = nextId++;
      scheduled.set(id, { fn, at: clockMs + ms });
      return id;
    },
    clearTimeout: (id) => {
      if (typeof id === 'number') scheduled.delete(id);
    },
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

test('accepts all 6 steps, all 6 causes, and both views with compact detail', () => {
  const timers = createFakeTimers();
  const events = [];
  const tracker = createNetworkRedrawTracker({
    ...timers,
    minIntervalMs: 0,
    onEvent: (ev) => events.push(ev),
  });
  tracker.enter({ hidden: false });

  for (let i = 0; i < NETWORK_REDRAW_STEPS.length; i++) {
    const step = NETWORK_REDRAW_STEPS[i];
    const cause = NETWORK_REDRAW_CAUSES[i % NETWORK_REDRAW_CAUSES.length];
    const view = NETWORK_REDRAW_VIEWS[i % NETWORK_REDRAW_VIEWS.length];
    const ev = tracker.record({
      step,
      cause,
      view,
      moved: i + 1,
      nodes: (i + 1) * 5,
      durationMs: 12.34,
    });
    assert.deepEqual(ev, {
      kind: 'network_redraw',
      step,
      cause,
      view,
      moved: i + 1,
      nodes: (i + 1) * 5,
      durationMs: 12.3,
      detail: `cause=${cause} moved=${i + 1} nodes=${(i + 1) * 5} view=${view}`,
    });
  }
  assert.equal(events.length, 6);
  assert.equal(formatRedrawDetail({ cause: 'live_overview', moved: -3, nodes: Number.NaN, view: 'circuit' }),
    'cause=live_overview moved=0 nodes=0 view=circuit');
});

test('the points placed and the longest way are told when known, and a merge keeps the highest of each', () => {
  const timers = createFakeTimers(), events = [];
  const tracker = createNetworkRedrawTracker({ ...timers, onEvent: (ev) => events.push(ev.detail) });
  tracker.enter({ hidden: false });
  const record = (counts) => tracker.record({ step: 'layout_recompute', cause: 'live_overview', view: 'circuit', nodes: 9, ...counts });
  record({ moved: 0, placed: 2, maxTravel: 0 });
  record({ moved: 3, placed: 0, maxTravel: 12.34 });
  record({ moved: 1, placed: 4, maxTravel: 170.04 });
  timers.advanceBy(NETWORK_REDRAW_MIN_INTERVAL_MS);
  assert.deepEqual(events, [
    'cause=live_overview moved=0 placed=2 max_travel=0 nodes=9 view=circuit',
    'cause=live_overview moved=3 placed=4 max_travel=170 nodes=9 view=circuit',
  ]);
});

test('rejects unknown step, cause, or view', () => {
  const timers = createFakeTimers();
  const events = [];
  const tracker = createNetworkRedrawTracker({
    ...timers,
    onEvent: (ev) => events.push(ev),
  });
  tracker.enter({ hidden: false });

  assert.equal(tracker.record({ step: 'unknown_step', cause: 'live_overview', view: 'circuit' }), null);
  assert.equal(tracker.record({ step: 'graph_rebuild', cause: 'unknown_cause', view: 'circuit' }), null);
  assert.equal(tracker.record({ step: 'graph_rebuild', cause: 'live_overview', view: 'unknown_view' }), null);
  assert.equal(events.length, 0);
  assert.equal(timers.pendingCount(), 0);
});

test('suppresses recording when inactive or hidden and cancels pending timers', () => {
  const timers = createFakeTimers();
  const events = [];
  const tracker = createNetworkRedrawTracker({
    ...timers,
    onEvent: (ev) => events.push(ev),
  });

  assert.equal(tracker.record({ step: 'graph_rebuild', cause: 'live_overview', view: 'circuit', moved: 3, nodes: 8 }), null);

  tracker.enter({ hidden: true });
  assert.equal(tracker.record({ step: 'graph_rebuild', cause: 'live_overview', view: 'circuit', moved: 3, nodes: 8 }), null);

  tracker.setHidden(false);
  assert.ok(tracker.record({ step: 'layout_recompute', cause: 'activity_change', view: 'circuit', moved: 2, nodes: 10 }));
  assert.equal(tracker.record({ step: 'layout_recompute', cause: 'tidy_timer', view: 'circuit', moved: 4, nodes: 10 }), null);
  assert.equal(timers.pendingCount(), 1);

  tracker.setHidden(true);
  assert.equal(timers.pendingCount(), 0);
  timers.advanceBy(NETWORK_REDRAW_MIN_INTERVAL_MS * 2);
  assert.equal(events.length, 1);

  tracker.setHidden(false);
  assert.ok(tracker.record({ step: 'camera_reframe', cause: 'tab_return', view: 'circuit', moved: 1, nodes: 10 }));
  assert.equal(tracker.record({ step: 'camera_reframe', cause: 'filter_or_period', view: 'circuit', moved: 1, nodes: 10 }), null);
  assert.equal(timers.pendingCount(), 1);

  tracker.leave();
  assert.equal(timers.pendingCount(), 0);
  timers.advanceBy(NETWORK_REDRAW_MIN_INTERVAL_MS * 2);
  assert.equal(events.length, 2);
});

test('coalesces and rate-limits bursts per step', () => {
  const timers = createFakeTimers();
  const events = [];
  const tracker = createNetworkRedrawTracker({
    ...timers,
    onEvent: (ev) => events.push(ev),
  });
  tracker.enter({ hidden: false });

  const first = tracker.record({
    step: 'layout_recompute',
    cause: 'live_overview',
    view: 'circuit',
    moved: 2,
    nodes: 12,
    durationMs: 4.2,
  });
  assert.ok(first);
  assert.equal(events.length, 1);

  for (let i = 0; i < 10; i++) {
    timers.advanceBy(20);
    assert.equal(tracker.record({
      step: 'layout_recompute',
      cause: 'tidy_timer',
      view: 'circuit',
      moved: i + 3,
      nodes: 14,
      durationMs: 8.7,
    }), null);
  }
  assert.equal(timers.pendingCount(), 1);
  assert.equal(events.length, 1);

  timers.advanceBy(Math.max(NETWORK_REDRAW_COALESCE_MS, NETWORK_REDRAW_MIN_INTERVAL_MS));
  assert.equal(timers.pendingCount(), 0);
  assert.equal(events.length, 2);
  assert.deepEqual(events[1], {
    kind: 'network_redraw',
    step: 'layout_recompute',
    cause: 'tidy_timer',
    view: 'circuit',
    moved: 12,
    nodes: 14,
    durationMs: 8.7,
    detail: 'cause=tidy_timer moved=12 nodes=14 view=circuit',
  });
});

test('bounds multi-step burst storm with sliding-window cap and resumes after window elapses', () => {
  const timers = createFakeTimers();
  const events = [];
  const tracker = createNetworkRedrawTracker({
    ...timers,
    minIntervalMs: 100,
    coalesceMs: 50,
    maxPerWindow: 4,
    windowMs: 1000,
    onEvent: (ev) => events.push(ev),
  });
  tracker.enter({ hidden: false });

  for (let round = 0; round < 3; round++) {
    for (const step of NETWORK_REDRAW_STEPS) {
      tracker.record({ step, cause: 'live_overview', view: 'circuit', moved: 1, nodes: 5 });
    }
    timers.advanceBy(150);
  }
  assert.equal(events.length, 4);

  timers.advanceBy(1000);
  assert.ok(events.length <= 4);
  const countBeforeResume = events.length;
  assert.ok(tracker.record({ step: 'graph_rebuild', cause: 'live_overview', view: 'circuit', moved: 2, nodes: 6 }));
  assert.equal(events.length, countBeforeResume + 1);
  assert.ok(NETWORK_REDRAW_MAX_PER_WINDOW > 0 && NETWORK_REDRAW_WINDOW_MS > 0);
});
