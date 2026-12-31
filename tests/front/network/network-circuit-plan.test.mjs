import test from 'node:test';
import assert from 'node:assert/strict';
import { answerApplies, cleared, nextAsked, planDecision } from '../../../web/js/network/network-circuit-plan-pure.ts';
import { g5Model } from '../../../web/js/network/network-g5-window-pure.ts';
import { circuitPlanKey, peekCircuitPlan, provideCircuitPlan, searchCircuitPlan } from '../../../web/js/network/network-g5-layout-pure.ts';

const asked = (key, at, timeouts = 0) => ({ key, at, timeouts });

test('a cached plan is ready, whatever the worker', () => {
  assert.deepEqual(planDecision('k', true, true, asked(null, 0), 0, 8000), { status: 'ready', ask: false, drop: null, timedOut: false });
  assert.deepEqual(planDecision('k', true, false, asked(null, 0), 0, 8000), { status: 'ready', ask: false, drop: null, timedOut: false });
});

test('without a worker the local search runs', () => {
  assert.deepEqual(planDecision('k', false, false, asked(null, 0), 0, 8000), { status: 'sync', ask: false, drop: null, timedOut: false });
});

test('a new key starts one search and the main thread defers', () => {
  assert.deepEqual(planDecision('k', false, true, asked(null, 0), 100, 8000), { status: 'defer', ask: true, drop: 'restart', timedOut: false });
});

test('the same key in flight defers without asking again', () => {
  assert.deepEqual(planDecision('k', false, true, asked('k', 100), 200, 8000), { status: 'defer', ask: false, drop: null, timedOut: false });
  assert.deepEqual(planDecision('k', false, true, asked('k', 100), 100 + 8000, 8000), { status: 'defer', ask: false, drop: null, timedOut: false });
});

test('a changed key replaces the in-flight search: one calculation at a time', () => {
  assert.deepEqual(planDecision('k2', false, true, asked('k', 100), 200, 8000), { status: 'defer', ask: true, drop: 'restart', timedOut: false });
});

test('a first exceeded deadline restarts with a fresh worker, same key', () => {
  assert.deepEqual(planDecision('k', false, true, asked('k', 100), 100 + 8001, 8000), { status: 'defer', ask: true, drop: 'restart', timedOut: true });
});

test('two exceeded deadlines in a row fall back to the local search for good', () => {
  assert.deepEqual(planDecision('k', false, true, asked('k', 100, 1), 100 + 8001, 8000), { status: 'sync', ask: false, drop: 'abandon', timedOut: true });
});

test('the consecutive count survives a key change and resets on an answer', () => {
  const timedOut = nextAsked(asked('k', 100), 'k', 200, true);
  assert.deepEqual(timedOut, { key: 'k', at: 200, timeouts: 1 });
  const replaced = nextAsked(timedOut, 'k2', 300, false);
  assert.deepEqual(replaced, { key: 'k2', at: 300, timeouts: 1 });
  assert.deepEqual(planDecision('k2', false, true, replaced, 300 + 8001, 8000), { status: 'sync', ask: false, drop: 'abandon', timedOut: true });
  const answered = cleared();
  assert.deepEqual(answered, { key: null, at: 0, timeouts: 0 });
  const fresh = nextAsked(answered, 'k3', 400, false);
  assert.deepEqual(fresh, { key: 'k3', at: 400, timeouts: 0 });
  assert.deepEqual(planDecision('k3', false, true, fresh, 400 + 8001, 8000), { status: 'defer', ask: true, drop: 'restart', timedOut: true });
});

test('only the answer to the latest ask applies', () => {
  assert.equal(answerApplies('k', asked('k', 100)), true);
  assert.equal(answerApplies('k0', asked('k', 100)), false);
  assert.equal(answerApplies('k', asked(null, 0)), false);
});

test('a plan searched elsewhere is cached under its key and read back', () => {
  const entry = { sessions: [{ id: 'p1', repo: 'plan-probe', chain: 'x1', code: 'c1' }], threads: [], humans: [] };
  const settings = { nets: [], replay: false };
  const m = g5Model(entry, settings);
  const key = circuitPlanKey(m);
  assert.equal(peekCircuitPlan(key), null);
  const made = searchCircuitPlan(m);
  provideCircuitPlan(key, made);
  assert.equal(peekCircuitPlan(key), made);
});
