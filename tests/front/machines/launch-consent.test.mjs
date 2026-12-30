
import { test as nodeTest } from 'node:test';
import assert from 'node:assert/strict';
import { awaitingClickCount, awaitsConsent, launchConsentView } from '../../../web/js/machines/launch-consent-pure.ts';
import { connectedMachineBlockerLine } from '../../../web/js/machines/machines-participants-pure.ts';
import { forYouParts } from '../../../web/js/for-you/for-you-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const card = { kind: 'unprompted_actions', machine: 'workstation', tool: 'Claude Code', mine: true };
const test = (name, body) => nodeTest(name, async (t) => { try { await body(t); } finally { setAppLanguage('fr'); } });

test('the owner reads the sentence and gets the button', () => {
  setAppLanguage('fr');
  const v = launchConsentView(card);
  assert.equal(v.sentence, 'Sur cette machine, Claude Code exécutera des commandes et modifiera des fichiers sans te demander. Cela vaut aussi quand tu l’utilises toi-même dans ce mode.');
  assert.equal(v.status, '');
  assert.equal(v.canGive, true);
  setAppLanguage('en');
  assert.match(launchConsentView(card).sentence, /^On this machine, Claude Code will run commands/);
});

test('a request on its way hides the button, a failed one says why and offers it again', () => {
  setAppLanguage('en');
  const pending = launchConsentView({ ...card, request: { action_id: 1, state: 'pending' } });
  assert.equal(pending.canGive, false);
  assert.match(pending.status, /workstation/);
  const failed = launchConsentView({ ...card, request: { action_id: 1, state: 'failed', reason: 'settings are read-only' } });
  assert.equal(failed.canGive, true);
  assert.equal(failed.failed, true);
  assert.equal(failed.status, 'workstation could not record your consent: settings are read-only');
  const unexplained = launchConsentView({ ...card, request: { action_id: 1, state: 'failed' } });
  assert.equal(unexplained.status, 'workstation could not record your consent');
  setAppLanguage('fr');
  assert.equal(launchConsentView({ ...card, request: { action_id: 1, state: 'failed', reason: 'x' } }).status,
    'workstation n’a pas pu enregistrer ton consentement : x');
});

test('nobody but the owner, and nothing undescribed, gets a button', () => {
  assert.equal(launchConsentView({ ...card, mine: false }).canGive, false);
  assert.equal(launchConsentView({ ...card, kind: 'something_new' }).canGive, false);
});

test('a tool line waits only when required and still launchable', () => {
  const consent = /** @type {const} */ ({ kind: 'unprompted_actions', state: 'required' });
  assert.equal(awaitsConsent({ etat: 'confirmed', consent }), true);
  assert.equal(awaitsConsent({ etat: 'excluded', consent }), false);
  assert.equal(awaitsConsent({ etat: 'absent', consent }), false);
  assert.equal(awaitsConsent({ etat: 'removed', consent }), false);
  assert.equal(awaitsConsent({ consent: { ...consent, state: 'given' } }), false);
  assert.equal(awaitsConsent({ etat: 'confirmed' }), false);
});

test('the machine held by a consent has its own line', () => {
  setAppLanguage('en');
  const line = connectedMachineBlockerLine([{ machine: 'workstation', reason_code: 'connected_consent_required' }]);
  assert.match(line, /waiting for your consent/);
});

test('"For You" is redrawn when a consent card or its request changes', () => {
  const read = (request) => forYouParts({ launch_consents: [{ machine_id: 1, tool: 'claude-code', request }] }).top;
  assert.notEqual(read(undefined), forYouParts({}).top);
  assert.notEqual(read(undefined), read({ state: 'pending' }));
});

test('the For You title counts only the consents that wait for a click', () => {
  const cards = [
    { machine: 'workstation', tool: 'Claude Code' },
    { machine: 'laptop', tool: 'Codex', request: { action_id: 2, state: 'pending' } },
    { machine: 'server', tool: 'OpenCode', request: { action_id: 3, state: 'failed', reason: 'settings are read-only' } },
  ];
  assert.equal(awaitingClickCount(cards), 2);
  assert.equal(awaitingClickCount([]), 0);
  assert.equal(awaitingClickCount([{ machine: 'laptop', tool: 'Codex', request: { action_id: 2, state: 'pending' } }]), 0);
});
