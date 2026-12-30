// Must invite via participants with handle#code: server ignores legacy agent field, losing session code.

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/network/network-one-to-one-pure.ts', import.meta.url));
const P = await import(chemin);

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

cas('a session with a code: the thread invites its address', () => {
  assert.deepEqual(P.oneToOneRequest('Sujet du fil', 'agent-a#c1'), {
    subject: 'Sujet du fil', participants: ['agent-a#c1'],
  });
});

cas('a session without a code: the thread invites the handle, never the bare agent field', () => {
  const body = P.oneToOneRequest('Sujet du fil', 'agent-a');
  assert.deepEqual(body, { subject: 'Sujet du fil', participants: ['agent-a'] });
  assert.equal('agent' in body, false);
});

console.log(`${n - echecs}/${n} cas réussis`);
if (echecs) throw new Error(`${echecs} failure(s)`);
