// Pure unit tests: the scheduled wake-ups of a thread — the "Réveils" card of the
// sheet and the wake-up line ("prochain …"), wakeups-pure.js (no import, neither DOM nor
// network). Removal from the sheet re-reads the thread (odea:change).
//
// COMMAND (from the repository root):
//   node tests/front/wakeups/wakeup-delivery-and-card.test.mjs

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

const r = { number: 1, body: 'regarder le run', next_label: '20:40',
  cadence: 'toutes les 20 min, de 20:20 à 23:00 (9 occurrences au plus)', times: 2,
  set_by: 'forge@host', set_by_session: 'k3' };

cas('the line of an active wake-up: next deadline, cadence, times', () => {
  assert.equal(P.wakeupLine(r),
    'prochain 20:40 · toutes les 20 min, de 20:20 à 23:00 (9 occurrences au plus) · 2 fois');
  assert.equal(P.wakeupLine({ ...r, times: 0 }),
    'prochain 20:40 · toutes les 20 min, de 20:20 à 23:00 (9 occurrences au plus)');
});

cas('who set it', () => {
  assert.equal(P.setBy(r), 'posé par forge@host #k3');
  assert.equal(P.setBy({ ...r, set_by_session: null }), 'posé par forge@host');
  assert.equal(P.setBy({ ...r, set_by: null }), '');
});

cas('the signature changes with what is displayed, not without it', () => {
  assert.equal(P.wakeupsSig([r]), P.wakeupsSig([{ ...r, fin_a: 'autre' }]));
  assert.notEqual(P.wakeupsSig([r]), P.wakeupsSig([{ ...r, next_label: '21:00' }]));
  assert.notEqual(P.wakeupsSig([r]), P.wakeupsSig([]));
  assert.equal(P.wakeupsSig(undefined), P.wakeupsSig([]));
});

cas('removing a wake-up from the sheet: this thread and the thread list re-read', () => {
  const x = C.actionScope('DELETE', '/api/v3/ui/threads/88/wakeups/3');
  assert.ok(x);
  assert.deepEqual([x.threads, x.thread, x.pourtoi, x.sessions], [true, 88, false, false]);
});

console.log(`${n - failures}/${n} cases`);
process.exit(failures ? 1 : 0);
