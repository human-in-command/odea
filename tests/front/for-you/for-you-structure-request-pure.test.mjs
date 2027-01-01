import assert from 'node:assert/strict';
import test from 'node:test';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { requestLines, requestRows, requestTitle, sendAnswer, heldSignature } from '../../../web/js/for-you/for-you-structure-request-pure.ts';
import { entryText, entryTitle } from '../../../web/js/for-you/for-you-frieze-pure.ts';
import { systemViews } from '../../../web/js/for-you/for-you-system-pure.ts';

setAppLanguage('en');

const plan = (heldBy) => ({ seats: [{ key: 'dev', name: 'Developer', held_by: heldBy }], threads: [], templates: [] });
const limit = { kind: 'edited', object: 'seat', key: 'dev', field: 'held_by', effect: '' };
const card = (more = {}) => ({
  id: 3, gesture: 'edit_draft', structure_id: 5, structure_name: 'Support', reason: 'Opening',
  created_at: '2027-01-04T09:00:00Z', after: { structure_id: 5, version: 3 },
  comparison: { effect: '', changes: [limit], ready: [] }, sessions_before: 2, sessions_after: 4,
  crews: [{ id: 1, name: 'Shop' }, { id: 2, name: 'Desk' }], held_seats: [], open_threads: [],
  plans: { before: plan(2), after: plan(4) }, ...more,
});
const held = (sessions) => [{ crew_id: 1, crew_name: 'Shop', seats: [{ key: 'dev', name: 'Developer', sessions }] }];
const refusal = (error, details) => Object.assign(new Error(error), { body: { error, details } });

test('a single limit change is named in the title, with what accepting does', () => {
  assert.equal(requestTitle(card()), 'Take Developer from 2 to 4 agents?');
  assert.equal(requestLines(card())[0],
    'At the Developer seat, up to 4 agents instead of 2. The crews Shop, Desk will follow version 3. The structure stays a draft.');
});

test('the rows give the total per crew and for every crew', () => {
  assert.deepEqual(requestRows(card()).map((row) => [row.before, row.after]), [['2', '4'], ['2', '4'], ['4', '8']]);
  assert.deepEqual(requestRows(card({ sessions_after: 'unlimited' })).at(-1).after, 'unlimited');
  assert.equal(requestRows(card({ crews: [] })).length, 2);
});

test('a change of mode says both modes and what the new one does', () => {
  const mode = card({ gesture: 'switch_mode', mode_before: 'observe', mode_after: 'block',
    comparison: { effect: '', changes: [], ready: [] }, crews: [{ id: 1, name: 'Shop' }] });
  assert.equal(requestLines(mode)[0], 'The mode of Shop goes from “observes” to “blocks”. It blocks what leaves the plan.');
  assert.deepEqual(requestRows(mode)[0], { label: 'Mode', before: 'observes', after: 'blocks' });
});

test('lost seats and threads opened to the outside are said', () => {
  const open_threads = [{ key: 'daily', name: 'Daily', documents: [{ key: 'rules', id: 7, title: 'House rules' }] }];
  assert.deepEqual(requestLines(card({ held_seats: held(2), open_threads })).slice(1), [
    'Would lose their seat: Developer (2) in Shop.',
    'The thread “Daily” opens to the outside with: House rules.',
  ]);
});

test('the card answers on its own routes, a reason always offered', () => {
  const [view] = systemViews({ structure_requests: [card()] }, { session: (p) => p.role, agent: (a) => a });
  assert.deepEqual(view.choices.map((choice) => choice.path), [
    '/api/v3/ui/structure-requests/3/accept', '/api/v3/ui/structure-requests/3/refuse']);
  assert.ok(view.choices.every((choice) => choice.reason.always));
  assert.equal(view.close.path, '/api/v3/ui/structure-requests/3/close');
});

const answer = async (seats, first) => {
  const sent = [];
  const outcome = await sendAnswer(async (body) => {
    sent.push(body);
    if (sent.length === 1 && first) throw first;
  }, { reason: null }, heldSignature(seats));
  return { outcome, sent };
};

test('a confirmation is sent only for the held seats the card showed', async () => {
  const same = await answer(held(2), refusal('confirmation_required', { held_seats: held(2) }));
  assert.equal(same.outcome, 'done');
  assert.deepEqual(same.sent, [{ reason: null }, { reason: null, confirm: true }]);
  const moved = await answer(held(2), refusal('confirmation_required', { held_seats: held(3) }));
  assert.equal(moved.outcome, 'moved');
  assert.equal(moved.sent.length, 1);
});

test('a request overtaken is gone, any other refusal is thrown', async () => {
  assert.equal((await answer([], refusal('stale_version'))).outcome, 'gone');
  assert.equal((await answer([], refusal('already_resolved'))).outcome, 'gone');
  await assert.rejects(answer([], refusal('forbidden')));
});

test('history names the structure and says when nothing was applied', () => {
  const entry = { kind: 'structure_request', title: 'Support', sub_state: 'outdated', summary: 'Opening' };
  assert.equal(entryTitle(entry), 'Structure “Support”');
  assert.equal(entryText(entry), 'The structure changed in the meantime: nothing is applied.');
});
