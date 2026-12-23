// Pure unit tests: the request the participant picker sends (participant-picker-pure.js —
// no DOM, no network). A role belongs to the session being launched, never to the thread:
// the request to an agent already at its post carries no role, no roles and no models.
//
// COMMAND (from the repository root):
//   node tests/front/participants/participant-role-request.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/participants/participant-picker-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const deps = {
  offerOf: () => null,
  autoRole: (l) => l.role || 'Auto',
  launchBody: (l) => ({ tool: l.tool, role: l.role || 'Auto', brief: null }),
};
const aLaPose = {
  id: 1, state: 'poste', ref: 'dispo:7', role: 'Reviewer', model: 'modele-1',
  modelKey: 'cle-1', tool: 'claude-code', machine: 'poste-a', repo: '', c: null,
};
const nouvelle = {
  id: 2, state: 'nouvelle', tool: 'claude-code', machine: 'poste-a', repo: 'depot', role: 'Coder', brief: '',
};

cas('an agent already at its post: no role, roles or models in the request', () => {
  const out = P.launchRequest([aLaPose], deps);
  assert.deepEqual(out.participants, ['dispo:7']);
  assert.equal(out.roles, undefined, 'the request must not carry roles');
  assert.equal(out.modeles, undefined, 'the request must not carry models');
  assert.deepEqual(out.entries, [{ line: 1, ref: 'dispo:7' }]);
});

cas('a session being launched keeps the role typed for it, in its launch body', () => {
  const out = P.launchRequest([nouvelle], deps);
  assert.equal(out.launches.length, 1);
  assert.equal(out.launches[0].body.role, 'Coder');
});

cas('a new session launched with no typed role gets the automatic role', () => {
  const out = P.launchRequest([{ ...nouvelle, role: '' }], deps);
  assert.equal(out.launches[0].body.role, 'Auto');
});

console.log(`${n - echecs}/${n} cas réussis`);
if (echecs) process.exit(1);
