// the poll of the thread list is not stopped by the composer of the open thread.
import test from 'node:test';
import assert from 'node:assert/strict';
import * as N from '../../../web/js/core/core-pure.js';

test('Threads: poll only protects the thread list column', () => {
  assert.equal(N.pollZone('threads'), '.thread-side');
});
test('other views protect the entire view', () => {
  for (const v of ['reseau', 'sessions', 'machines', 'documents']) assert.equal(N.pollZone(v), null);
});
