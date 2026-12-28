import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  cardSignature, classifyCard, deckStanding, filedWord, indexThreadDocuments, isNew, merge,
  threadDocSignature, threadLineDocumentStatus,
} from '../../../web/js/documents/documents-pure.js';
import { actionTargets, docProgress, groupUp, line, lineSign } from '../../../web/js/documents/all-documents-pure.js';

const reader = (state, remaining = 0, unread = false, answered = state === 'answered') => ({ state, remaining, unread, answered });
const deck = (nature, extra) => ({ id: 1, key: 't1', genre: 'travail', title: 'D', nature, blocks: 3, ...extra });
const sectionOf = (l) => {
  const card = classifyCard([l]);
  return ['pourToi', 'sent', 'ranges'].find((name) => card[name].length);
};

const CASES = [
  ['decide', { reader: reader('to_answer', 2) }, 'à trancher · 2', 'pourToi'],
  ['decide', { reader: reader('to_answer') }, 'à envoyer', 'pourToi'],
  ['decide', { reader: reader('answered') }, 'envoyé', 'sent'],
  ['decide', { reader: reader('to_read') }, 'à lire', 'pourToi'],
  ['decide', { reader: reader('to_read'), deck_state: 'reviewed' }, 'rangé', 'ranges'],
  ['decide', { reader: reader('filed'), human_state: { state: 'filed', comment: 'unopened' } }, 'rangé sans ouvrir', 'ranges'],
  ['decide', { reader: reader('filed', 0, false, true) }, 'envoyé', 'ranges'],
  ['read', { reader: reader('to_read') }, 'à lire', 'pourToi'],
  ['read', { reader: reader('to_read'), deck_state: 'reviewed' }, 'à lire', 'pourToi'],
  ['read', { reader: reader('filed'), human_state: { state: 'filed', comment: 'read' } }, 'lu', 'ranges'],
  ['read', { reader: reader('filed'), human_state: { state: 'filed', comment: 'automatic' } }, 'rangé d’office', 'ranges'],
];

test('the reader state and the nature give the label and the section', () => {
  for (const [nature, extra, label, section] of CASES) {
    const l = deck(nature, extra);
    const name = `${nature} ${JSON.stringify(extra)}`;
    assert.equal(deckStanding(l).sign.label, label, name);
    assert.equal(sectionOf(l), section, name);
  }
});

test('the Documents screen and the message links say the same words as the thread panel', () => {
  for (const [nature, extra, label, section] of CASES) {
    const l = deck(nature, extra);
    const name = `${nature} ${JSON.stringify(extra)}`;
    const inbox = { ...l, state: extra.human_state ? 'filed' : 'open', comment: extra.human_state?.comment };
    const readingStillOpen = nature === 'read' && section === 'pourToi';
    if (!readingStillOpen) assert.equal(lineSign(inbox).label, label, name);
    const link = threadLineDocumentStatus(
      { kind: 'system', event: 'document', event_data: { document_id: 1, deck: true } }, indexThreadDocuments([l]),
    );
    if (!readingStillOpen) assert.equal(link.label, label, name);
    assert.equal(link.settled, !(readingStillOpen || extra.reader.state === 'to_answer'), name);
  }
});

test('the reader state overrides the old fields and reaches the panel lines', () => {
  const [l] = merge([], null, [{ id: 4, title: 'D', nature: 'decide', block_count: 2, to_review: 2,
    state: 'reviewed', reader: reader('to_answer', 2) }]);
  assert.equal(sectionOf(l), 'pourToi');
  assert.equal(filedWord(deck('decide', { reader: reader('to_read'), deck_state: 'reviewed' })), 'rangé');
});

test('the new mark needs a deck that is still to answer or to read', () => {
  assert.equal(isNew(deck('decide', { reader: reader('to_answer', 1, true) })), true);
  assert.equal(isNew(deck('read', { reader: reader('to_read', 0, true) })), true);
  assert.equal(isNew(deck('read', { human_state: { state: 'open' }, reader: reader('to_read', 0, true) })), true);
  assert.equal(isNew(deck('decide', { human_state: { state: 'new' }, reader: reader('answered') })), false);
  assert.equal(line({ id: 1, state: 'new', reader: reader('answered') }, new Date()).nouveau, false);
});

test('a change of the reader state redraws the panel and the links', () => {
  const before = deck('decide', { reader: reader('to_answer') });
  for (const after of [reader('answered'), reader('to_answer', 1), reader('to_answer', 0, true)]) {
    const l = { ...before, reader: after };
    assert.notEqual(cardSignature([l]), cardSignature([before]));
    assert.notEqual(threadDocSignature(l), threadDocSignature(before));
  }
});

test('filing, the waiting group and the progress bar follow the reader state', () => {
  const items = [
    { id: 1, state: 'open', turn: 'none', reader: reader('to_answer', 1) },
    { id: 2, state: 'open', turn: 'human', reader: reader('to_read') },
    { id: 3, state: 'open', turn: 'agent', reader: reader('answered') },
    { id: 4, state: 'open', turn: 'none', reader: reader('filed') },
  ];
  const groups = Object.fromEntries(groupUp(items, 'tour').map((g) => [g.cle, g.items.map((i) => i.id)]));
  assert.deepEqual(groups, { thuman: [1], tagent: [3], tnone: [2, 4] });
  assert.deepEqual(actionTargets('ranger', items).map((i) => i.id), [1, 2, 3]);
  assert.deepEqual(actionTargets('deranger', items).map((i) => i.id), [4]);
  const progress = (extra) => docProgress({ nature: 'decide', decisions: 4, to_review: 3, ...extra }).decided;
  assert.equal(progress({ reader: reader('to_answer', 1) }), 3);
  assert.equal(progress({ reader: reader('answered') }), 1);
});
