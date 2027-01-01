import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { noChoiceHeld, systemViews } from '../../../web/js/for-you/for-you-system-pure.ts';
import { entryHeader, entryOutcomeText, entryText, entryTitle } from '../../../web/js/for-you/for-you-frieze-pure.ts';

const names = { session: (a) => a.session_role || a.handle, agent: (a) => a, tool: (t) => t };
const at = '2026-12-30T09:00:00Z';
const expires = '2026-12-30T10:00:00Z';

const secret = (over = {}) => ({
  id: 7, label: 'deploy key', sender: 'builder@poste', sender_session_code: 'ab12', sender_role: null,
  recipient: 'taker@poste', recipient_session_id: 9, recipient_tool: 'claude-code', recipient_owner: 'Bob',
  recipient_teams: [], thread_id: 42, thread_subject: 'Release', requested_at: at, expires_at: expires, ...over,
});

const session = (over = {}) => ({
  id: 3, session_id: 9, session_code: 'ab12', role: null, tool: 'claude-code', machine: 'poste',
  last_activity_at: null, thread_id: 42, thread_subject: 'Release', requester: 'reviewer@poste',
  reason: 'The work is done.', requested_at: at, state: 'pending', connector_step: 'none', ...over,
});

const viewsOf = (data) => systemViews(data, names);
const byKey = (views, key) => views.find((v) => v.key === key);

test('a blocked secret is a system card that asks, with its two answers and no automatic one', () => {
  setAppLanguage('en');
  const view = byKey(viewsOf({ secret_approvals: [secret()] }), 'sys-secret-7');
  assert.ok(view, 'the secret is a system view');
  assert.equal(view.asks, true);
  assert.equal(view.urgent, true);
  assert.equal(view.seen, null, 'no automatic answer: no seen action');
  assert.deepEqual(view.choices.map((c) => [c.id, c.path]), [
    ['approve', '/api/v3/ui/secret-approvals/7/approve'],
    ['refuse', '/api/v3/ui/secret-approvals/7/refuse'],
  ]);
  for (const choice of view.choices) {
    assert.equal(choice.stays, undefined, 'a choice does not stay open by itself');
    assert.equal(choice.result, undefined, 'a choice does not answer for the stack');
  }
});

test('the consequence of a yes is written on the card for both secret and session end', () => {
  setAppLanguage('en');
  const [secretView] = viewsOf({ secret_approvals: [secret()] });
  assert.ok(secretView.choices.every((c) => typeof c.detail === 'string' && c.detail.length > 0));
  assert.equal(secretView.choices[0].detail, 'The recipient gets it.', 'the yes states its consequence');
  const pending = byKey(viewsOf({ session_ends: [session()] }), 'sys-session_end-3');
  assert.ok(pending.choices.every((c) => typeof c.detail === 'string' && c.detail.length > 0));
  assert.match(pending.choices[0].detail, /closes the session/);
});

test('a pending session end asks and says nothing ends until the owner chooses', () => {
  setAppLanguage('en');
  const view = byKey(viewsOf({ session_ends: [session()] }), 'sys-session_end-3');
  assert.equal(view.asks, true);
  assert.equal(view.seen, null);
  assert.deepEqual(view.choices.map((c) => c.path), [
    '/api/v3/ui/session-termination-requests/3/approve',
    '/api/v3/ui/session-termination-requests/3/refuse',
  ]);
  assert.ok(!view.lines.some((line) => /Waiting for your answer/.test(line)), 'no status line on a pending request');
  assert.ok(view.lines.includes('The work is done.'), 'the reason stays on the card');
});

test('an ending or stalled session end is shown again, under a key the sent answer does not hide', () => {
  setAppLanguage('en');
  const ending = byKey(viewsOf({ session_ends: [session({ state: 'ending', connector_step: 'in_progress' })] }), 'sys-session_end-3-answered');
  assert.equal(ending.asks, false);
  assert.equal(ending.choices.length, 0);
  assert.ok(ending.lines.includes('Ending: the connector is closing the session.'));
  assert.ok(ending.lines.includes('The work is done.'));
  const stalled = byKey(viewsOf({ session_ends: [session({ state: 'stalled', connector_step: 'failed' })] }), 'sys-session_end-3-answered');
  assert.equal(stalled.asks, false);
  assert.ok(stalled.lines.some((line) => /^Not ended: the connector could not end the session/.test(line)));
});

test('nothing is preselected: a card starts with no answer chosen', () => {
  assert.deepEqual(noChoiceHeld(), { id: null, reason: '' });
});

test('the header keeps only the deadline; the destruction phrase is the last body line', () => {
  for (const lang of ['en', 'fr']) {
    setAppLanguage(lang);
    const [view] = viewsOf({ secret_approvals: [secret()] });
    assert.ok(view.until, 'header has a deadline');
    assert.ok(!view.until.includes('détruit') && !view.until.includes('destroyed'), 'header holds only the deadline');
    const last = view.lines[view.lines.length - 1];
    assert.ok(last, 'there is a last body line');
    assert.ok(last.includes('détruit') || last.includes('destroyed'), 'last body line is the destruction phrase');
  }
  setAppLanguage('en');
});

test('the secret and session-end texts exist in both languages', () => {
  for (const lang of ['en', 'fr']) {
    setAppLanguage(lang);
    const [view] = viewsOf({ secret_approvals: [secret()] });
    assert.ok(view.title && view.choices.every((c) => c.label && c.detail));
    const end = byKey(viewsOf({ session_ends: [session()] }), 'sys-session_end-3');
    assert.ok(end.choices.every((c) => c.label && c.detail));
  }
  setAppLanguage('en');
});

test('a settled secret or session end is read in the history with its outcome', () => {
  setAppLanguage('en');
  const given = { kind: 'secret_approval', id: 7, sub_state: 'approved', outcome: 'approved', title: '', summary: '', detail: '',
    thread_id: 42, thread_subject: 'Release', actor_handle: 'builder@poste', decided_at: at, created_at: at };
  assert.equal(entryTitle(given), 'Secret for Release');
  assert.equal(entryOutcomeText(given), 'Approved');
  assert.equal(entryHeader(given)[0], 'Release');
  const ended = { kind: 'session_end', id: 3, sub_state: 'refused', outcome: 'denied', title: 'ab12', summary: '',
    detail: 'The work is done.', machine_name: 'poste', actor_handle: 'reviewer@poste', decided_at: at, created_at: at };
  assert.equal(entryTitle(ended), 'End of session ab12');
  assert.equal(entryOutcomeText(ended), 'Denied');
  assert.equal(entryText(ended), 'The work is done.');
});
