
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

import { measureState, contextText, contextTitle } from '../../../web/js/sessions/sessions-pure.js';

test('measureState: the four states, never silent', () => {
  assert.equal(measureState(null), null);
  assert.equal(measureState({}), 'non_mesuree');
  assert.equal(measureState({ state: 'failed', reason: 'invalid uri authority' }), 'echec');
  assert.equal(measureState({ context_used: 2253319, nature: 'cumulative' }), 'cumul');
  assert.equal(measureState({ context_used: 120000, percent: 12 }), 'mesuree');
  assert.equal(measureState({ context_used: 120000, percent: 12, value_stale: true }), 'perimee');
  assert.equal(measureState({ context_used: 120000, percent: null }), 'sans_fenetre');
  // Values beyond the window must report 'depasse', never '225 %' (pre-nature bug).
  assert.equal(measureState({ context_used: 2253319, percent: null,
    context_max: 1000000, nature: 'remplissage' }), 'depasse');
});

test('contextText: honest in every state', () => {
  assert.equal(contextText(null), '—');
  assert.equal(contextText({ state: 'failed', reason: 'x' }), 'échec');
  assert.equal(contextText({ context_used: 2253319, nature: 'cumulative' }), 'non mesurable');
  assert.equal(contextText({ context_used: 120000, percent: null }), '120 k');
  assert.equal(contextText({ context_used: 120000, percent: 12 }), '12 %');
  assert.equal(contextText({}), '—');
});

test('contextTitle: reason, nature, unknown window', () => {
  assert.ok(contextTitle({ state: 'failed', reason: 'lecture sqlite échouée' })
    .includes('mesure en échec : lecture sqlite échouée'));
  assert.ok(contextTitle({ context_used: 1, nature: 'cumulative' })
    .includes('Cursor ne dit pas le remplissage courant du contexte'));
  assert.ok(contextTitle({ context_used: 120000, percent: null })
    .includes('fenêtre inconnue'));
  assert.ok(contextTitle({ context_used: 1, percent: 1, context_max: 1000000 })
    .includes('de 1 M'));
  assert.ok(contextTitle({ context_used: 1, percent: 1, value_stale: true })
    .includes("plus d’une heure"));
});
