// Pure unit tests: the Machines screen (formerly "Postes") — inventory folded when
// everything is confirmed, sessions summarized per repository instead of being
// listed, what sessions can do once per tool (machines-pure.js — no import, neither
// DOM nor network).
//
// COMMAND (from the repository root):
//   node tests/front/machines/machines.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const modulePath = fileURLToPath(new URL(
  '../../../web/js/machines/machines-pure.js', import.meta.url));
let P;
try { P = await import(modulePath); } catch (e) { console.error(`FAIL: ${e.message}`); process.exit(1); }

let n = 0; let failures = 0;
function check(name, f) {
  n += 1;
  try { f(); } catch (e) { failures += 1; console.error(`FAIL: ${name}\n  ${e.message}`); }
}

// -- the accounts of the Subscriptions screen ---------------------------------------------

check('subscriptions: a bare account with unknown filling is hidden unless it is the only one', () => {
  const acct = (provider, filling_known) => ({ provider, filling_known });
  const shown = (...c) => P.shownAccounts(c).map((x) => x.provider);
  assert.deepEqual(shown(acct('anthropic', true), acct('openai', false)), ['anthropic']);
  assert.deepEqual(shown(acct('openai', false)), ['openai']);
  // A local account of a known provider stays: it is the one to attach.
  assert.deepEqual(shown(acct('anthropic', true), acct('anthropic', false), acct('xai', false)), ['anthropic', 'anthropic']);
});

// -- sessions per repository ------------------------------------------------------------

// -- removal ------------------------------------------------------------------------------

check('removal: reason counter, 1 to 300 characters', () => {
  assert.equal(P.reasonCounter(''), '0 / 300');
  assert.equal(P.withdrawalCause('').ok, false);
  assert.equal(P.withdrawalCause('   ').ok, false);
  assert.equal(P.withdrawalCause('a').ok, true);
  assert.equal(P.reasonCounter('a'), '1 / 300');
  assert.equal(P.reasonCounter('  ab  '), '2 / 300');
  assert.equal(P.withdrawalCause('x'.repeat(300)).ok, true);
  assert.equal(P.reasonCounter('x'.repeat(300)), '300 / 300');
  assert.equal(P.withdrawalCause('x'.repeat(301)).ok, false);
});

check('removal: one human label per server refusal', () => {
  const ops = P.refusalLabel('operator_not_removable');
  const already = P.refusalLabel('already_removed');
  const unknown = P.refusalLabel('not_found');
  const field = P.refusalLabel('invalid_field');
  const other = P.refusalLabel('autre');
  for (const label of [ops, already, unknown, field, other]) assert.equal(typeof label, 'string');
  assert.match(ops, /pas une machine/);
  assert.match(already, /déjà retirée/);
  assert.match(unknown, /inconnue/);
  assert.match(field, /1 et 300/);
  assert.equal(new Set([ops, already, unknown, field, other]).size, 5);
});

check('removal: success summary, including plural', () => {
  assert.equal(P.withdrawalSummary('nomade', 0), 'nomade retirée · aucune session terminée');
  assert.equal(P.withdrawalSummary('nomade', 1), 'nomade retirée · 1 session terminée');
  assert.equal(P.withdrawalSummary('nomade', 3), 'nomade retirée · 3 sessions terminées');
});

check('removal: retired=true page keeps only retired machines', () => {
  const r = P.removedMachines([
    { name: 'demo', retired_at: null },
    { name: 'ancien', retired_at: '2026-10-10T09:00:00' },
    null,
  ]);
  assert.deepEqual(r.map((m) => m.name), ['ancien']);
  assert.deepEqual(P.removedMachines(null), []);
});

console.log(`${n - failures}/${n} cases`);
process.exit(failures ? 1 : 0);
