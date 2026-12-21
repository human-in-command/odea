// Pure unit tests: closing a thread without a conclusion — the sentence stays
// "Emma a fermé le fil", nothing made up; with a conclusion, the former texts
// do not change.
//
// COMMAND (from the repository root):
//   node --test tests/front/

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const charger = (f) => import(fileURLToPath(new URL(
  `../../../web/js/${f}`, import.meta.url)));
let E;
try {
  E = await charger('events/events-pure.js');
} catch (e) { console.error(`FAIL: ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAIL: ${nom}\n  ${e.message}`); }
}
const evt = (event, event_data, extra) => ({ id: 1, kind: 'system', event, event_data,
  content: 'texte du serveur', ...extra });
const phrase = (event, data, extra) => E.eventRendering(evt(event, data, extra)).texte;

// -- closing without a conclusion ---------------------------------------------

cas('closing: without a conclusion, "Emma a fermé le fil"', () => {
  assert.equal(phrase('closed', { actor: { name: 'Emma' }, par: 'operateur', conclusion: null }),
    'Emma a fermé le fil');
  assert.equal(phrase('closed', { actor: { name: 'Emma' }, par: 'operateur', conclusion: '' }),
    'Emma a fermé le fil');
  assert.equal(phrase('closed', { actor: { name: 'Emma' }, par: 'operateur' }),
    'Emma a fermé le fil');
});

cas('closing: with a conclusion, previous text (regression)', () => {
  assert.equal(
    phrase('closed', { actor: { name: 'Emma' }, par: 'operateur', conclusion: 'Travail terminé.' }),
    'Emma a fermé le fil — conclusion : « Travail terminé. »');
});

console.log(`${n - echecs}/${n} cas passent`);
process.exit(echecs ? 1 : 0);
