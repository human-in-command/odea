
import assert from 'node:assert/strict';
import { test as nodeTest } from 'node:test';

import { eventRendering } from '../../../web/js/events/events-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
const test = (name, body) => nodeTest(name, async (t) => { try { await body(t); } finally { setAppLanguage('fr'); } });

const sys = (event_data) => ({ id: 1, kind: 'system', event: 'invited', event_data, content: '' });

test('a waiting line without a subscription says the session waits', () => {
  const m = sys({ cause: 'turn_cut_wait', credit: { session: 'A session' } });
  setAppLanguage('fr');
  assert.equal(eventRendering(m).texte, 'Une session attend : limite d’usage atteinte');
  setAppLanguage('en');
  assert.equal(eventRendering(m).texte, 'A session waits: usage limit reached');
});

test('a moved line without a tool says the session changed', () => {
  const m = sys({ cause: 'credit_moved', credit_moved: { session: 'A session' } });
  setAppLanguage('fr');
  assert.equal(eventRendering(m).texte, 'Une session a changé');
  setAppLanguage('en');
  assert.equal(eventRendering(m).texte, 'A session changed');
});
