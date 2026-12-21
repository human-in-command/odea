// Pure unit tests (mockup "grid"): the grid of a document to decide — the view kept
// by the browser, the G key, the arrows that follow the rows (a section opens a
// row), the preview of a text block, the "Trancher les N à voir" action of the
// phone.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-grid-view.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const T = await import(fileURLToPath(new URL('../../../web/js/decks/decks-pure.js', import.meta.url)));

const memoire = () => {
  const m = new Map();
  return { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)) };
};

test('the view is persisted: list by default, grid once chosen, refused storage breaks nothing', () => {
  const s = memoire();
  assert.equal(T.keptView(s), 'liste');
  T.keepView(s, 'grille');
  assert.equal(T.keptView(s), 'grille');
  T.keepView(s, 'n_importe');
  assert.equal(T.keptView(s), 'liste');
  assert.equal(T.keptView(null), 'liste');
  const casse = { getItem() { throw new Error('refusé'); }, setItem() { throw new Error('refusé'); } };
  assert.equal(T.keptView(casse), 'liste');
  assert.doesNotThrow(() => T.keepView(casse, 'grille'));
});

test('the G key toggles; other shortcuts stay unchanged', () => {
  assert.deepEqual(T.keyStroke('g'), { vue: true });
  assert.deepEqual(T.keyStroke('G'), { vue: true });
  assert.deepEqual(T.keyStroke('j'), { aller: 1 });
  assert.equal(T.gridColumns('bureau'), 3);
  assert.equal(T.gridColumns('mobile'), 2);
});

test('arrows follow grid rows; a section opens a new row', () => {
  // section A: 1 2 3 / 4 5; section B: 6 7
  const g = [[1, 2, 3, 4, 5], [6, 7]];
  assert.equal(T.gridNeighbor(g, 1, 'ArrowRight', 3), 2);
  assert.equal(T.gridNeighbor(g, 3, 'ArrowRight', 3), 4);
  assert.equal(T.gridNeighbor(g, 5, 'ArrowRight', 3), 6);
  assert.equal(T.gridNeighbor(g, 7, 'ArrowRight', 3), null);
  assert.equal(T.gridNeighbor(g, 1, 'ArrowLeft', 3), null);
  assert.equal(T.gridNeighbor(g, 2, 'ArrowDown', 3), 5);
  // the row below is shorter: the last thumbnail
  assert.equal(T.gridNeighbor(g, 3, 'ArrowDown', 3), 5);
  assert.equal(T.gridNeighbor(g, 5, 'ArrowDown', 3), 7);
  assert.equal(T.gridNeighbor(g, 7, 'ArrowUp', 3), 5);
  assert.equal(T.gridNeighbor(g, 6, 'ArrowUp', 3), 4);
  assert.equal(T.gridNeighbor(g, 1, 'ArrowUp', 3), null);
  assert.equal(T.gridNeighbor(g, 7, 'ArrowDown', 3), null);
  // an absent id leads to the first thumbnail; an empty grid, to nothing
  assert.equal(T.gridNeighbor(g, 99, 'ArrowDown', 3), 1);
  assert.equal(T.gridNeighbor([], 1, 'ArrowDown', 3), null);
  assert.equal(T.gridNeighbor(g, 1, 'Enter', 3), null);
});

test('preview of a text block: its title, then the start of its text without Markdown', () => {
  const b = { id: 1, type: 'text', content: '## Contexte\n\nMesure **2026-10-09** sur `Demo`.\n\n| A | B |\n|---|---|\n| x | y |\n' };
  const a = T.textPreview(b);
  assert.equal(a.titre, 'Contexte');
  assert.equal(a.extrait, 'Mesure 2026-10-09 sur Demo. A B x y');
  const long = T.textPreview({ id: 2, type: 'text', content: 'Sans titre ' + 'mot '.repeat(200) });
  assert.equal(long.titre, null);
  assert.ok(long.extrait.length <= T.PREVIEW_MAX + 1);
  assert.ok(long.extrait.endsWith('…'));
  assert.deepEqual(T.textPreview({ id: 3, type: 'text', content: '' }), { titre: null, extrait: '' });
});

test('"Decide the N to see": the grid footer action on phones', () => {
  assert.equal(T.decideRestLabel(2), 'Trancher les 2 à voir');
  assert.equal(T.decideRestLabel(1), 'Trancher le bloc à voir');
  assert.equal(T.decideRestLabel(0), 'Revoir en cartes');
});
