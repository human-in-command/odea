import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const {
  combinedNetworkUnread,
  createNetworkUnread,
  networkUnreadSentence,
  updateNetworkUnread,
} = await import(
  fileURLToPath(new URL('../../../web/js/network/network-unread-pure.js', import.meta.url))
);

test('returns null when both overview and recent unread lists are empty or absent', () => {
  const state = createNetworkUnread();
  assert.deepEqual(combinedNetworkUnread(state), []);
  assert.equal(networkUnreadSentence(state, 'en'), null);

  updateNetworkUnread(state, 'overview', undefined);
  updateNetworkUnread(state, 'recent', null);
  assert.equal(networkUnreadSentence(state, 'en'), null);
});

test('keeps overview unread when recent is empty and clears when overview recovers', () => {
  const state = createNetworkUnread();

  updateNetworkUnread(state, 'overview', ['project_index']);
  assert.match(networkUnreadSentence(state, 'en') || '', /projects/);

  updateNetworkUnread(state, 'recent', []);
  assert.deepEqual(combinedNetworkUnread(state), ['project_index']);
  assert.match(networkUnreadSentence(state, 'en') || '', /projects/);

  updateNetworkUnread(state, 'overview', []);
  assert.deepEqual(combinedNetworkUnread(state), []);
  assert.equal(networkUnreadSentence(state, 'en'), null);
});

test('merges and deduplicates unread parts from overview and recent', () => {
  const state = createNetworkUnread();

  updateNetworkUnread(state, 'overview', ['project_index', 'last_messages']);
  updateNetworkUnread(state, 'recent', ['last_messages', 'awaiting_human']);

  assert.deepEqual(combinedNetworkUnread(state), [
    'project_index',
    'last_messages',
    'awaiting_human',
  ]);
  const en = networkUnreadSentence(state, 'en') || '';
  assert.match(en, /projects/);
  assert.match(en, /session details/);
  assert.match(en, /requests awaiting you/);

  updateNetworkUnread(state, 'overview', null);
  assert.deepEqual(combinedNetworkUnread(state), ['last_messages', 'awaiting_human']);
  assert.notEqual(networkUnreadSentence(state, 'fr'), null);

  updateNetworkUnread(state, 'recent', []);
  assert.equal(networkUnreadSentence(state, 'fr'), null);
});
