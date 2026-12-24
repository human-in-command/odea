import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import {
  anchorToSend, answerAction, answerCount, answerLines, passageLeft, sendDeckAnswer, typedAnswers, typedBlockIds,
} from '../../../web/js/decks/decks-answer-pure.js';
import { watchedDrafts } from '../../../web/js/decks/decks-review-pure.js';

const CHOICES = [{ key: 'kept', label: 'Keep it' }, { key: 'to_redo', label: 'Redo it', resume: true }];
const panel = (id, status) => ({ id, type: 'text', content: 'A', status, choices: CHOICES });

function draftStore(blockDrafts = {}, documentDraft = '') {
  const blocks = new Map(Object.entries(blockDrafts).map(([id, text]) => [Number(id), text]));
  let doc = documentDraft;
  return {
    read: (id) => blocks.get(id) || '',
    keep: (id, v) => { if (v) blocks.set(id, v); else blocks.delete(id); },
    readDocument: () => doc,
    keepDocument: (_id, v) => { doc = v; },
    leftOnBlocks: () => [...blocks].filter(([, t]) => t).map(([id, t]) => [id, t]),
    document: () => doc,
  };
}

test('the texts typed and not kept are listed in deck order, a blank one is nothing', () => {
  const blocks = [panel(3, 'to_review'), panel(1, 'to_review'), panel(2, 'to_review')];
  const drafts = draftStore({ 1: 'on one', 2: '   ', 3: 'on three' });
  assert.deepEqual(typedAnswers(blocks, (id) => drafts.read(id)), [
    { id: 3, text: 'on three' },
    { id: 1, text: 'on one' },
  ]);
});

test('a text typed and not kept is counted on "Send" and makes it a send, even with every choice made', () => {
  const blocks = [panel(1, 'kept'), panel(2, 'kept')];
  assert.equal(answerAction({ blocks }), 'validate', 'every choice made, nothing typed: the deck is filed');
  assert.equal(answerAction({ blocks, typed: 1 }), 'send', 'a text typed is a remark to send');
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

test('the send goes in deck order: each text on its panel, then the general remark, then the feedback', async () => {
  const blocks = [panel(1, 'kept'), panel(2, 'kept')];
  const drafts = draftStore({ 2: 'on two', 1: 'on one' }, 'general');
  const calls = [];
  const result = await sendDeckAnswer({
    drafts, documentId: 9, blocks,
    postPanelRemark: async (id, text) => { calls.push(`panel:${id}:${text}`); },
    postRemark: async (text) => { calls.push(`general:${text}`); },
    remarks: () => 0,
    postFeedback: async (action) => { calls.push(`feedback:${action}`); return { comment: 'read' }; },
  });
  assert.deepEqual(calls, ['panel:1:on one', 'panel:2:on two', 'general:general', 'feedback:send']);
  assert.equal(result.action, 'send');
  assert.deepEqual(drafts.leftOnBlocks(), [], 'every text is kept as a remark: nothing waits in its field');
  assert.equal(drafts.document(), '');
});

test('a refusal in the middle stops the send, keeps what left, and a retry sends only what is left', async () => {
  const blocks = [panel(1, 'kept'), panel(2, 'kept'), panel(3, 'kept')];
  const drafts = draftStore({ 1: 'a', 2: 'b', 3: 'c' });
  const sent = [];
  let refuse = true;
  const send = () => sendDeckAnswer({
    drafts, documentId: 9, blocks,
    postPanelRemark: async (id, text) => {
      if (refuse && id === 2) throw new Error('refused');
      sent.push(`${id}:${text}`);
    },
    postRemark: async () => {},
    remarks: () => sent.length,
    postFeedback: async () => { sent.push('feedback'); return { comment: 'read' }; },
  });

  await assert.rejects(send(), /refused/);
  assert.deepEqual(sent, ['1:a'], 'the first text is recorded, the others are not sent');
  assert.deepEqual(drafts.leftOnBlocks(), [[2, 'b'], [3, 'c']], 'the texts not sent stay in their fields');

  refuse = false;
  await send();
  assert.deepEqual(sent, ['1:a', '2:b', '3:c', 'feedback'], 'a retry sends the two left, once each');
  assert.deepEqual(drafts.leftOnBlocks(), []);
});

test('a blank text sends nothing, and a deck with every choice made and nothing typed is filed', async () => {
  const blocks = [panel(1, 'kept')];
  const drafts = draftStore({ 1: '   ' });
  const calls = [];
  const result = await sendDeckAnswer({
    drafts, documentId: 9, blocks,
    postPanelRemark: async (id) => { calls.push(`panel:${id}`); },
    postRemark: async () => { calls.push('general'); },
    remarks: () => 0,
    postFeedback: async (action) => { calls.push(`feedback:${action}`); return {}; },
  });
  assert.deepEqual(calls, ['feedback:validate']);
  assert.equal(result.action, 'validate');
});

test('an archived panel never counts nor sends its text', () => {
  const blocks = [panel(1, null), { ...panel(2, null), archived: true }];
  const drafts = { 1: 'kept here', 2: 'archived text' };
  assert.deepEqual(typedAnswers(blocks, (id) => drafts[id] || ''), [{ id: 1, text: 'kept here' }]);
  assert.deepEqual(typedBlockIds(blocks, (id) => drafts[id] || ''), [1]);
});

test('a text typed on a passage is sent with its passage', async () => {
  const anchor = { quote: 'the passage', before: '', after: '' };
  const sent = [];
  const store = draftStore({ 1: 'a comment on the passage' }, '');
  await sendDeckAnswer({
    drafts: store, documentId: 9, blocks: [panel(1, null)],
    postPanelRemark: async (id, text, a) => { sent.push([id, text, a]); },
    anchorOf: (id) => (id === 1 ? anchor : null),
    postRemark: async () => {}, remarks: () => 0, postFeedback: async () => ({}),
  });
  assert.deepEqual(sent, [[1, 'a comment on the passage', anchor]]);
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
