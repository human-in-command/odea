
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
const reader = (state) => ({ state, remaining: 0, unread: false, answered: false });
test('opened, not filed: it remains "à lire"', () => {
  assert.equal(D.documentSign('read', { seen_at: VU, state: 'open', news: {}, reader: reader('to_read') }).label, 'à lire');
});
test('filed: "lu"', () => {
  assert.equal(D.documentSign('read', { seen_at: VU, state: 'filed', comment: 'read', reader: reader('filed') }).label, 'lu');
});
test('"J’ai fini" is the large button on a read-only deck', () => {
  assert.equal(P.doneForm({ nature: 'read' }, []).shape, 'grand');
});
