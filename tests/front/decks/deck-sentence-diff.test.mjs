// Pure unit tests: what a new version of a block changed, sentence by sentence — the
// reference version, the splitting into sentences, the comparison (additions,
// changes, removals) and the passage of a remark carried into the new text.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-sentence-diff.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const T = await import(fileURLToPath(new URL('../../../web/js/decks/decks-pure.js', import.meta.url)));

const texte = (t, jumps = []) => ({ text: t, jumps });
const marquees = (cmp, t) => cmp.marks.map((m) => [t.slice(m.start, m.end), m.kind]);

test('reference version: oldest unresolved anchor, else last version with different text', () => {
  const b = { id: 7, type: 'text', version: 4, content: 'C' };
  const r = (id, v, extra = {}) => ({ id, block: 7, anchor: { quote: 'x' }, anchor_version: v, ...extra });
  assert.equal(T.referenceVersion(b, [r(1, 3), r(2, 2), { id: 3, block: 8, anchor: { quote: 'y' }, anchor_version: 1 }]), 2);
  // a resolved remark no longer counts; nor does a remark without an anchor
  assert.equal(T.referenceVersion(b, [r(1, 3), r(2, 1, { resolved_at: '2026-11-13' }), { id: 4, block: 7 }]), 3);
  // all anchors on the current version: nothing to show
  assert.equal(T.referenceVersion(b, [r(1, 4)]), null);
  // without a remark: the history is needed, then the last version with a different
  // text (a move does not count)
  assert.equal(T.referenceVersion(b, []), 'precedente');
  const vs = [{ version: 1, content: 'A' }, { version: 2, content: 'B' }, { version: 3, content: 'C' }, { version: 4, content: 'C' }];
  assert.equal(T.referenceVersion(b, [], vs), 2);
  assert.equal(T.referenceVersion(b, [], [{ version: 1, content: 'C' }, { version: 4, content: 'C' }]), null);
  // a block at v1, an attachment: never
  assert.equal(T.referenceVersion({ ...b, version: 1 }, [r(1, 1)]), null);
  assert.equal(T.referenceVersion({ ...b, type: 'attachment' }, [r(1, 1)]), null);
});

test('sentences: ending punctuation followed by space, start of block element', () => {
  const t = 'Titre Un. Deux ? « Trois ! » Fin de ligne sans point Z.ai reste entier.';
  const jumps = [0, 6];
  const ps = T.sentences(t, jumps).map((p) => t.slice(p.start, p.end));
  assert.deepEqual(ps, ['Titre', 'Un.', 'Deux ?', '« Trois ! »', 'Fin de ligne sans point Z.ai reste entier.']);
  // a bit without letter or digit is not a sentence
  assert.deepEqual(T.sentences('— . Oui.').map((p) => p.t), ['Oui.']);
  // spaces do not count when comparing
  assert.equal(T.sentences('a   b.')[0].t, 'ab.');
});

test('compare: one changed sentence, one added, one removed', () => {
  const avant = 'Un. Deux. Trois. Quatre.';
  const apres = 'Un. Deux bis. Trois. Quatre. Cinq.';
  const c = T.compare(texte(avant), texte(apres));
  assert.deepEqual(marquees(c, apres), [['Deux bis.', 'change'], ['Cinq.', 'add']]);
  assert.deepEqual(c.withdrawals, []);
  const c2 = T.compare(texte(avant), texte('Un. Trois. Quatre.'));
  assert.deepEqual(c2.marks, []);
  assert.deepEqual(c2.withdrawals, [{ pos: 3, n: 1, texts: ['Deux.'] }]);
});

test('compare: two sentences replaced by one, pill reports the extra removed one', () => {
  const avant = 'A. B. C. D.';
  const apres = 'A. Bc nouvelle. D.';
  const c = T.compare(texte(avant), texte(apres));
  assert.deepEqual(marquees(c, apres), [['Bc nouvelle.', 'change']]);
  assert.equal(c.withdrawals.length, 1);
  assert.equal(apres.slice(0, c.withdrawals[0].pos), 'A. Bc nouvelle.');
  assert.equal(c.withdrawals[0].n, 1);
  // removed at the head: the dot at the start of the text
  const c3 = T.compare(texte('A. B.'), texte('B.'));
  assert.deepEqual(c3.withdrawals, [{ pos: 0, n: 1, texts: ['A.'] }]);
});

test('compare: identical text (modulo spaces) marks nothing', () => {
  const c = T.compare(texte('Un.  Deux.'), texte('Un. Deux.'));
  assert.deepEqual(c.marks, []);
  assert.deepEqual(c.withdrawals, []);
});

test('compare: block elements split sentences (an added list item)', () => {
  const avant = 'Problèmes : un ; deux ;';
  const apres = 'Problèmes : un ; deux ; Geste retenu : le rapport';
  const sa = [0, 12, 17];
  const sb = [0, 12, 17, 24];
  const c = T.compare(texte(avant, sa), texte(apres, sb));
  assert.deepEqual(marquees(c, apres), [['Geste retenu : le rapport', 'add']]);
});

test('carry: a remark passage found in the new text, and what it used to be', () => {
  const avant = 'Intro. G1 dit ceci. Conséquence ancienne. Fin du G1. Après.';
  const apres = 'Intro. G1 dit ceci. Conséquence nouvelle, plus longue. Fin du G1. Après.';
  const c = T.compare(texte(avant), texte(apres));
  const d = avant.indexOf('G1 dit');
  const f = avant.indexOf(' Après');
  const p = T.carry(c, d, f);
  assert.equal(apres.slice(p.start, p.end), 'G1 dit ceci. Conséquence nouvelle, plus longue. Fin du G1.');
  assert.deepEqual(p.before.map((k) => avant.slice(c.A[k].start, c.A[k].end)), ['Conséquence ancienne.']);
  // a passage entirely removed: nowhere
  const c2 = T.compare(texte('A. B. C.'), texte('A. C.'));
  const q = T.carry(c2, 3, 5);
  assert.equal(q.start, null);
  assert.deepEqual(q.before, [1]);
  // outside the text: null
  assert.equal(T.carry(c2, 50, 60), null);
});

test('labels', () => {
  assert.equal(T.modifiedInLabel(2), 'Passage modifié en v2');
  assert.equal(T.withdrawalLabel(1), '− 1 phrase retirée');
  assert.equal(T.withdrawalLabel(3), '− 3 phrases retirées');
});

test('segmentsText reports where each block element starts', () => {
  const m = T.segmentsText([{ t: 'Titre', jump: true }, { t: 'Un ', jump: true }, { t: 'mot', jump: false }, { t: 'a', jump: true }]);
  assert.deepEqual(m.jumps, [0, 6, 13]);
});

// a fresh input that started with a yellow sentence was erased by the yellow (its
// card went to the top of the margin, out of view).
test('fresh input keeps its highlight over yellow: it splits yellow at its edges and takes its key', () => {
  const jaune = [{ start: 10, end: 30 }];
  // starts right at the beginning of the yellow sentence and goes beyond it
  let r = T.splitYellow([{ start: 10, end: 40, key: 'new' }], jaune);
  assert.deepEqual(r.yellows, [{ start: 10, end: 30, key: 'new' }]);
  assert.deepEqual(r.pieces, [[[30, 40]]]);
  // entirely within the yellow sentence: the yellow is cut around it
  r = T.splitYellow([{ start: 15, end: 20, key: 'new' }], jaune);
  assert.deepEqual(r.yellows, [{ start: 10, end: 15, key: null }, { start: 15, end: 20, key: 'new' }, { start: 20, end: 30, key: null }]);
  assert.deepEqual(r.pieces, [[]]);
  // straddling: from unchanged text into the yellow
  r = T.splitYellow([{ start: 5, end: 18, key: 'new' }], jaune);
  assert.deepEqual(r.yellows, [{ start: 10, end: 18, key: 'new' }, { start: 18, end: 30, key: null }]);
  assert.deepEqual(r.pieces, [[[5, 10]]]);
});

test('a commented passage over yellow: as before (yellow sentence takes its key); fresh input takes precedence', () => {
  const jaune = [{ start: 10, end: 30 }];
  let r = T.splitYellow([{ start: 0, end: 20, key: 'p1' }], jaune);
  assert.deepEqual(r.yellows, [{ start: 10, end: 30, key: 'p1' }]);
  assert.deepEqual(r.pieces, [[[0, 10]]]);
  r = T.splitYellow([{ start: 0, end: 20, key: 'p1' }, { start: 12, end: 16, key: 'new' }], jaune);
  assert.deepEqual(r.yellows, [{ start: 10, end: 12, key: 'p1' }, { start: 12, end: 16, key: 'new' }, { start: 16, end: 30, key: 'p1' }]);
});
