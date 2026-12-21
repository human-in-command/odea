// Pure unit tests: leaving a thread with a reason — the mandatory reason (200 characters at
// most, counter). departure-pure.js: neither DOM nor network.
//
// COMMAND (from the repository root):
//   node tests/front/participants/departure-reason.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/participants/';
let D;
try {
  D = await import(fileURLToPath(new URL(dossier + 'departure-pure.js', import.meta.url)));
} catch (e) { console.error(`FAILED: ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAILED: ${nom}\n  ${e.message}`); }
}

// -- the reason -------------------------------------------------------------------------

cas('reason: 200 characters at most', () => { assert.equal(D.CAUSE_MAX, 200); });

cas('reason: empty or blank -> rejected; otherwise kept and trimmed', () => {
  assert.equal(D.validCause('').ok, false);
  assert.equal(D.validCause('   \n ').ok, false);
  assert.deepEqual(D.validCause('  fini ici  '), { ok: true, texte: 'fini ici', longueur: 8, reste: 192 });
});

cas('reason: over 200 -> rejected (counter turns negative)', () => {
  const r = D.validCause('x'.repeat(201));
  assert.equal(r.ok, false);
  assert.equal(r.reste, -1);
  assert.equal(D.validCause('x'.repeat(200)).ok, true);
});

cas('reason: the counter', () => {
  assert.equal(D.reasonCounter(''), '0 / 200');
  assert.equal(D.reasonCounter('abc'), '3 / 200');
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
