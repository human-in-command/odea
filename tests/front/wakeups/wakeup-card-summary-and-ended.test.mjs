// Pure unit tests: the always visible "Réveils" card, creation from the interface and
// the list of recently finished ones — wakeups-pure.js (no import, neither DOM nor
// network). The creation action re-reads the thread (odea:change):
// change-pure.js.
//
// COMMAND (from the repository root):
//   node tests/front/wakeups/wakeup-card-summary-and-ended.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/';
let P; let C;
try {
  P = await import(fileURLToPath(new URL(dossier + 'wakeups/wakeups-pure.js', import.meta.url)));
  C = await import(fileURLToPath(new URL(dossier + 'core/change-pure.js', import.meta.url)));
} catch (e) { console.error(`FAILURE: ${e.message}`); process.exit(1); }

let n = 0; let failures = 0;
function cas(name, f) {
  n += 1;
  try { f(); } catch (e) { failures += 1; console.error(`FAILURE: ${name}\n  ${e.message}`); }
}

cas('the card title: empty, active, finished', () => {
  assert.equal(P.cardSummary([], []), 'Aucun réveil');
  assert.equal(P.cardSummary(undefined, undefined), 'Aucun réveil');
  assert.equal(P.cardSummary([{}], []), '1 actif');
  assert.equal(P.cardSummary([{}, {}], []), '2 actifs');
  assert.equal(P.cardSummary([], [{}, {}, {}]), 'aucun actif · 3 terminés (24 h)');
  assert.equal(P.cardSummary([{}], [{}]), '1 actif · 1 terminé (24 h)');
});

const fini = { number: 2, body: 'appeler', end_label: 'terminé', finished_label: '16:01', times: 1,
  set_by: 'emma@host', set_by_session: null };

cas('the line of a finished wake-up: how and when', () => {
  assert.equal(P.terminatedLine(fini), 'terminé 16:01 · 1 fois');
  assert.equal(P.terminatedLine({ ...fini, end_label: 'retiré', times: 0 }), 'retiré 16:01');
  assert.equal(P.terminatedLine({ ...fini, end_label: 'arrêté : fil fermé', times: 3 }),
    'arrêté : fil fermé 16:01 · 3 fois');
});

cas('the signature also counts finished ones', () => {
  const r = { number: 1, body: 'a', next_label: '20:40', cadence: 'c', times: 0, set_by: 'x' };
  assert.equal(P.wakeupsSig([r], [fini]), P.wakeupsSig([r], [{ ...fini, fin_a: 'autre' }]));
  assert.notEqual(P.wakeupsSig([r], [fini]), P.wakeupsSig([r], []));
  assert.notEqual(P.wakeupsSig([r], [fini]), P.wakeupsSig([r], [{ ...fini, end_label: 'retiré' }]));
  assert.equal(P.wakeupsSig(undefined, undefined), P.wakeupsSig([], []));
});

cas('creating a wake-up from the sheet: this thread and the thread list re-read', () => {
  const x = C.actionScope('POST', '/api/v3/ui/threads/88/wakeups');
  assert.ok(x);
  assert.deepEqual([x.threads, x.thread, x.pourtoi, x.sessions], [true, 88, false, false]);
});

console.log(`${n - failures}/${n} cases`);
process.exit(failures ? 1 : 0);
