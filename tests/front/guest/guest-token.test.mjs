// The guest token under its key: the move from the legacy key (#1721) keeps a guest who is
// already signed in signed in, and a token is never kept under both keys.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  LEGACY_TOKEN_KEY,
  TOKEN_KEY,
  forgetToken,
  storeToken,
  takeToken,
} from '../../../web/guest/guest-token-pure.js';

// A minimal in-memory store with the Web Storage methods the module uses.
function memoryStore(initial = {}) {
  const data = new Map(Object.entries(initial));
  return {
    data,
    getItem: (k) => (data.has(k) ? data.get(k) : null),
    setItem: (k, v) => { data.set(k, String(v)); },
    removeItem: (k) => { data.delete(k); },
  };
}

test('the keys keep their agreed names', () => {
  assert.equal(TOKEN_KEY, 'odea-guest-token');
  assert.equal(LEGACY_TOKEN_KEY, 'odea-passerelle-jeton');
});

test('a guest signed in under the legacy key stays signed in and the key moves once', () => {
  const store = memoryStore({ [LEGACY_TOKEN_KEY]: 'agt-old' });
  assert.equal(takeToken(store), 'agt-old');
  assert.equal(store.getItem(TOKEN_KEY), 'agt-old');
  assert.equal(store.getItem(LEGACY_TOKEN_KEY), null);
  // A second visit reads the current key only.
  assert.equal(takeToken(store), 'agt-old');
  assert.equal(store.getItem(LEGACY_TOKEN_KEY), null);
});

test('a token already under the current key wins, and the legacy copy is dropped', () => {
  const store = memoryStore({ [TOKEN_KEY]: 'agt-new', [LEGACY_TOKEN_KEY]: 'agt-old' });
  assert.equal(takeToken(store), 'agt-new');
  assert.equal(store.getItem(TOKEN_KEY), 'agt-new');
  assert.equal(store.getItem(LEGACY_TOKEN_KEY), null);
});

test('no token under either key gives an empty string and writes nothing', () => {
  const store = memoryStore();
  assert.equal(takeToken(store), '');
  assert.equal(store.data.size, 0);
});

test('an empty legacy value is removed and not copied', () => {
  const store = memoryStore({ [LEGACY_TOKEN_KEY]: '' });
  assert.equal(takeToken(store), '');
  assert.equal(store.getItem(TOKEN_KEY), null);
  assert.equal(store.getItem(LEGACY_TOKEN_KEY), null);
});

test('storing a token leaves no copy under the legacy key', () => {
  const store = memoryStore({ [LEGACY_TOKEN_KEY]: 'agt-old' });
  storeToken(store, 'agt-fresh');
  assert.equal(store.getItem(TOKEN_KEY), 'agt-fresh');
  assert.equal(store.getItem(LEGACY_TOKEN_KEY), null);
});

test('forgetting a token clears both keys', () => {
  const store = memoryStore({ [TOKEN_KEY]: 'agt-new', [LEGACY_TOKEN_KEY]: 'agt-old' });
  forgetToken(store);
  assert.equal(store.data.size, 0);
  assert.equal(takeToken(store), '');
});
