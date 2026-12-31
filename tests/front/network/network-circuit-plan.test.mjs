import test from 'node:test';
import assert from 'node:assert/strict';
import { answerApplies, planDecision } from '../../../web/js/network/network-circuit-plan-pure.ts';
import { g5Model } from '../../../web/js/network/network-g5-window-pure.ts';
import { circuitPlanKey, peekCircuitPlan, provideCircuitPlan, searchCircuitPlan } from '../../../web/js/network/network-g5-layout-pure.ts';

const asked = (key, at) => ({ key, at });

test('a cached plan is ready, whatever the worker', () => {
  assert.deepEqual(planDecision('k', true, true, asked(null, 0), 0, 8000), { status: 'ready', ask: false, drop: false });
  assert.deepEqual(planDecision('k', true, false, asked(null, 0), 0, 8000), { status: 'ready', ask: false, drop: false });
});

test('without a worker the local search runs', () => {
  assert.deepEqual(planDecision('k', false, false, asked(null, 0), 0, 8000), { status: 'sync', ask: false, drop: false });
});

test('a new key starts one search and the main thread defers', () => {
  assert.deepEqual(planDecision('k', false, true, asked(null, 0), 100, 8000), { status: 'defer', ask: true, drop: false });
});

test('the same key in flight defers without asking again', () => {
  assert.deepEqual(planDecision('k', false, true, asked('k', 100), 200, 8000), { status: 'defer', ask: false, drop: false });
});

test('a changed key replaces the in-flight search: one calculation at a time', () => {
  assert.deepEqual(planDecision('k2', false, true, asked('k', 100), 200, 8000), { status: 'defer', ask: true, drop: false });
});

test('a search that took too long falls back to the local search', () => {
  assert.deepEqual(planDecision('k', false, true, asked('k', 100), 100 + 8000, 8000), { status: 'defer', ask: false, drop: false });
  assert.deepEqual(planDecision('k', false, true, asked('k', 100), 100 + 8001, 8000), { status: 'sync', ask: false, drop: true });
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
