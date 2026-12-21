// Pure unit tests: the access of a thread, "Libre" or "Sur invitation"
// (access-pure.js — no import, neither DOM nor network).
//
// COMMAND (from the repository root):
//   node tests/front/threads/thread-access.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/threads/access-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const libre = { access: 'free', access_editable: true, access_reason: null };
const invit = { access: 'invitation', access_editable: true, access_reason: null };
const equipe = { access: 'invitation', access_editable: false,
  access_reason: 'Un fil d’équipe n’est jamais libre.' };

cas('accessLabel: the two required words', () => {
  assert.equal(P.accessLabel(libre), 'Libre');
  assert.equal(P.accessLabel(invit), 'Sur invitation');
  assert.equal(P.accessLabel(equipe), 'Sur invitation');
});

cas('accessLabel: missing field, unknown value, or missing thread returns null', () => {
  assert.equal(P.accessLabel({}), null);
  assert.equal(P.accessLabel({ access: 'ouvert' }), null);
  assert.equal(P.accessLabel(null), null);
});

cas('accessTooltip: free and invitation explain the difference', () => {
  assert.match(P.accessTooltip(libre), /tout agent du compte y entre seul/);
  assert.match(P.accessTooltip(invit), /sur invitation/i);
  assert.ok(!/ouvert/i.test(P.accessTooltip(libre) + P.accessTooltip(invit)));
});

cas('accessTooltip: not editable appends the reason', () => {
  const s = P.accessTooltip(equipe);
  assert.ok(s.includes('jamais libre'));
  assert.ok(s.startsWith('Sur invitation'));
});

cas('accessTooltip: editable ignores any reason; missing field returns null', () => {
  assert.ok(!P.accessTooltip({ ...libre, access_reason: 'x y z' }).includes('x y z'));
  assert.equal(P.accessTooltip({}), null);
});

cas('accessAction: free offers invitation without confirmation', () => {
  assert.deepEqual(P.accessAction(libre),
    { cible: 'invitation', libelle: 'Rendre privé (accès restreint)', confirmation: null });
});

cas('accessAction: invitation offers free with explicit confirmation', () => {
  const a = P.accessAction(invit);
  assert.equal(a.cible, 'free');
  assert.equal(a.libelle, 'Ouvrir à mes agents');
  assert.equal(a.confirmation, 'Tout agent de ton compte pourra rejoindre ce fil sans invitation.');
});

cas('accessAction: not editable (with or without reason) or missing field returns null', () => {
  assert.equal(P.accessAction(equipe), null);
  assert.equal(P.accessAction({ access: 'free', access_editable: false }), null);
  assert.equal(P.accessAction({ access: 'free' }), null);
  assert.equal(P.accessAction({ access_editable: true }), null);
  assert.equal(P.accessAction(null), null);
});

cas('accessBody: the PUT request body', () => {
  assert.deepEqual(P.accessBody('free'), { access: 'free' });
  assert.deepEqual(P.accessBody('invitation'), { access: 'invitation' });
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
