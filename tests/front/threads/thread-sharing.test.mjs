// Pure unit tests: shared activity in the Network view and on the availability card
// (share-pure.js — no import, neither DOM nor network).
//
// COMMAND (from the repository root):
//   node tests/front/threads/thread-sharing.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/threads/share-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const RECETTE = { team: { id: 9, name: 'Recette', organization: 'Essai' }, visibility: 'team' };
const UN_A_UN = { team: { id: 9, name: 'Recette', organization: 'Essai' }, visibility: 'participants' };
const EQ = { id: 9, name: 'Recette', organization: 'Essai' };
const sess = (code, extra) => ({ sess: { code, repo: 'demo-ops', liaison: [], ...extra }, x: 0, y: 0, z: 0 });
const fil = (id, extra) => ({ fil: { id, state: 'ouvert', partage: null, ...extra }, x: 10, y: 0, z: 0 });

cas('teamLabel: "Organization › Team"', () => {
  assert.equal(P.teamLabel(RECETTE), 'Essai › Recette');
  assert.equal(P.teamLabel(null), '');
  assert.equal(P.teamLabel({ team: { id: 3, name: 'Data', organization: null } }), 'Data');
});

cas('isLiaison: a session holding a team availability', () => {
  assert.equal(P.isLiaison({ liaison: [EQ] }), true);
  assert.equal(P.isLiaison({ liaison: [] }), false);
  assert.equal(P.isLiaison({}), false);
  assert.equal(P.isLiaison(null), false);
});

cas('teamGroups: the liaison and open shared threads, by team', () => {
  const nodes = [sess('liaiz', { liaison: [EQ] }), sess('trav1'), fil(1, { partage: RECETTE }),
    fil(2, { partage: UN_A_UN }), fil(3, { partage: RECETTE, state: 'ferme' }), fil(4)];
  const g = P.teamGroups(nodes);
  assert.deepEqual([...g.keys()], [9]);
  const e = g.get(9);
  assert.equal(e.libelle, 'Essai › Recette');
  assert.deepEqual(e.noeuds.map((x) => (x.sess ? x.sess.code : x.fil.id)), ['liaiz', 1, 2]);
  assert.equal(e.cx, (0 + 10 + 10) / 3);
});

cas('teamGroups: without availability, no ring (nothing changes for Emma)', () => {
  assert.equal(P.teamGroups([sess('a'), sess('b'), fil(1), fil(2)]).size, 0);
  assert.equal(P.teamGroups([]).size, 0);
});

cas('teamGroups: unplaced nodes do not count', () => {
  const pas = { sess: { code: 'x', liaison: [EQ] } };
  assert.equal(P.teamGroups([pas]).size, 0);
});

cas('outsideRepo: a liaison does not enter its repository envelope', () => {
  assert.equal(P.outsideRepo(sess('liaiz', { liaison: [EQ] })), true);
  assert.equal(P.outsideRepo(sess('trav1')), false);
});

cas('threadLinks: lines from my sessions to a thread (external message bubble)', () => {
  const cles = ['t5|s:liaison@host#liaiz', 't5|h:emma@host', 't55|s:x@y#abcde', 't6|s:liaison@host#liaiz'];
  assert.deepEqual(P.threadLinks(cles, 5), ['t5|s:liaison@host#liaiz']);
  assert.deepEqual(P.threadLinks(cles, 7), []);
});

cas('who: name and owner, never the machine', () => {
  assert.equal(P.who({ name: 'essai-claude', owner: 'Essai' }), 'essai-claude (Essai)');
  assert.equal(P.who({ name: 'Essai', owner: 'Essai' }), 'Essai');
  assert.equal(P.who(null), '—');
});

if (echecs) { console.error(`ROUGE — ${echecs}/${n} cas en échec`); process.exit(1); }
console.log(`VERT — ${n} cas`);
