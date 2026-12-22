// Pure unit tests: "What this agent read" — the read-only panel of the welcome sheet a session
// received at its start. The full and the short form, a session with no sheet recorded (a text,
// not an error), a session of another account, the sheet shown as text (HTML and Markdown kept
// verbatim), the menu item: offered on the Sessions screen for an own session, running or
// ended; greyed with its reason elsewhere; absent from the trimmed menu of a thread.
// (session-welcome-pure.js and session-actions-pure.js: neither DOM nor network.)
//
// COMMAND (from the repository root):
//   node --test tests/front/sessions/session-welcome.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';

const W = await import(new URL(
  '../../../web/js/sessions/session-welcome-pure.js', import.meta.url).href);
const P = await import(new URL(
  '../../../web/js/sessions/session-actions-pure.js', import.meta.url).href);
const I = await import(new URL(
  '../../../web/js/i18n/i18n-pure.js', import.meta.url).href);

// The labels are asserted in English: the catalogue is read in the language of the reader.
I.setAppLanguage('en');

const f = () => {};
const welcome = (x) => ({ session_id: 10, tool: 'claude-code', source: 'launch',
  body: 'You are an agent of Odea.', characters: 11800, bytes: 12000, max_characters: 12000,
  max_bytes: 12000, short: false, served_at: '2026-12-22T10:14:00Z', ...x });
const session = (x) => ({ id: 10, code: 'bobaj', handle: 'nexus-claude@host', ended_at: null,
  tool: 'claude-code', hot_effort: true, requested_effort: null,
  end: { mode: 'process', via: 'lancement' }, threads: { open: [], closed: [] }, handoff: null, ...x });
const item = (items, debut) => items.find((i) => i !== '-' && i.label.startsWith(debut));
const WELCOME_LABEL = 'What this agent read';

// -- the facts of the panel -------------------------------------------------------------

test('full form: date, size, characters and form of the sheet', () => {
  const facts = W.welcomeFacts(welcome(), 'en');
  assert.equal(facts.size, '12 KB');
  assert.equal(facts.characters, '11,800 characters');
  assert.equal(facts.form, 'full sheet');
  assert.match(facts.when, /^received /);
});

test('short form: the form says so, and one character is singular', () => {
  const facts = W.welcomeFacts(welcome({ short: true, characters: 1, bytes: 300 }), 'en');
  assert.equal(facts.form, 'short sheet');
  assert.equal(facts.characters, '1 character');
  assert.equal(facts.size, '300 B');
});

test('an unreadable date gives an empty "when", never an error', () => {
  const facts = W.welcomeFacts(welcome({ served_at: 'not a date' }), 'en');
  assert.equal(facts.when, '');
  assert.equal(facts.form, 'full sheet');
});

// -- a sheet that cannot be read ----------------------------------------------------------

test('no sheet recorded: a text, not an error', () => {
  const e = { status: 404, body: { error: 'welcome_not_served' } };
  assert.equal(W.welcomeOutcome(e), 'none');
  assert.equal(W.welcomeNoticeText('none'), 'Odea has no sheet for this session.');
});

test('a 404 for another reason is an error, not the "no sheet" text', () => {
  const e = { status: 404, body: { error: 'unknown_session' } };
  assert.equal(W.welcomeOutcome(e), 'error');
  assert.equal(W.welcomeNoticeText('error'), null);
});

test('a session of another account: refused, with its own sentence', () => {
  const e = { status: 403, body: { error: 'access_denied' } };
  assert.equal(W.welcomeOutcome(e), 'denied');
  assert.equal(W.welcomeNoticeText('denied'), 'This sheet is not available from your account.');
});

test('an expired sign-in is not shown as an error; a network failure is', () => {
  assert.equal(W.welcomeOutcome({ status: 401, body: null }), 'signed_out');
  assert.equal(W.welcomeOutcome({ status: 0, body: null }), 'error');
  assert.equal(W.welcomeOutcome(null), 'error');
});

// -- the sheet is text -------------------------------------------------------------------

test('a sheet containing HTML and Markdown is kept verbatim: it is text', () => {
  const body = '# Rules\n<script>alert(1)</script> <b>bold</b> **x** [link](http://a)';
  assert.equal(W.welcomeText(welcome({ body })), body);
});

test('the panel shows the sheet as text, whatever it holds', () => {
  const body = '<img src=x onerror=alert(1)>\n## not a title';
  assert.deepEqual(W.welcomeView(welcome({ body })), { format: 'text', text: body });
});

// -- the menu item -------------------------------------------------------------------------

test('offered on the Sessions screen for an own session, running', () => {
  const r = item(P.sessionItems(session(), { bienvenue: f }), WELCOME_LABEL);
  assert.equal(r.desactive, false);
  assert.equal(typeof r.action, 'function');
});

test('offered for an own session that has ended: its record stays readable', () => {
  const s = session({ ended_at: '2026-12-21T18:00:00Z', end: { mode: 'none', reason_code: 'session_ended' } });
  const r = item(P.sessionItems(s, { bienvenue: f }), WELCOME_LABEL);
  assert.equal(r.desactive, false);
});

test('greyed with its reason where the sheet is not offered (Network sheet, no action)', () => {
  const r = item(P.sessionItems(session(), { terminer: f }), WELCOME_LABEL);
  assert.equal(r.desactive, true);
  assert.equal(r.aide, 'unavailable here');
});

test('a session unknown to the Sessions view (someone else’s) is greyed with its reason', () => {
  const r = item(P.sessionItems(null, { bienvenue: f }), WELCOME_LABEL);
  assert.equal(r.desactive, true);
  assert.equal(r.aide, 'session unknown to the Sessions view');
});

test('a whole agent has no sheet of its own: greyed', () => {
  const r = item(P.sessionItems(null, { agent: true, bienvenue: f }), WELCOME_LABEL);
  assert.equal(r.desactive, true);
});

test('absent from the trimmed menu of a thread', () => {
  const items = P.threadSessionItems(session(), { bienvenue: f, retirer: f, terminer: f, renommer: f });
  assert.equal(item(items, WELCOME_LABEL), undefined);
});
