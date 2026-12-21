// Pure unit tests: pinning documents and review decks on the interface side (a
// dedicated "Épinglés" section protected from "Tout ranger", persistence even after
// reading/filing or on a note, API paths, card fingerprint and discreet system
// lines). Neither DOM nor network.
//
// COMMAND (from the repository root):
//   node --test tests/front/documents/document-pinning.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
const D = await import(js('documents/documents-pure.js'));
const E = await import(js('events/events-pure.js'));
const T = await import(js('decks/decks-pure.js'));

const l = (id, plus = {}) => ({
  genre: 'travail', cle: `t${id}`, id, titre: `Doc ${id}`, nature: 'read', audience: 'human', ...plus,
});

test('classifyCard: live pinned items have their own section, even when filed or as a note, and stay out of For You / File all', () => {
  const c = D.classifyCard([
    l(10, { state: 'new' }),
    l(953, { pinned_at: '2026-11-26T18:52:00Z', pinned_by: 'web-portal-claude@host', audience: 'agents', state: 'open' }),
    l(954, { pinned_at: '2026-11-26T18:50:00Z', pinned_by: 'emma@odea', state: 'filed', comment: 'read' }),
    l(11, { state: 'filed', comment: 'read' }),
    l(12, { archived_at: '2026-11-26T19:00:00Z', pinned_at: '2026-11-26T18:40:00Z' }),
  ]);
  // Sorted by pinning order (954 pinned before 953)
  assert.deepEqual(c.epingles.map((x) => x.id), [954, 953]);
  // Neither in pourToi ("Tout ranger" only touches c.pourToi), nor hidden in ranges/notes
  assert.deepEqual(c.pourToi.map((x) => x.id), [10]);
  assert.deepEqual(c.notes, []);
  // An archived document (12) goes into ranges, never into epingles
  assert.deepEqual(c.ranges.map((x) => x.id), [11, 12]);
  assert.equal(c.nouveaux, 1);
});

test('merge, cardSignature and pinPath carry pinned_at / pinned_by', () => {
  const lignes = D.merge([], null, [
    { id: 7, title: 'Cadre', owner: { handle: 'emma@odea' }, created_at: '2026-11-26T18:00:00Z',
      nature: 'read', block_count: 1, pinned_at: '2026-11-26T18:10:00Z', pinned_by: 'emma@odea' },
  ]);
  assert.equal(lignes[0].pinned_at, '2026-11-26T18:10:00Z');
  assert.equal(lignes[0].pinned_by, 'emma@odea');

  const sigAvant = D.cardSignature([{ ...lignes[0], pinned_at: null }]);
  const sigApres = D.cardSignature(lignes);
  assert.notEqual(sigAvant, sigApres);

  assert.equal(D.pinPath(42, 'travail', 1204, 'pin'), '/api/v3/ui/threads/42/decks/1204/pin');
  assert.equal(D.pinPath(42, 'texte', 954, 'unpin'), '/api/v3/ui/threads/42/documents/954/unpin');
});

test('pin_doc system lines: recognized, never confused with a deposit, and stay discreet (Level 3)', () => {
  const sys = (event_data) => ({ id: 1, kind: 'system', event: 'document', event_data });
  const epDoc = sys({ actor: { name: 'emma@odea' }, title: 'Cadre', document_id: 954, deck_id: 1204, pin_action: 'pin' });
  const desepTr = sys({ actor: { name: 'assistant-claude@host « Assistant »' }, title: 'Plan', deck: true, document_id: 7, pin_action: 'unpin' });

  assert.equal(D.isPinLine(epDoc), true);
  assert.equal(D.isPinLine(desepTr), true);
  assert.equal(D.isDepositLine(epDoc), false);
  assert.equal(T.isDeckLine(desepTr), false);

  assert.equal(E.eventRendering(epDoc).texte, 'Emma a épinglé « Cadre »');
  assert.equal(E.eventRendering(desepTr).texte, 'Assistant a désépinglé « Plan »');
  assert.equal(E.classifyEvent(epDoc), null);
  assert.equal(E.classifyEvent(desepTr), null);
});
