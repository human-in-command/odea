import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const source = (path) => readFileSync(new URL(`../../../web/${path}`, import.meta.url), 'utf8');

test('the deck screen reads the /ui/ route, the only one that says where to answer', () => {
  const reads = source('js/decks/decks-screen-read.js').match(/api\('GET', `[^`]*\/decks\/\$\{docId\}/g);
  assert.deepEqual(reads, ['api(\'GET\', `/api/v3/ui/threads/${tid}/decks/${docId}']);
});

test('where to answer stays on screen under 1200 px, where the column of answers is hidden', () => {
  const narrow = source('css/decks-answer.css').split('@media (min-width: 1200px)')[0];
  assert.match(narrow, /\.trv-ans-slot\.has-origin \{ display: block;/);
  assert.match(source('js/decks/decks-screen-answer.js'), /classList\.toggle\('has-origin', !!elsewhere\)/);
});
