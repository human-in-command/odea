import test from 'node:test';
import assert from 'node:assert/strict';

const heard = {}, posted = [];
Object.assign(globalThis, {
  WorkerGlobalScope: Object,
  addEventListener: (type, fn) => { heard[type] = fn; },
  postMessage: (data) => posted.push(data),
});

await import(new URL('../../../web/js/network/network-circuit-worker.ts', import.meta.url));

test('inside the worker, a tidying asked is answered as one', () => {
  heard.message({ data: { tidy: 3, repos: [], sessions: [], seats: new Map(), nets: [], human: null } });
  assert.deepEqual(posted, [{ tidy: 3, moves: [] }]);
});
