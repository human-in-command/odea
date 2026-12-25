// Pure unit tests: answering from "Pour toi" a permission a session is waiting for —
// what the card shows, when Autoriser is allowed, what the answer sends (never
// "always"), the server refusals said plainly, and the signature that redraws the
// card.
//
// COMMAND (from the repository root):
//   node --test tests/front/threads/permission-answer.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
const P = await import(js('threads/permission-pure.js'));
const PT = await import(js('for-you/for-you-pure.js'));

const ENTREE = JSON.stringify({ command: 'rm -rf /tmp/essai', description: 'Lister (inoffensif)' });
const demande = (x = {}) => ({
  id: 7, type: 'permission_request', session_id: 3, tool: 'Bash', command: 'rm -rf /tmp/essai',
  command_truncated: false, input: ENTREE, input_truncated: false, input_sha256: 'a'.repeat(64),
  options: ['allow', 'deny'], since: '2026-11-12T12:00:00Z', expires_on: '2026-11-12T12:55:00Z', ...x,
});

test('a request is identified by its type; the alert card (panel 1) is not', () => {
  assert.equal(P.isRequest(demande()), true);
  assert.equal(P.isRequest({ id: 1, type: 'permission_wait', description: 'x' }), false);
  assert.equal(P.isRequest(null), false);
});

test('expanded, the command is read with its real line breaks, nothing hidden', () => {
  const e = JSON.stringify({ description: 'inoffensif', command: 'cd /tmp\nrm -rf essai', timeout: 5 });
  const c = P.inputFields(e, 'Bash');
  assert.deepEqual(c[0], { name: 'command', text: 'cd /tmp\nrm -rf essai' }); // the command first, as is
  assert.deepEqual(c.slice(1).map((x) => x.name), ['description', 'timeout']); // the other fields stay, under their name
  assert.equal(c[2].text, '5');
  assert.deepEqual(P.inputFields('pas du json {', 'Bash'), [{ name: null, text: 'pas du json {' }]);
  assert.deepEqual(P.inputFields(undefined), []);
});

test('Allow: active on a full request', () => {
  const e = P.buttonsState(demande());
  assert.deepEqual(e.allow, { visible: true, enabled: true, action: 'allow', label: 'Autoriser' });
  assert.deepEqual(e.deny, { visible: true, enabled: true });
  assert.equal(e.notice, '');
});

test('truncated input: no greyed-out button but a readable notice; deny remains possible', () => {
  const e = P.buttonsState(demande({ input_truncated: true }), { expanded: true });
  assert.equal(e.allow.visible, false);
  assert.match(e.notice, /Commande trop longue .* terminal de la session, ou refuse/);
  assert.equal(e.deny.enabled, true);
});

test('truncated command: primary action expands, then allows', () => {
  const p = demande({ command_truncated: true });
  assert.deepEqual(P.buttonsState(p).allow,
    { visible: true, enabled: true, action: 'deplier', label: 'Lire la commande entière' });
  assert.deepEqual(P.buttonsState(p, { expanded: true }).allow,
    { visible: true, enabled: true, action: 'allow', label: 'Autoriser' });
});

test('an in-flight answer disables both buttons', () => {
  const e = P.buttonsState(demande(), { inFlight: true });
  assert.equal(e.allow.enabled, false);
  assert.equal(e.deny.enabled, false);
});

test('tool that only supports deny: no Allow button', () => {
  const e = P.buttonsState(demande({ options: ['deny'] }));
  assert.equal(e.allow.visible, false);
  assert.equal(e.deny.visible, true);
});

test('the answer carries the displayed hash, the reason only with a denial, nothing else', () => {
  const p = demande();
  assert.deepEqual(P.answerBody(p, 'allow', 'ignoré'), { decision: 'allow', input_sha256: p.input_sha256 });
  assert.deepEqual(P.answerBody(p, 'deny', '  pas ici  '),
    { decision: 'deny', input_sha256: p.input_sha256, reason: 'pas ici' });
  assert.deepEqual(P.answerBody(p, 'deny', '   '), { decision: 'deny', input_sha256: p.input_sha256 });
  assert.equal(P.answerBody(p, 'deny', 'x'.repeat(900)).reason.length, 500);
  for (const d of ['toujours', 'autoriser', '']) assert.throws(() => P.answerBody(p, d));
});

test('server refusals are stated plainly; an unknown code leaves the general box', () => {
  for (const c of ['already_closed_request', 'expired', 'input_changed', 'input_truncated', 'session_ended',
    'unknown_option', 'permission_answers_disabled']) assert.ok(P.errorText(c).length > 10, c);
  assert.match(P.errorText('already_closed_request'), /première réponse fait foi/);
  assert.equal(P.errorText('autre_chose'), '');
});


test('another input redraws the card; age does not', () => {
  const base = { questions: [], threads: [], permissions: [demande()] };
  const a = PT.forYouParts(base).top;
  assert.equal(PT.forYouParts({ ...base, permissions: [demande()] }).top, a);
  assert.notEqual(PT.forYouParts({ ...base, permissions: [demande({ input_sha256: 'b'.repeat(64) })] }).top, a);
  // The alert card keeps its signature (id, description).
  const alerte = { id: 2, description: 'ls' };
  assert.notEqual(PT.forYouParts({ ...base, permissions: [alerte] }).top,
    PT.forYouParts({ ...base, permissions: [{ ...alerte, description: 'rm' }] }).top);
});

test('a choice leaves only while it can be chosen; a request over is told by its refusal', async () => {
  const P = await import(new URL('../../../web/js/threads/permission-pure.js', import.meta.url).href);
  const card = { options: ['allow', 'deny'], command_truncated: true };
  assert.equal(P.sendable(P.buttonsState(card), 'allow'), false, 'the command is still folded');
  assert.equal(P.sendable(P.buttonsState(card, { expanded: true }), 'allow'), true);
  assert.equal(P.sendable(P.buttonsState({ options: ['allow', 'deny'], input_truncated: true }), 'allow'), false);
  assert.equal(P.sendable(P.buttonsState(card), 'deny'), true);
  assert.equal(P.sendable(P.buttonsState(card), null), false);
  for (const code of ['already_closed_request', 'already_decided', 'expired', 'session_ended', 'not_found']) {
    assert.equal(P.isOver(code), true, code);
  }
  assert.equal(P.isOver('input_changed'), false);
});
