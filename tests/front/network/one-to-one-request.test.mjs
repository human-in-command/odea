// Pure unit tests: the request of the 1-1 thread opened by a double click on a session
// (network-one-to-one-pure.js — no DOM, no network). The thread invites the session itself
// through `participants`, with its address: `handle#code`, or the handle when it has no code.
// The former `agent` field is not read by the server, so the thread lost the session's code.
//
// COMMAND (from the repository root):
//   node tests/front/network/one-to-one-request.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/network/network-one-to-one-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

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
if (echecs) process.exit(1);
