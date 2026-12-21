// Pure unit tests: opening sets the visit of any document — it marks it "ouvert"
// without taking it out of the list. "lu" only comes from filing (`etat: range`), not
// from the visit. Neither DOM nor network.
//
// COMMAND (from the repository root):
//   node --test tests/front/documents/document-visit-state.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
const P = await import(js('decks/decks-pure.js'));
const D = await import(js('documents/documents-pure.js'));

const VU = '2026-10-30T10:00:00Z';

test('opening records the visit, both for read and decide documents', () => {
  assert.equal(P.visitOnOpen({ nature: 'read' }), true);
  assert.equal(P.visitOnOpen({ nature: 'decide' }), true);
});
test('unknown document (failed read): no visit', () => {
  assert.equal(P.visitOnOpen(null), false);
});
test('opened, not filed: it remains "à lire"', () => {
  assert.equal(D.documentSign('read', null, { seen_at: VU, state: 'open', news: {} }, 'document').libelle, 'à lire');
  assert.equal(D.documentSign('read', null, { seen_at: null, state: 'new', news: {} }, 'document').libelle, 'à lire');
});
test('filed, nothing new: "lu"', () => {
  assert.equal(D.documentSign('read', null, { seen_at: VU, state: 'filed', news: {} }, 'document').libelle, 'lu');
});
test('state of a read document (`human_state`) also applies', () => {
  assert.equal(D.documentSign('read', null, { seen_at: VU, human_state: { state: 'open' } }, 'document').libelle, 'à lire');
  assert.equal(D.documentSign('read', null, { seen_at: VU, human_state: { state: 'filed' } }, 'document').libelle, 'lu');
});
test('older server without state: visit reports "lu", as before', () => {
  assert.equal(D.documentSign('read', null, { seen_at: VU, news: {} }, 'document').libelle, 'lu');
});
test('"J’ai fini" is the large button on a read-only deck', () => {
  assert.equal(P.doneForm({ nature: 'read' }, []).forme, 'grand');
});
