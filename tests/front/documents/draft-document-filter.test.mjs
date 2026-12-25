
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const T = await import(fileURLToPath(new URL('../../../web/js/documents/all-documents-pure.js', import.meta.url)));

test('a first draft is a draft', () => {
  assert.equal(T.isDraftDocument({ deck_state: 'draft', round: 1 }), true);
  assert.equal(T.isDraftDocument({ deck_state: 'draft' }), true);
  assert.equal(T.isDraftDocument({ state: 'draft' }), true);
});

test('a deck revised in a later round is not hidden as a draft', () => {
  assert.equal(T.isDraftDocument({ deck_state: 'draft', round: 2 }), false);
  assert.equal(T.isDraftDocument({ state: 'draft', round: 7 }), false);
});

test('delivered decks are not drafts', () => {
  assert.equal(T.isDraftDocument({ deck_state: 'ready', round: 1 }), false);
  assert.equal(T.isDraftDocument({ deck_state: 'reviewed', round: 3 }), false);
  assert.equal(T.isDraftDocument(null), false);
});

