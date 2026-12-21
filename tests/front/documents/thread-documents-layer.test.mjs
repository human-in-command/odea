// Pure unit tests: unified documents in the thread — the address of the layer
// (address ↔ reference), the single "Documents" card of the rail (lines,
// "+ N autres", the files line), the labels of its lines, and the remark count.
// Neither DOM nor network.
//
// COMMAND (from the repository root):
//   node --test tests/front/documents/thread-documents-layer.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
const P = await import(js('documents/documents-pure.js'));
const E = await import(js('documents/documents-screen-pure.js'));
const C = await import(js('core/paths-pure.js'));

// -- the address of the layer ----------------------------------------------------------------

test('refFromPath: /threads/<id>/doc/<ref> and /threads/<id>/files', () => {
  assert.equal(E.refFromPath(['threads', '140', 'doc', 't5']), 't5');
  assert.equal(E.refFromPath(['threads', '140', 'doc', 'd73']), 'd73');
  assert.equal(E.refFromPath(['threads', '140', 'files']), 'files');
  assert.equal(E.refFromPath(['threads', '88', 'doc', 't12']), 't12');
});

test('refFromPath: any other path does not open the layer', () => {
  for (const parts of [['threads'], ['threads', '140'], ['threads', '140', 'doc'],
    ['threads', '140', 'doc', 'x5'], ['threads', '140', 'doc', 't'], ['threads', '140', 'doc', 't5', 'x'],
    ['threads', '140', 'files', 'x'], ['threads', '140', 'documents'], ['threads', 'nouveaux'],
    ['pour-toi'], ['document', '88', '41'], [], null]) {
    assert.equal(E.refFromPath(parts), null, JSON.stringify(parts));
  }
});

test('layerPath and threadPath: address of each entry', () => {
  assert.equal(E.layerPath(140, 't5'), '/threads/140/doc/t5');
  assert.equal(E.layerPath(140, 'd73'), '/threads/140/doc/d73');
  assert.equal(E.layerPath(140, 'files'), '/threads/140/files');
  assert.equal(E.threadPath(140), '/threads/140');
});

test('address <-> reference: round-trip through path segments', () => {
  for (const [tid, ref] of [[140, 't5'], [88, 'd73'], [152, 'files']]) {
    const chemin = E.layerPath(tid, ref);
    assert.equal(E.refFromPath(C.pathParts(chemin)), ref, chemin);
  }
});

test('validRef: the three kinds, nothing else', () => {
  for (const ok of ['t5', 'd73', 't1', 'd1', 'files']) assert.equal(E.validRef(ok), true, ok);
  for (const ko of ['t', 'd', 'x5', 'fichier', 'Fichiers', '', null, undefined, 5, 'td5']) {
    assert.equal(E.validRef(ko), false, String(ko));
  }
});

// -- the "Documents" card of the rail ----------------------------------------------------------

const doc = (id, created_at, title = `doc ${id}`) => ({ id, title, created_at, author: { name: 'a' } });
const trv = (id, modified_at, title = `travail ${id}`) => ({ id, title, created_at: '2026-10-01T10:00:00Z',
  modified_at, block_count: 9, owner: { name: 'agent' } });
const pj = (id, created_at, type = 'image/png') => ({ id, nom: `p${id}.png`, type, taille: 2048,
  created_at, message_id: id + 1000, author: { name: 'h' } });

test('merge: documents and decks combined, attachments no longer enter', () => {
  const l = P.merge([doc(1, '2026-10-09T10:00:00Z')], [pj(2, '2026-10-09T11:00:00Z')],
    [trv(3, '2026-10-09T12:00:00Z')]);
  assert.deepEqual(l.map((x) => x.cle), ['t3', 'd1']);
  assert.equal(P.merge([], [pj(2, 'b')], []).length, 0);
});

test('documentsCard: 5 most recent, total count, "+ N others"', () => {
  const sept = P.merge([1, 2, 3, 4].map((i) => doc(i, `2026-10-0${i}T10:00:00Z`)), null,
    [trv(5, '2026-10-05T10:00:00Z'), trv(6, '2026-10-06T10:00:00Z'), trv(7, '2026-10-07T10:00:00Z')]);
  assert.equal(sept.length, 7);
  const c = P.documentsCard(sept);
  assert.equal(c.compte, 7);
  assert.deepEqual(c.montrees.map((x) => x.cle), ['t7', 't6', 't5', 'd4', 'd3']);
  assert.equal(c.autres, 2);
  assert.equal(c.tronque, false);
  const trois = P.documentsCard(sept.slice(0, 3));
  assert.equal(trois.autres, 0);
  assert.deepEqual(trois.montrees.map((x) => x.cle), ['t7', 't6', 't5']);
});

test('documentsCard: a truncated source (over 200) keeps its total count', () => {
  const connues = P.merge([1, 2, 3, 4, 5, 6].map((i) => doc(i, `2026-10-0${i}T10:00:00Z`)), null, []);
  const c = P.documentsCard(connues, { total: 300 });
  assert.equal(c.compte, 300);
  assert.equal(c.tronque, true);
  assert.equal(c.autres, 1); // 6 known, 5 shown
});

test('card labels: "+ N others", files line', () => {
  assert.equal(P.othersLabel(1), '+ 1 autre');
  assert.equal(P.othersLabel(3), '+ 3 autres');
  assert.equal(P.filesLabel(1), '1 fichier échangé dans le fil');
  assert.equal(P.filesLabel(56), '56 fichiers échangés dans le fil');
});

test('phone jump: "Documents · N" waiting, "Documents" otherwise, "Fichiers (N)" without document, null without anything', () => {
  assert.equal(P.jumpLabel(3, 56, 2), 'Documents · 2');
  assert.equal(P.jumpLabel(3, 56), 'Documents');
  assert.equal(P.jumpLabel(0, 56), 'Fichiers (56)');
  assert.equal(P.jumpLabel(0, 0), null);
  assert.equal(P.jumpLabel(2, 0, 0), 'Documents');
});

// -- the card lines ---------------------------------------------------------------------------

test('sign: "à trancher" for a deck, "à lire" for Markdown', () => {
  assert.equal(P.sign({ genre: 'travail' }), 'à trancher');
  assert.equal(P.sign({ genre: 'texte' }), 'à lire');
});

test('lineAccount: blocks and remarks for a deck, remarks only for Markdown', () => {
  assert.equal(P.lineAccount({ genre: 'travail', blocks: 5 }, 2), '5 blocs · 2 remarques');
  assert.equal(P.lineAccount({ genre: 'travail', blocks: 1 }, 0), '1 bloc · 0 remarque');
  assert.equal(P.lineAccount({ genre: 'texte' }, 3), '3 remarques');
  assert.equal(P.lineAccount({ genre: 'texte' }, 0), '0 remarque');
  assert.equal(P.lineAccount({ genre: 'travail' }, 1), '0 bloc · 1 remarque');
});

test('without nature, dual list remains and deck is to decide', () => {
  assert.equal(P.listFromDeck([trv(2, '2026-10-09T12:00:00Z')]), false);
  const l = P.merge([doc(1, '2026-10-09T10:00:00Z')], null, [trv(2, '2026-10-09T12:00:00Z')]);
  assert.deepEqual(l.map((x) => x.cle), ['t2', 'd1']);
  assert.equal(P.sign(l[0]), 'à trancher');
  assert.equal(P.sign(l[1]), 'à lire');
  assert.equal(P.isReading(l[0]), false);
  assert.equal(P.isReading(l[1]), true);
  assert.equal(P.isReading({ id: 5, title: 'Travail' }), false);
});

test('with nature, list comes from decks alone', () => {
  const travaux = [
    { ...trv(7, '2026-10-09T12:00:00Z', 'Rapport'), nature: 'read' },
    { ...trv(3, '2026-10-09T11:00:00Z'), nature: 'decide' },
  ];
  assert.equal(P.listFromDeck(travaux), true);
  const l = P.merge([doc(73, '2026-10-09T12:00:00Z', 'Rapport')], null, travaux);
  assert.deepEqual(l.map((x) => x.cle), ['t7', 't3']);
  assert.equal(l[0].nature, 'read');
  assert.equal(P.sign(l[0]), 'à lire');
  assert.equal(P.signClass(l[0]), 'lire');
  assert.equal(P.sign(l[1]), 'à trancher');
  assert.equal(P.lineAccount(l[0], 2), '2 remarques');
  assert.equal(P.lineAccount(l[1], 2), '9 blocs · 2 remarques');
  assert.equal(P.isReading({ nature: 'read' }), true);
});

test('an old dNN opens by deck_id', () => {
  assert.equal(P.openingRef(73, 12), 't12');
  assert.equal(P.openingRef(73, null), 'd73');
  assert.equal(P.openingRef(73, undefined), 'd73');
  assert.equal(P.openingRef(73, 0), 'd73');
  assert.equal(P.openingRef(null, 9), 't9');
  assert.equal(P.openingRef('73', '12'), 't12');
});

test('sign of a thread line, and linked old number', () => {
  assert.equal(P.threadLineSign({ event_data: { deck: true } }), 'à trancher');
  assert.equal(P.threadLineSign({ event_data: { files: 2 } }), 'à trancher');
  assert.equal(P.threadLineSign({ event_data: { title: 'Note' } }), 'à lire');
  assert.equal(P.threadLineSign({ event_data: { deck: true, nature: 'lire' } }), 'à lire');
  const lignes = P.merge(null, null, [{ ...trv(12, '2026-10-09T12:00:00Z'), nature: 'read' }]);
  const lies = P.linkOldOnes(lignes, [{ id: 73, deck_id: 12 }]);
  assert.equal(lies[0].regard, 73);
  assert.equal(P.linkOldOnes(lignes, [{ id: 73 }])[0].regard, undefined);
});
