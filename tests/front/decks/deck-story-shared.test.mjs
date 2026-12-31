import test from 'node:test';
import assert from 'node:assert/strict';

import {
  cardSignature, indexThreadDocuments, merge, threadDocSignature, threadLineDocumentStatus,
} from '../../../web/js/documents/documents-thread-pure.ts';
import { deckEntries } from '../../../web/js/for-you/for-you-deck-pure.ts';
import { deckStory, panel } from './deck-story.mjs';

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

test('a deck delivered in a thread asks, is answered with a choice, stops asking, and asks again on its next version', async () => {
  const delivery = shown(served());
  assert.equal(delivery.card.settled, false);

  const story = deckStory();
  story.server.reply({ block: panel(1, { status: 'kept', version: 2 }) });
  await story.choose(1, 'kept');
  await story.send();
  assert.deepEqual(story.seen().slice(-2), ['close', 'notice']);
  const after = shown(answered);
  assert.notEqual(after.thread, delivery.thread);
  assert.equal(after.card.settled, true);
  assert.equal(after.forYou, 0);

  const next = shown(served({ round: 2 }));
  assert.notEqual(next.thread, after.thread, 'the thread reads the card again');
  assert.equal(next.card.settled, false);
  assert.equal(next.forYou, 1);
});

test('#2451: a deck whose state is all that moves is still read again by the open thread', () => {
  const only = (state) => shown({ id: 5, thread_id: 42, title: 'Deck', nature: 'decide', block_count: 2, state });
  assert.notEqual(only('reviewed').thread, only('ready').thread);
});

test('a deck attached with write access, answered from the other thread, closes as from its own', async () => {
  const story = deckStory({ doc: { is_origin: false, origin_thread_id: 7, access_mode: 'write' } });
  story.typeOnDeck('a remark');
  await story.send();
  assert.deepEqual(story.seen(), ['close', 'notice']);
});
