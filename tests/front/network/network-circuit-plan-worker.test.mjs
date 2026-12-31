import test from 'node:test';
import assert from 'node:assert/strict';

const heard = {}, posted = [];
Object.assign(globalThis, {
  WorkerGlobalScope: Object,
  addEventListener: (type, fn) => { heard[type] = fn; },
  postMessage: (data) => posted.push(data),
});

await import(new URL('../../../web/js/network/network-circuit-worker.ts', import.meta.url));

const { g5Model } = await import('../../../web/js/network/network-g5-window-pure.ts');
const { circuitPlanKey, searchCircuitPlan } = await import('../../../web/js/network/network-g5-layout-pure.ts');

function scene() {
  const sessions = [
    { id: 's1', repo: 'odea', chain: 'x1', code: 'c1' },
    { id: 's2', repo: 'odea', chain: 'x2', code: 'c2', launcher: 'c1' },
    { id: 's3', repo: 'visum', chain: 'x3', code: 'c3' },
    { id: 's4', repo: 'visum', chain: 'x4', code: 'c4', launcher: 'c3' },
  ];
  const threads = [{ id: 't1', msgs: 3, members: ['s1', 's2'] }, { id: 't2', msgs: 1, members: ['s2', 's3'] }];
  return { sessions, threads, humans: [{ id: 'h1' }] };
}

test('inside the worker, a plan asked is answered as the local search would', () => {
  const entry = scene(), nets = [{ id: 't1', ends: ['s1', 's2'] }, { id: 't2', ends: ['s2', 's3'] }];
  const m = g5Model(entry, { nets, replay: false });
  const key = circuitPlanKey(m), expected = searchCircuitPlan(m);
  heard.message({ data: { plan: key, entry, nets } });
  assert.equal(posted.length, 1);
  const answer = posted[0];
  assert.equal(answer.plan, key);
  assert.deepEqual([...answer.laid], [...expected.laid]);
  assert.deepEqual([...answer.centers], [...expected.centers]);
});
