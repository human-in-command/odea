// The signature of a thread's document lines decides when their pills are read again (#2451).
// Any field that changes the status a line shows must change the signature too: a deck sent
// without being filed moves its state and nothing else, so the card was never read again.
//
// COMMAND (from the repository root):
//   TZ=UTC node --test tests/front/documents/thread-doc-signature.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { indexThreadDocuments, threadDocSignature, threadLineDocumentStatus } from '../../../web/js/documents/documents-pure.js';

const deck = (over = {}) => ({
  genre: 'travail', cle: 't7', id: 7, titre: 'Deck', nature: 'decide', blocks: 2, to_review: 1,
  audience: 'human', archived_at: null, deck_state: 'ready', state: null, comment: null,
  human_state: null, round: 1, owner: 'a', created_at: '2026-12-20T10:00:00Z', ...over,
});

/** The status a thread shows for a line, as a comparable string. */
function statusOf(line) {
  const index = indexThreadDocuments([line]);
  const m = { event: 'document', event_data: { document_id: line.id, deck: true } };
  return JSON.stringify(threadLineDocumentStatus(m, index));
}

// Values a field may take on a real line; a field whose change moves the status must be in
// the signature, whichever of these values shows it.
const VALUES = [null, 0, 1, 'agents', 'human', 'read', 'decide', 'texte', 'reviewed', 'ready', 'filed', 'new', 'open', 'decided', { state: 'filed', comment: 'read' }];
const FIELDS = ['archived_at', 'audience', 'blocks', 'comment', 'deck_state', 'genre', 'human_state', 'nature', 'state', 'to_review', 'round', 'seen_at', 'filed_at', 'pinned_at', 'version_max', 'remarks'];

test('a deck sent without being filed changes its signature, so its card is read again', () => {
  const ready = deck();
  const sent = deck({ deck_state: 'reviewed' });
  assert.notEqual(statusOf(sent), statusOf(ready), 'the sent deck shows another status');
  assert.notEqual(threadDocSignature(sent), threadDocSignature(ready));
});

test('every field that moves the status of a line is in its signature', () => {
  const base = deck();
  const missing = [];
  for (const field of FIELDS) {
    for (const value of VALUES) {
      const changed = deck({ [field]: value });
      const statusMoved = statusOf(changed) !== statusOf(base);
      const signatureMoved = threadDocSignature(changed) !== threadDocSignature(base);
      if (statusMoved && !signatureMoved) missing.push(`${field}=${JSON.stringify(value)}`);
    }
  }
  assert.deepEqual([...new Set(missing)], [], 'a field read by the status rule is missing from the signature');
});

test('the signature leaves out nothing of the line the status reads, for a document as well as a deck', () => {
  const doc = { genre: 'texte', cle: 'd3', id: 3, titre: 'Note', nature: 'read', audience: 'agents', to_review: 0, blocks: 1, archived_at: null, state: null };
  const seen = { ...doc, state: 'filed', comment: 'read' };
  assert.notEqual(statusOf(seen), statusOf(doc));
  assert.notEqual(threadDocSignature(seen), threadDocSignature(doc));
});
