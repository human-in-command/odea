import test from 'node:test';
import assert from 'node:assert/strict';
import { moduleSource } from './decks-screen-source.mjs';

test('the deck screen reads the /ui/ route, the only one that says where to answer', () => {
  const reads = moduleSource('decks-screen-read.js').match(/api\('GET', `[^`]*\/decks\/\$\{docId\}/g);
  assert.deepEqual(reads, ['api(\'GET\', `/api/v3/ui/threads/${tid}/decks/${docId}']);
});

test('the answer column marks the slot that holds where to answer', () => {
  assert.match(moduleSource('decks-screen-answer.js'), /classList\.toggle\('has-origin', !!elsewhere\)/);
});
