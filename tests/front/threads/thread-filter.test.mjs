// Pure unit tests: the filter field of the thread list (thread-filter-pure.js — no import,
// neither DOM nor network): the text is compared without case or accents, every word must
// appear in the subject, the goal or a participant, and an empty text keeps the list as is.
//
// COMMAND (from the repository root):
//   node tests/front/threads/thread-filter.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/threads/thread-filter-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

// A participant is named by its name, then its address: the list's own rule, injected here.
const nomDe = (p) => [String(p.name || ''), String(p.adr || '')];
const fil = (id, extra) => ({ id, subject: '', goal: '', participants: [], ...extra });
const ids = (fils) => fils.map((t) => t.id);
const liste = [
  fil(1, { subject: 'Migration de la base', goal: 'Préparer la bascule' }),
  fil(2, { subject: 'Sessions du poste', goal: '', participants: [{ name: 'Atlas', adr: 'atlas@odea' }] }),
  fil(3, { subject: 'Café', goal: 'Décider du déploiement', participants: [{ name: 'Nora', adr: 'nora@poste' }] }),
];

cas('an empty or blank text keeps the list, in the same order', () => {
  assert.equal(P.filterThreads(liste, '', nomDe), liste);
  assert.equal(P.filterThreads(liste, '   ', nomDe), liste);
  assert.equal(P.filterThreads(liste, undefined, nomDe), liste);
});

cas('the text is compared without case and without accents', () => {
  assert.deepEqual(ids(P.filterThreads(liste, 'MIGRATION', nomDe)), [1]);
  assert.deepEqual(ids(P.filterThreads(liste, 'cafe', nomDe)), [3]);
  assert.deepEqual(ids(P.filterThreads(liste, 'DÉCIDER', nomDe)), [3]);
  assert.deepEqual(ids(P.filterThreads(liste, '  bascule  ', nomDe)), [1]);
});

cas('the goal of a thread is searched', () => {
  assert.deepEqual(ids(P.filterThreads(liste, 'bascule', nomDe)), [1]);
  assert.deepEqual(ids(P.filterThreads(liste, 'deploiement', nomDe)), [3]);
});

cas('a participant is found by its name and by its address', () => {
  assert.deepEqual(ids(P.filterThreads(liste, 'atlas', nomDe)), [2]);
  assert.deepEqual(ids(P.filterThreads(liste, 'nora@poste', nomDe)), [3]);
});

cas('every word must appear, the words may sit in different fields', () => {
  assert.deepEqual(ids(P.filterThreads(liste, 'decider deploiement', nomDe)), [3]);
  assert.deepEqual(ids(P.filterThreads(liste, 'migration atlas', nomDe)), []);
});

cas('a text that matches nothing keeps no thread', () => {
  assert.deepEqual(P.filterThreads(liste, 'introuvable', nomDe), []);
});

cas('a thread with no goal and no participants is still searched by its subject', () => {
  assert.deepEqual(ids(P.filterThreads([fil(9, { subject: 'Seul' })], 'seul', nomDe)), [9]);
});

cas('the participant names are asked of the list, one call per participant', () => {
  const vus = [];
  const nomsVus = (p) => { vus.push(p.name); return [String(p.name)]; };
  P.filterThreads(liste, 'zzz', nomsVus);
  assert.deepEqual(vus, ['Atlas', 'Nora']);
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
