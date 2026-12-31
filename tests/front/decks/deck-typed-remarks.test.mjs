import test, { afterEach } from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import {
  anchorToSend, answerCount, answerLines, passageLeft, typedAnswers, typedBlockIds,
} from '../../../web/js/decks/decks-answer-pure.ts';
import { watchedDrafts } from '../../../web/js/decks/decks-review-pure.ts';

const CHOICES = [{ key: 'kept', label: 'Keep it' }, { key: 'to_redo', label: 'Redo it', resume: true }];
const panel = (id, status) => ({ id, type: 'text', content: 'A', status, choices: CHOICES });

afterEach(() => setAppLanguage('fr'));

test('the texts typed and not kept are listed in deck order, a blank one is nothing', () => {
  const blocks = [panel(3, 'to_review'), panel(1, 'to_review'), panel(2, 'to_review')];
  const drafts = { 1: 'on one', 2: '   ', 3: 'on three' };
  assert.deepEqual(typedAnswers(blocks, (id) => drafts[id] || ''), [
    { id: 3, text: 'on three' },
    { id: 1, text: 'on one' },
  ]);
});

test('a text typed and not kept is counted on "Send"', () => {
  const blocks = [panel(1, 'kept'), panel(2, 'kept')];
  assert.equal(answerCount({ blocks }), 2);
  assert.equal(answerCount({ blocks, typed: 1 }), 3, 'the text is on the number');
});

test('"Your answers" says "comment" on a panel with a text typed and not kept, chosen or not', () => {
  setAppLanguage('en');
  const blocks = [panel(1, 'kept'), panel(2, 'to_review')];
  const lines = answerLines(blocks, null, [1, 2]);
  assert.deepEqual(lines.map((l) => [l.kind, l.note || l.label]), [['choice', 'comment'], ['remark', 'comment']]);
  const plain = answerLines(blocks, null, []);
  assert.deepEqual(plain.map((l) => l.kind), ['choice', 'empty']);
});

test('an archived panel never counts nor sends its text', () => {
  const blocks = [panel(1, null), { ...panel(2, null), archived: true }];
  const drafts = { 1: 'kept here', 2: 'archived text' };
  assert.deepEqual(typedAnswers(blocks, (id) => drafts[id] || ''), [{ id: 1, text: 'kept here' }]);
  assert.deepEqual(typedBlockIds(blocks, (id) => drafts[id] || ''), [1]);
});

test('the draft store reports each kept text to its watcher and reads through', () => {
  const kept = [];
  const held = new Set();
  const inner = { read: (id) => (id === 3 ? 'x' : ''), keep: (id, v) => { inner.last = [id, v]; if (v) held.add(id); else held.delete(id); }, has: (id) => held.has(id) };
  const brs = watchedDrafts(inner, (id, appeared) => kept.push([id, appeared]));
  brs.keep(3, 'hello');
  brs.keep(3, 'more');
  brs.keep(3, '');
  assert.deepEqual(inner.last, [3, '']);
  assert.deepEqual(kept, [[3, true], [3, false], [3, true]]);
  assert.equal(brs.read(3), 'x');
});

test('a text left on a panel goes with the passage shown on it, else with the one kept', () => {
  const shown = { block: 1, anchor: { quote: 'shown' } };
  const kept = { quote: 'kept' };
  assert.deepEqual(anchorToSend(shown, 1, kept), { quote: 'shown' });
  assert.deepEqual(anchorToSend(shown, 2, kept), kept);
  assert.deepEqual(anchorToSend(null, 1, kept), kept);
  assert.equal(anchorToSend(null, 1, undefined), null);
});

test('a text typed on an image of a panel makes the panel a remark, as on the panel itself', () => {
  const block = { ...panel(1, null), contents: [{ id: 5, type: 'image' }] };
  const lines = answerLines([block], null, [5]);
  assert.equal(lines[0].kind, 'remark');
});

test('Send lifts the passage it sent with, and keeps another panel passage', () => {
  const shown = { block: 1, anchor: { quote: 'q' } };
  assert.equal(passageLeft(shown, 1), null);
  assert.equal(passageLeft(shown, 2), shown);
  assert.equal(passageLeft(null, 1), null);
});
