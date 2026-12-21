import test from 'node:test';
import assert from 'node:assert/strict';

import {
  CATEGORIES_EMOJIS,
  filterEmojis,
  insertAtCursor,
  QUICK_SET,
  canReact,
} from '../../../web/js/messages/reactions-pure.js';
import {
  classifyPollMessages,
  createLocalMessage,
} from '../../../web/js/composer/shortcuts-pure.js';

test('QUICK_SET includes 😘, 😂 and 🔥, searches bisou and accepts any pasted Unicode emoji', () => {
  const rapides = QUICK_SET.map(([e]) => e);
  assert.ok(rapides.includes('😘'));
  assert.ok(rapides.includes('😂'));
  assert.ok(rapides.includes('🔥'));
  assert.ok(CATEGORIES_EMOJIS.length >= 6);

  const bisous = filterEmojis('bisou').flatMap((c) => c.items.map(([e]) => e));
  assert.ok(bisous.includes('😘'));
  assert.ok(bisous.includes('💋'));
  assert.ok(bisous.includes('🥰'));

  // Pasting a rare Unicode emoji absent from the catalog directly offers it first:
  const rare = filterEmojis('🦩');
  assert.equal(rare.length, 1);
  assert.equal(rare[0].items[0][0], '🦩');

  const rires = filterEmojis('ptdr');
  assert.equal(rires.length, 1);
  assert.ok(rires[0].items.some(([e]) => e === '🤣'));

  const blagues = filterEmojis('blague');
  assert.ok(blagues.flatMap((c) => c.items.map(([e]) => e)).includes('😂'));

  assert.equal(filterEmojis('zzzinexistantzzz').length, 0);
});

test('insertAtCursor inserts cleanly in the middle or replaces the selection', () => {
  const r1 = insertAtCursor('Salut monde', 6, 6, '😂 ');
  assert.equal(r1.valeur, 'Salut 😂 monde');
  assert.equal(r1.curseur, 9);

  const r2 = insertAtCursor('Trop bien', 5, 9, '🔥');
  assert.equal(r2.valeur, 'Trop 🔥');
  assert.equal(r2.curseur, 7);
});

test('createLocalMessage builds a non-reactable bubble while in flight', () => {
  const m = createLocalMessage({
    localKey: 'local-1',
    threadId: 42,
    content: 'Haha excellent 😂',
    author: { agent_type: 'humain', name: 'Emma', handle: 'emma@odea' },
  });
  assert.equal(m._local, true);
  assert.equal(m._etatLocal, 'envoi');
  assert.equal(canReact(m), false);
});

test('classifyPollMessages avoids duplicates once a local-first message has its id', () => {
  // Nominal case: the POST has already put #102 in the DOM while an agent wrote #101.
  // The next poll (?after=100) returns [#101, #102]:
  // - #101 is added as new;
  // - #102 is recognized in idsDejaAffiches -> updated in place, NEVER duplicated!
  const pageItems = [
    { id: 101, author: { agent_type: 'claude-code' }, content: 'Blague !' },
    { id: 102, author: { agent_type: 'humain' }, content: '😂' },
  ];
  const out = classifyPollMessages({
    pageItems,
    apres: 100,
    idsDejaAffiches: new Set([99, 100, 102]),
  });
  assert.deepEqual(out.aAjouter.map((x) => x.id), [101]);
  assert.deepEqual(out.aMettreAJour.map((x) => x.id), [102]);
  assert.equal(out.apres, 102);
});
