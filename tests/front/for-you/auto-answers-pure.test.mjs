// Pure unit tests: the automatic answers of "For You" — the closed list of thresholds and the
// step that raises one, the time a card leaves (a time of day, never a countdown), the figures
// of a threshold, the notice of automatic mode, and the rules of a correction.
//
// COMMAND (from the repository root):
//   node --test tests/front/for-you/auto-answers-pure.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/for-you/auto-answers-pure.js', import.meta.url)));

test('thresholds are the closed list, strictest first', () => {
  assert.deepEqual([...P.THRESHOLDS], ['never', 'from_95', 'from_90', 'from_80']);
});

test('an unknown or absent threshold reads as never', () => {
  assert.equal(P.normalizeThreshold('from_90'), 'from_90');
  assert.equal(P.normalizeThreshold(undefined), 'never');
  assert.equal(P.normalizeThreshold('bogus'), 'never');
});

test('raising a threshold steps one level stricter, and stops at never', () => {
  assert.equal(P.raiseTarget('from_80'), 'from_90');
  assert.equal(P.raiseTarget('from_90'), 'from_95');
  assert.equal(P.raiseTarget('from_95'), 'never');
  assert.equal(P.raiseTarget('never'), null);
  assert.equal(P.raiseTarget('bogus'), null);
});

test('the departure is a time of day, read through the interface formatter', () => {
  const fmt = (d) => d.toISOString().slice(11, 16);
  const text = P.departureText('2026-12-22T14:24:00Z', fmt);
  assert.ok(text && text.includes('14:24'), `expected the time in ${text}`);
  assert.equal(P.departureText('', fmt), null);
  assert.equal(P.departureText(undefined, fmt), null);
  assert.equal(P.departureText('pas une date', fmt), null);
});

test('the departure text uses the formatter it is given, not a countdown', () => {
  const text = P.departureText('2026-12-22T14:24:00Z', () => 'HH:MM');
  assert.ok(text && text.includes('HH:MM'));
});

test('figures: never has none, unknown values are dropped, strictest first, with totals', () => {
  const rows = P.figuresRows([
    { threshold: 'from_80', option_1: 3, other_option: 1, text_only: 2 },
    { threshold: 'never', option_1: 9, other_option: 9, text_only: 9 },
    { threshold: 'bogus', option_1: 9, other_option: 9, text_only: 9 },
    { threshold: 'from_95', option_1: 5, other_option: 0, text_only: 0 },
  ]);
  assert.deepEqual(rows.map((r) => r.threshold), ['from_95', 'from_80']);
  assert.deepEqual(rows[1], { threshold: 'from_80', option1: 3, other: 1, textOnly: 2, total: 6 });
});

test('figures: an absent list gives no rows', () => {
  assert.deepEqual(P.figuresRows(null), []);
  assert.deepEqual(P.figuresRows(undefined), []);
});

test('the notice of automatic mode appears only while a threshold is on', () => {
  assert.equal(P.automaticModeNotice('never'), null);
  assert.equal(P.automaticModeNotice(undefined), null);
  assert.ok(P.automaticModeNotice('from_90'));
});

test('a correction needs a sent answer: a corrected one or a held one is refused', () => {
  const form = { body: 'autre chose', options: [] };
  assert.deepEqual(P.correctionCheck(form, { status: 'corrected' }), { ok: false, reason: 'not_sent' });
  assert.deepEqual(P.correctionCheck(form, { status: 'held' }), { ok: false, reason: 'not_sent' });
  assert.deepEqual(P.correctionCheck(form, { status: 'sent' }), { ok: true });
});

test('a correction states an option, a text, or both — never nothing', () => {
  assert.deepEqual(P.correctionCheck({ body: '   ', options: [] }, { status: 'sent' }),
    { ok: false, reason: 'empty' });
  assert.deepEqual(P.correctionCheck({ body: '', options: [1] }, { status: 'sent' }), { ok: true });
  assert.deepEqual(P.correctionCheck({ body: 'texte', options: [] }, { status: 'sent' }), { ok: true });
});

test('the options of a correction are distinct whole numbers', () => {
  const sent = { status: 'sent' };
  assert.deepEqual(P.correctionCheck({ body: '', options: [-1] }, sent), { ok: false, reason: 'invalid_option' });
  assert.deepEqual(P.correctionCheck({ body: '', options: [0.5] }, sent), { ok: false, reason: 'invalid_option' });
  assert.deepEqual(P.correctionCheck({ body: '', options: [1, 1] }, sent), { ok: false, reason: 'invalid_option' });
});

test('after a correction: raise when a stricter step exists; stop whenever automatic answers are on', () => {
  const f = (threshold, project_id = null, threshold_scope = 'global') => ({ threshold, project_id, threshold_scope });
  assert.deepEqual(P.correctionOffers(f('from_80')), ['raise', 'stop']);
  assert.deepEqual(P.correctionOffers(f('from_80', 7, 'project')), ['raise', 'stop']);
  assert.deepEqual(P.correctionOffers(f('from_95')), ['raise', 'stop']);
  assert.deepEqual(P.correctionOffers(f('never')), []);
  assert.deepEqual(P.correctionOffers(f('never', 7, 'project')), []);
});

test('a raise writes the setting that governs the card: its project when the project sets one', () => {
  assert.deepEqual(P.offerTarget('raise', { threshold: 'from_90', threshold_scope: 'project', project_id: 7 }),
    { scope: 'project', projectId: 7, threshold: 'from_95' });
  assert.deepEqual(P.offerTarget('raise', { threshold: 'from_90', threshold_scope: 'global', project_id: 7 }),
    { scope: 'global', projectId: null, threshold: 'from_95' });
  assert.deepEqual(P.offerTarget('raise', { threshold: 'from_95', threshold_scope: 'global', project_id: null }),
    { scope: 'global', projectId: null, threshold: 'never' });
  assert.equal(P.offerTarget('raise', { threshold: 'never', threshold_scope: 'global', project_id: null }), null);
});

test('a stop turns off the card project when it has one, else the global threshold', () => {
  assert.deepEqual(P.offerTarget('stop', { threshold: 'from_80', threshold_scope: 'global', project_id: 7 }),
    { scope: 'project', projectId: 7, threshold: 'never' });
  assert.deepEqual(P.offerTarget('stop', { threshold: 'from_80', threshold_scope: 'global', project_id: null }),
    { scope: 'global', projectId: null, threshold: 'never' });
});

test('the offer labels name the project for a stop on a card that has one', () => {
  assert.equal(P.offerLabelKey('stop', { project_id: 7 }), 'aa.stop_project');
  assert.equal(P.offerLabelKey('stop', { project_id: null }), 'aa.stop');
  assert.equal(P.offerLabelKey('raise', { project_id: 7 }), 'aa.raise');
  assert.equal(P.offerTipKey('stop', { project_id: 7 }), 'aa.stop_project_tip');
  assert.equal(P.offerTipKey('stop', { project_id: null }), 'aa.stop_tip');
  assert.equal(P.offerTipKey('raise', { project_id: null }), 'aa.raise_tip');
});

test('the automatic answer is searched among the latest excerpts, not only the first', () => {
  const ex = [
    { content: 'correction', automatic: undefined },
    { request_id: 7, automatic: true, excerpt: 'réponse' },
    { request_id: 3, automatic: false },
  ];
  assert.equal(P.automaticExcerpt(ex).request_id, 7);
  assert.equal(P.automaticExcerpt([{ automatic: true }]), null, 'no card, no box');
  assert.equal(P.automaticExcerpt([]), null);
  assert.equal(P.automaticExcerpt(undefined), null);
});

test('the box stage: closed, reading, failed (retry), not sent, the form, then done', () => {
  const base = { open: false, reading: false, facts: null, done: false };
  assert.equal(P.correctionStage(base), 'closed');
  assert.equal(P.correctionStage({ ...base, open: true, reading: true }), 'reading');
  assert.equal(P.correctionStage({ ...base, open: true }), 'failed');
  assert.equal(P.correctionStage({ ...base, open: true, facts: { status: 'corrected' } }), 'not_sent');
  assert.equal(P.correctionStage({ ...base, open: true, facts: { status: 'sent' } }), 'form');
  assert.equal(P.correctionStage({ ...base, open: true, facts: { status: 'sent' }, done: true }), 'done');
});

test('after a correction the stage stays done on a later read of the card', () => {
  // A redraw rebuilds the nodes from the same state: the stage does not go back to the form.
  const s = { open: true, reading: false, facts: { status: 'sent' }, done: true };
  assert.equal(P.correctionStage(s), 'done');
  assert.equal(P.correctionStage({ ...s }), 'done');
});
