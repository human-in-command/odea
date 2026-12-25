import { test } from 'node:test';
import assert from 'node:assert/strict';
import { lineSign, line } from '../../../web/js/documents/all-documents-groups-pure.js';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.js';

const NOW = new Date('2026-12-25T10:00:00Z');
const base = {
  id: 7, thread_id: 140, thread_subject: 'Refonte', title: 'Proposition',
  nature: 'decide', audience: 'human', state: 'new', to_review: 0,
  activity_at: '2026-12-25T07:04:00Z', seen_at: null,
  news: { added: 0, modified: 0, remarks: 0, replies: 0 },
};
const answered = { ...base, answered: true, deck_state: 'reviewed' };

test('an answered deck with state "new" never shows the "New" sign', () => {
  setAppLanguage('en');
  const nouveau = tp('docs.state_nouveau');
  const sign = lineSign(answered);
  assert.notEqual(sign.libelle, nouveau);
  assert.notEqual(sign.classe, 'neuf');
});

test('an unanswered deck with state "new" still shows the "New" sign', () => {
  setAppLanguage('en');
  const sign = lineSign({ ...base, id: 9, nature: 'read' });
  assert.equal(sign.libelle, tp('docs.state_nouveau'));
  assert.equal(sign.classe, 'neuf');
});

test('an answered reading item with state "new" never shows the "New" sign', () => {
  setAppLanguage('en');
  const reading = { ...base, id: 8, nature: 'read', answered: true, deck_state: 'reviewed' };
  const sign = lineSign(reading);
  assert.notEqual(sign.libelle, tp('docs.state_nouveau'));
  assert.notEqual(sign.classe, 'neuf');
});

test('line(): an answered item is not flagged nouveau (no dot, no bold title)', () => {
  assert.equal(line(answered, NOW).nouveau, false);
  assert.equal(line({ ...base, nature: 'read' }, NOW).nouveau, true);
});
