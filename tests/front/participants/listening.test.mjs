import assert from 'node:assert/strict';
import { test } from 'node:test';

import { joinedSinceRead, keepListening, listeningFor, participantKey } from '../../../web/js/participants/listening-pure.js';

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

test('a session that joined after the read is unknown, not ended', () => {
  const asked = new Set([participantKey('a@host', 1), participantKey('b@host', null)]);
  // Asked for and absent from the list: it really ended.
  assert.equal(joinedSinceRead(asked, participantKey('a@host', 1), false), false);
  // Arrived on the card after the read, under the same handle.
  assert.equal(joinedSinceRead(asked, participantKey('a@host', 2), false), true);
  // Arrived after the read, but the list already holds its session.
  assert.equal(joinedSinceRead(asked, participantKey('a@host', 2), true), false);
  // A participant that names no session is keyed by its handle.
  assert.equal(joinedSinceRead(asked, participantKey('b@host', null), false), false);
  assert.equal(joinedSinceRead(asked, participantKey('a@host', null), false), true);
});
