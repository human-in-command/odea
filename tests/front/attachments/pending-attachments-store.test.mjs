
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL('../../../web/js/attachments/attachments-pure.js', import.meta.url)));

test('rebuilt composer finds the same list in order', () => {
  const store = P.pendingAttachments();
  const premier = store.of(418);
  premier.push({ fichier: { name: 'capture.png' }, nom: 'capture.png' });
  premier.push({ fichier: { name: 'notes.pdf' }, nom: 'notes.pdf' });
  const rebâti = store.of(418);
  assert.equal(rebâti, premier); // the very array: no copy
  assert.deepEqual(rebâti.map((x) => x.nom), ['capture.png', 'notes.pdf']);
});

test('each thread keeps its own pending list', () => {
  const store = P.pendingAttachments();
  store.of(1).push({ nom: 'a.png' });
  store.of(2).push({ nom: 'b.png' });
  assert.deepEqual(store.of(1).map((x) => x.nom), ['a.png']);
  assert.deepEqual(store.of(2).map((x) => x.nom), ['b.png']);
});

test('removed or sent entries are no longer pending', () => {
  const store = P.pendingAttachments();
  const enAttente = store.of(7);
  enAttente.push({ nom: 'a.png' }, { nom: 'b.png' }, { nom: 'c.png' });
  enAttente.splice(enAttente.indexOf(enAttente[0]), 1);
  enAttente.shift();
  assert.deepEqual(store.of(7).map((x) => x.nom), ['c.png']);
});

test('entries preserve the given objects including files', () => {
  const store = P.pendingAttachments();
  const fichier = { name: 'capture.png', type: 'image/png', size: 2048 };
  const entry = { fichier, nom: 'capture.png' };
  store.of(9).push(entry);
  assert.equal(store.of(9)[0], entry);
  assert.equal(store.of(9)[0].fichier, fichier);
});
