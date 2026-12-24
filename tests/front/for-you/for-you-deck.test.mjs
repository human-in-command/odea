// Decks in the "For you" pile, and their question in the thread (#1676).
//   node --test tests/front/for-you/for-you-deck.test.mjs
import assert from 'node:assert/strict';
import test from 'node:test';
import { asksHuman, deckBoardCount, deckCoverId, deckEntries, deckKindKey, deckSignature,
  plainDecks } from '../../../web/js/for-you/for-you-deck-pure.js';
import { stackOrder } from '../../../web/js/for-you/for-you-pure.js';
import { forYouParts } from '../../../web/js/for-you/for-you-sections-pure.js';
import { sendDeckAnswer } from '../../../web/js/decks/decks-answer-pure.js';
import { drafts } from '../../../web/js/decks/decks-review-pure.js';
import { askedRendering, classifyEvent } from '../../../web/js/events/events-pure.js';
import { indexThreadDocuments, threadLineDocumentStatus } from '../../../web/js/documents/documents-pure.js';

const deck = (id, over = {}) => ({ id, thread_id: 1, thread_subject: 'subject', title: `deck ${id}`,
  question: 'Which layout?', turn: 'human', nature: 'decide', decisions: 1, round: 1, author: 'writer',
  created_at: '2026-01-01T00:00:00Z', ready_at: '2026-01-02T00:00:00Z', to_review: 1, ...over });

test('a deck is a decision when it waits for the human with a question', () => {
  assert.equal(asksHuman(deck(1)), true);
  for (const over of [{ question: null }, { question: '  ' }, { turn: 'agent' }, { turn: 'none' }]) {
    assert.equal(asksHuman(deck(1, over)), false, JSON.stringify(over));
  }
  const list = [deck(1), deck(2, { question: null })];
  assert.deepEqual(deckEntries({ decks: list }).map((e) => e.deck.id), [1]);
  assert.deepEqual(plainDecks({ decks: list }).map((d) => d.id), [2]);
});

test('questions and decks share one pile, the longest wait first', () => {
  const questions = [{ request_id: 5, created_at: '2026-01-03T00:00:00Z' },
    { request_id: 6, created_at: '2026-01-01T00:00:00Z' }];
  const pile = stackOrder([...questions, ...deckEntries({ decks: [deck(7)] })], []);
  assert.deepEqual(pile.toDecide.map((x) => x.request_id), [6, -7, 5]);
  assert.deepEqual(stackOrder([...questions, ...deckEntries({ decks: [deck(7)] })], [-7]).later.map((x) => x.request_id), [-7]);
});

test('a deck answered in its document leaves the pile when the server says so', () => {
  // the server stops waiting: the turn moves, the question goes
  assert.deepEqual(deckEntries({ decks: [deck(1, { turn: 'agent' })] }), []);
  assert.deepEqual(deckEntries({ decks: [deck(1, { question: null })] }), []);
  // a new delivery of the same deck asks again
  assert.equal(deckEntries({ decks: [deck(1, { ready_at: '2026-02-01T00:00:00Z' })] }).length, 1);
});

test('the card says what it opens: a deck to decide, a document to read', () => {
  assert.equal(deckKindKey(deck(1)), 'pt.deck_pill');
  assert.equal(deckKindKey(deck(1, { nature: 'read' })), 'docs.w_doc_Nom');
});

test('the cover is the first announced image, or nothing', () => {
  assert.equal(deckCoverId(deck(1)), null);
  assert.equal(deckCoverId(deck(1, { preview_attachment_ids: [] })), null);
  assert.equal(deckCoverId(deck(1, { preview_attachment_ids: [12, 4] })), 12);
});

test('the boards are the groups the headings of the document open', () => {
  const choices = [{ key: 'a', label: 'A' }];
  const blocks = [{ id: 1, type: 'text', content: 'context' },
    { id: 2, type: 'text', content: 'first', choices },
    { id: 3, type: 'section', content: 'a heading' },
    { id: 4, type: 'text', content: 'second', panel: 3, choices }];
  assert.equal(deckBoardCount(blocks), 2);
  assert.equal(deckBoardCount([]), 0);
  assert.equal(deckBoardCount(null), 0);
});

test('a deck answering again does not rebuild the pile for nothing', () => {
  assert.equal(deckSignature(deck(1)), deckSignature(deck(1, { to_review: 0, activity_at: 'later' })));
  assert.notEqual(deckSignature(deck(1)), deckSignature(deck(1, { question: 'Another?' })));
  const parts = (d) => forYouParts({ decks: [d] }).top;
  assert.equal(parts(deck(1)), parts(deck(1, { to_review: 0 })));
  assert.notEqual(parts(deck(1)), parts(deck(1, { question: 'Another?' })));
});

const choices = [{ key: 'kept', label: 'Keep' }, { key: 'to_redo', label: 'Redo', resume: true }];
const panel = (status) => ({ id: 1, type: 'text', content: 'x', choices, status });

/** A browser storage, shared by the drafts of two pages as after a reload. */
function fakeStorage() {
  const kept = new Map();
  return { getItem: (k) => kept.get(k) ?? null, setItem: (k, v) => kept.set(k, String(v)),
    removeItem: (k) => kept.delete(k) };
}

async function send({ draft = '', status = 'kept', stored = 0, refuse = false, store = fakeStorage(),
  typed = null } = {}) {
  const calls = [];
  let remarks = stored;
  const kept = drafts(store);
  if (draft) kept.keepDocument(4, draft);
  const run = sendDeckAnswer({ drafts: kept, documentId: 4, blocks: [panel(status)],
    postRemark: async (text) => {
      calls.push(['remark', text]);
      remarks += 1;
      if (typed) kept.keepDocument(4, typed);
    },
    remarks: () => remarks,
    postFeedback: async (action) => { if (refuse) throw new Error('refused'); calls.push(['feedback', action]); } });
  return { calls, run, kept };
}

test('Send posts the remark then the feedback the deck screen picks', async () => {
  for (const [given, expected] of [
    [{}, [['feedback', 'validate']]],
    [{ status: 'to_redo' }, [['feedback', 'send']]],
    [{ stored: 1 }, [['feedback', 'send']]],
    [{ draft: ' wider ' }, [['remark', 'wider'], ['feedback', 'send']]],
  ]) {
    const { calls, run } = await send(given);
    await run;
    assert.deepEqual(calls, expected, JSON.stringify(given));
  }
});

test('a remark recorded before a refused Send is not posted again', async () => {
  const store = fakeStorage();
  const first = await send({ draft: 'wider', refuse: true, store });
  await assert.rejects(first.run, /refused/);
  assert.equal(first.kept.readDocument(4), '');
  // the deck opened, or the page reloaded: the server counts the remark, the field is empty
  const again = await send({ stored: 1, store });
  await again.run;
  assert.deepEqual(again.calls, [['feedback', 'send']]);
});

test('what is typed while the remark leaves stays in the draft', async () => {
  const { run, kept } = await send({ draft: 'wider', typed: 'wider, and taller' });
  await run;
  assert.equal(kept.readDocument(4), 'wider, and taller');
});

test('a remark that is refused stays in the draft', async () => {
  const kept = drafts(fakeStorage());
  kept.keepDocument(4, 'wider');
  await assert.rejects(sendDeckAnswer({ drafts: kept, documentId: 4, blocks: [panel('kept')],
    postRemark: async () => { throw new Error('refused'); }, remarks: () => 0,
    postFeedback: async () => assert.fail('no feedback without its remark') }), /refused/);
  assert.equal(kept.readDocument(4), 'wider');
});

const line = { genre: 'travail', id: 4, titre: 'Layouts', question: 'Which layout?', nature: 'decide', blocks: 2, to_review: 1 };
const ready = { id: 9, kind: 'system', event: 'document', thread_id: 1,
  event_data: { action: 'ready', deck: true, document_id: 4, title: 'Layouts', nature: 'decide', actor: { name: 'writer' } } };

test('the thread line says the question instead of "delivered «title»"', () => {
  const status = threadLineDocumentStatus(ready, indexThreadDocuments([line]));
  assert.equal(status.question, 'Which layout?');
  const level = classifyEvent(ready, status);
  assert.equal(level.action, 'Which layout?');
  assert.equal(level.sousTitre, null);
  const quiet = askedRendering({ qui: 'writer', texte: 'writer delivered «Layouts»' }, ready, { regle: true, question: 'Which layout?' });
  assert.ok(quiet.texte.startsWith('writer') && quiet.texte.endsWith('Which layout?'), quiet.texte);
  assert.ok(!quiet.texte.includes('Layouts'));
});

test('a deck without a question keeps its line', () => {
  const status = threadLineDocumentStatus(ready, indexThreadDocuments([{ ...line, question: undefined }]));
  assert.equal(classifyEvent(ready, status).sousTitre, 'Layouts');
  const rendered = { qui: 'writer', texte: 'writer delivered «Layouts»' };
  assert.equal(askedRendering(rendered, ready, status), rendered);
});

test('an answer that files the deck reads as the server says, not as the deck type', async () => {
  const run = sendDeckAnswer({ drafts: drafts(fakeStorage()), documentId: 4, blocks: [panel('kept')],
    postRemark: async () => {}, remarks: () => 0, postFeedback: async () => ({ comment: 'read' }) });
  assert.deepEqual(await run, { action: 'validate', comment: 'read' });
});
