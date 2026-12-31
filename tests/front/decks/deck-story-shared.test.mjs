import test from 'node:test';
import assert from 'node:assert/strict';

import {
  cardSignature, indexThreadDocuments, merge, threadDocSignature, threadLineDocumentStatus,
} from '../../../web/js/documents/documents-thread-pure.ts';
import { deckEntries } from '../../../web/js/for-you/for-you-deck-pure.ts';
import { deckStory } from './deck-story.mjs';

const delivered = { event: 'document', event_data: { document_id: 5, deck: true } };

const served = (over = {}) => ({
  id: 5, thread_id: 42, title: 'Deck', nature: 'decide', state: 'ready', block_count: 2,
  reader: { state: 'to_answer', remaining: 2, unread: false, answered: false }, ...over,
});

const answered = served({ state: 'reviewed', reader: { state: 'answered', remaining: 0, unread: false, answered: true } });

const shown = (deck) => {
  const lines = merge([], null, [deck]);
  return {
    thread: threadDocSignature(lines[0]),
    card: threadLineDocumentStatus(delivered, indexThreadDocuments(lines)),
    documents: cardSignature(lines),
    forYou: deckEntries({ decks: [deck] }).length,
  };
};

test('#2451: a remark without a choice leaves, then the open thread, Documents and "For You" stop asking', async () => {
  const before = shown(served());
  assert.equal(before.card.settled, false);
  assert.equal(before.forYou, 1);

  const story = deckStory();
  story.typeOnDeck('a remark, no choice');
  await story.send();
  assert.deepEqual(story.calls().map(([path]) => path), ['decks/5/remarks', 'decks/5/feedback?round=1']);
  const after = shown(answered);

  assert.notEqual(after.thread, before.thread, 'the thread reads the card again');
  assert.equal(after.card.settled, true, 'the card no longer asks to decide');
  assert.notEqual(after.documents, before.documents);
  assert.equal(after.forYou, 0);
});
