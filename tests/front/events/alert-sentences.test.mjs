// The alert card says the same as the line it stands for (#1163): the suspended
// automatic handoffs and the end of an unknown session have their own sentence,
// and a moved credit without a cause carries no empty parentheses.
import assert from 'node:assert/strict';
import { test as nodeTest } from 'node:test';

import { classifyEvent, eventRendering } from '../../../web/js/events/events-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
const test = (name, body) => nodeTest(name, async (t) => { try { await body(t); } finally { setAppLanguage('fr'); } });

const sys = (event, event_data) => ({ id: 1, kind: 'system', event, event_data, content: '' });

test('the alert of suspended automatic handoffs says so, not that a launch failed', () => {
  setAppLanguage('fr');
  const m = sys('launch_failed', { abandoned_auto: 3 });
  assert.equal(classifyEvent(m).action, 'Relèves automatiques suspendues après 3 tentatives échouées');
  assert.equal(classifyEvent(m).action, eventRendering(m).texte);
  setAppLanguage('en');
  assert.equal(classifyEvent(m).action, 'Automatic handoffs suspended after 3 failed attempts');
});

test('the alert of the end of an unknown session does not name "a session" as a name', () => {
  setAppLanguage('fr');
  const m = sys('end_failed', { action: 12, reason: 'machine absente' });
  assert.equal(classifyEvent(m).action, 'La fin d’une session a échoué');
  assert.equal(classifyEvent(m).subtitle, 'machine absente');
  setAppLanguage('en');
  assert.equal(classifyEvent(m).action, 'Ending a session failed');
  const known = sys('end_failed', { action: 12, session: 'a@m#Dev', reason: 'x' });
  assert.match(classifyEvent(known).action, /Dev/);
});

test('a moved credit without a cause has no empty parentheses', () => {
  const m = sys('invited', { cause: 'credit_moved', credit_moved: { session: 'a@m#Dev', provider: 'anthropic', tool: 'codex', model: 'm1' } });
  setAppLanguage('fr');
  assert.equal(eventRendering(m).texte, 'Dev a été déplacée de Claude vers codex/m1');
  setAppLanguage('en');
  assert.equal(eventRendering(m).texte, 'Dev was moved from Claude to codex/m1');
});
