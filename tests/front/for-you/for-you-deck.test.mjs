// Decks in the "For you" pile, and their question in the thread (#1676).
//   node --test tests/front/for-you/for-you-deck.test.mjs
import assert from 'node:assert/strict';
import test from 'node:test';
import { asksHuman, deckCardMode, deckDoneKey, deckEntries, deckSignature, decisionBlock,
  plainDecks } from '../../../web/js/for-you/for-you-deck-pure.js';
import { stackOrder } from '../../../web/js/for-you/for-you-pure.js';
import { forYouParts } from '../../../web/js/for-you/for-you-sections-pure.js';
import { sendDeckAnswer } from '../../../web/js/decks/decks-answer-pure.js';
import { askedRendering, classifyEvent } from '../../../web/js/events/events-pure.js';
import { indexThreadDocuments, threadLineDocumentStatus } from '../../../web/js/documents/documents-pure.js';

const deck = (id, over = {}) => ({ id, thread_id: 1, thread_subject: 'subject', title: `deck ${id}`,
  question: 'Which layout?', turn: 'human', decisions: 1, round: 1, author: 'writer',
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

test('an answered delivery leaves the pile, the next one comes back', () => {
  const done = new Set([deckDoneKey(deck(1))]);
  assert.deepEqual(deckEntries({ decks: [deck(1)] }, done), []);
  assert.equal(deckEntries({ decks: [deck(1, { ready_at: '2026-02-01T00:00:00Z' })] }, done).length, 1);
});

test('one decision is answered on the card, several are opened', () => {
  assert.equal(deckCardMode(deck(1)), 'answer');
  assert.equal(deckCardMode(deck(1, { decisions: 3 })), 'open');
  const choices = [{ key: 'a', label: 'A' }, { key: 'b', label: 'B' }];
  const blocks = [{ id: 1, type: 'text', content: 'context' },
    { id: 2, type: 'text', content: 'inside', panel: 1, choices },
    { id: 3, type: 'text', content: 'the decision', choices }];
  assert.equal(decisionBlock(blocks).id, 3);
});

test('a choice set on the card does not rebuild it', () => {
  assert.equal(deckSignature(deck(1)), deckSignature(deck(1, { to_review: 0, activity_at: 'later' })));
  assert.notEqual(deckSignature(deck(1)), deckSignature(deck(1, { question: 'Another?' })));
  const parts = (d) => forYouParts({ decks: [d] }).top;
  assert.equal(parts(deck(1)), parts(deck(1, { to_review: 0 })));
  assert.notEqual(parts(deck(1)), forYouParts({ decks: [deck(1)] }, new Set([deckDoneKey(deck(1))])).top);
});

const choices = [{ key: 'kept', label: 'Keep' }, { key: 'to_redo', label: 'Redo', resume: true }];
const panel = (status) => ({ id: 1, type: 'text', content: 'x', choices, status });

async function send({ draft = '', status = 'kept', stored = 0, refuse = false } = {}) {
  const calls = [];
  let remarks = stored;
  const run = sendDeckAnswer({ draft, blocks: [panel(status)],
    postRemark: async (text) => { calls.push(['remark', text]); remarks += 1; },
    remarks: () => remarks,
    postFeedback: async (action) => { if (refuse) throw new Error('refused'); calls.push(['feedback', action]); } });
  return { calls, run };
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

test('a refused Send is thrown to the card, which keeps its text', async () => {
  const { run } = await send({ draft: 'wider', refuse: true });
  await assert.rejects(run, /refused/);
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
