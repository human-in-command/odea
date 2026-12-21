// replying by quoting a passage (quote-pure.js).
// COMMAND (from the repository root): node --test tests/front/composer/quote-passage.test.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import { passageOf, asQuote, withQuote, excerpt, CUT } from '../../../web/js/composer/quote-pure.js';

test('Markdown quote preserves paragraphs', () => {
  assert.equal(asQuote('  un\ndeux  \n\n\n\ntrois '), '> un\n> deux\n>\n> trois');
  assert.equal(withQuote('le passage', 'ma réponse'), '> le passage\n\nma réponse');
  assert.equal(withQuote('   ', 'seul'), 'seul');
});

test('long passage keeps start and end, like remarks', () => {
  const long = 'a'.repeat(600) + 'b'.repeat(600);
  const p = passageOf(long);
  assert.ok(p.includes(CUT));
  assert.ok(p.startsWith('a'.repeat(450)) && p.endsWith('b'.repeat(450)));
  assert.equal(passageOf('x'.repeat(1000)).length, 1000);
});

test('single-line excerpt', () => {
  assert.equal(excerpt('un\ndeux'), 'un deux');
  assert.equal(excerpt('## Titre\n**Piste 4/4.** le `code`\n- point'), 'Titre Piste 4/4. le code point');
  assert.equal(excerpt('x'.repeat(200), 10), 'x'.repeat(9) + '…');
});
