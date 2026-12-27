import test from 'node:test';
import assert from 'node:assert/strict';

import {
  createHiddenStreamTracker,
  createRereadGate,
  REREAD_MIN_GAP_MS,
  shouldDeferStreamChange,
} from '../../../web/js/core/change-pure.js';

const streamScope = { threads: true, pourtoi: true, sessions: true, network: true, thread: null, stream: true };
const userScope = { threads: true, pourtoi: true, sessions: true, network: true, thread: null };

test('shouldDeferStreamChange defers only stream-originated changes when hidden', () => {
  assert.equal(shouldDeferStreamChange(streamScope, true), true);
  assert.equal(shouldDeferStreamChange(streamScope, false), false);
  assert.equal(shouldDeferStreamChange(userScope, true), false);
  assert.equal(shouldDeferStreamChange(null, true), false);
  assert.equal(shouldDeferStreamChange(undefined, true), false);
});

test('createHiddenStreamTracker records deferred stream keys and replays only uncovered ones once', () => {
  const tracker = createHiddenStreamTracker();
  assert.equal(tracker.hasDeferred(), false);

  assert.equal(tracker.recordIfDeferred('liste', userScope, true), false);
  assert.equal(tracker.hasDeferred(), false);

  assert.equal(tracker.recordIfDeferred('liste', streamScope, true), true);
  assert.equal(tracker.recordIfDeferred('sessions', streamScope, true), true);
  assert.equal(tracker.recordIfDeferred('document', streamScope, true), true);
  assert.equal(tracker.hasDeferred(), true);

  const uncovered = tracker.consumeDeferred(['pourtoi', 'fil', 'liste', 'sessions', 'consommation', 'reseau']);
  assert.deepEqual(uncovered, ['document']);
  assert.equal(tracker.hasDeferred(), false);
  assert.deepEqual(tracker.consumeDeferred([]), []);
});

test('createRereadGate cancels pending storm timer when deferred and avoids duplicate after noteExternalRun', async () => {
  let runs = 0;
  let hidden = false;
  let now = 1000;
  let nextId = 1;
  const timers = new Map();
  const cleared = [];

  const gate = createRereadGate({
    run: () => { runs += 1; },
    now: () => now,
    setTimer: (fn, ms) => {
      const id = nextId++;
      timers.set(id, { fn, ms });
      return id;
    },
    clearTimer: (id) => {
      const numId = Number(id);
      cleared.push(numId);
      timers.delete(numId);
    },
    deferred: () => hidden,
  });

  await gate.request(streamScope);
  assert.equal(runs, 1);

  now += 500;
  gate.request(streamScope);
  assert.equal(timers.size, 1);
  const scheduledId = [...timers.keys()][0];

  hidden = true;
  gate.request(streamScope);
  assert.equal(timers.size, 0);
  assert.deepEqual(cleared, [scheduledId]);
  assert.equal(gate.hasDeferred(), true);
  assert.equal(runs, 1);

  await gate.request(userScope);
  assert.equal(runs, 2);
  assert.equal(gate.hasDeferred(), false);

  hidden = true;
  gate.request(streamScope);
  assert.equal(gate.hasDeferred(), true);

  hidden = false;
  now += 1000;
  gate.noteExternalRun();
  assert.equal(gate.hasDeferred(), false);

  now += 100;
  gate.request(streamScope);
  assert.equal(runs, 2);
  assert.equal(timers.size, 1);
  assert.equal([...timers.values()][0].ms, REREAD_MIN_GAP_MS - 100);
});
