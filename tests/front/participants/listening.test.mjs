import assert from 'node:assert/strict';
import { test } from 'node:test';

import { keepListening, listeningFor } from '../../../web/js/participants/listening-pure.js';

test('a list read for another thread shows nothing', () => {
  const list = { threadId: 7, agents: 'agents of 7' };
  assert.equal(listeningFor(list, 7), 'agents of 7');
  assert.equal(listeningFor(list, 8), null);
  assert.equal(listeningFor(list, null), null);
  assert.equal(listeningFor(null, 7), null);
});

test('a reply that arrives after the thread changed is dropped', () => {
  const current = { threadId: 8, agents: 'agents of 8' };
  assert.equal(keepListening(current, 7, 8, 'agents of 7'), current);
  assert.equal(keepListening(null, 7, null, 'agents of 7'), null);
  assert.deepEqual(keepListening(current, 7, 7, 'agents of 7'), { threadId: 7, agents: 'agents of 7' });
});
