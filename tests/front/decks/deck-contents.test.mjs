// The files of a deck: one list and a closed set of kinds, the same for every display (the
// renderer table is held to the list by the type checker).
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-contents.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { classifyDeckAttachment, deckContents, deckSlides } from '../../../web/js/decks/decks-pure.js';
import { tableGroups } from '../../../web/js/decks/decks-table-pure.js';

const GENERIC = 'application/octet-stream';
const file = (id, name, type, extra = {}) => ({ id, type: 'attachment', attachment: { id: id + 100, name, type, ...extra } });

test('a generic stored type lets the extension decide', () => {
  for (const [name, kind] of [['a.PNG', 'image'], ['a.jpeg', 'image'], ['a.mov', 'video'], ['a.opus', 'audio'], ['a.md', 'markdown'], ['a.pdf', 'file'], ['a.bin', 'file']]) {
    assert.equal(classifyDeckAttachment({ name, type: GENERIC }), kind, name);
  }
  assert.equal(classifyDeckAttachment({ name: 'a.png', type: 'application/zip' }), 'file', 'a recognized type is kept');
});

test('the list keeps every file at its place, a deleted one too, sections included', () => {
  const blocks = [file(1, 'a.png', GENERIC), { id: 2, type: 'text', content: 'x' }, file(3, 'r.pdf', 'application/pdf'),
    { id: 4, type: 'section', content: 'S', attachment: { id: 9, name: 'gone.png', type: 'image/png', deleted: true } },
    file(5, 'v.mp4', 'video/mp4'), { ...file(6, 'old.png', 'image/png'), archived: true }];
  assert.deepEqual(deckContents(blocks).map((c) => [c.block.id, c.kind]), [[1, 'image'], [3, 'file'], [4, 'deleted'], [5, 'video']]);
  assert.deepEqual(deckSlides(blocks).filter((s) => s.kind === 'image' || s.kind === 'video').map((s) => s.bloc), [1, 5]);
});

test('a panel that carries a file stays a card, out of any table', () => {
  const choices = [{ key: 'kept', label: 'Keep' }];
  const panel = (id, extra) => ({ id, type: 'text', content: `P${id}`, status: 'to_review', choices, recommended: 'kept', ...extra });
  const blocks = [panel(1), panel(2), panel(3, { type: 'attachment', attachment: { id: 8, name: 'r.pdf', type: 'application/pdf' } }), panel(4), panel(5)];
  assert.equal(tableGroups(blocks).size, 0);
});

test('the full screen holds every panel of the deck, in order, with the count of the page', () => {
  const kinds = [['a.png', 'image/png'], ['v.mp4', 'video/mp4'], ['s.mp3', 'audio/mpeg'], ['p.html', 'text/html'],
    ['n.md', 'text/markdown'], ['t.txt', 'text/plain'], ['r.pdf', 'application/pdf'], ['z.zip', 'application/zip'],
    ['u.fig', 'application/octet-stream'], ['gone.png', 'image/png', true]];
  const panel = (id, extra) => ({ id, type: 'text', content: `Panel ${id}`, archived: false, ...extra });
  const blocks = [
    { id: 1, type: 'section', content: 'Part', archived: false, attachment: { id: 100, name: 'h.png', type: 'image/png', deleted: true } },
    ...kinds.map(([name, type, deleted], i) => panel(i + 2, { type: 'attachment', content: '', attachment: { id: 200 + i, name, type, deleted: !!deleted } })),
    panel(20), panel(21, { panel: 20 }), panel(30, { archived: true }),
  ];
  const slides = deckSlides(blocks);
  // the section's file, each kind, a written panel and its further content; nothing filed away
  assert.deepEqual(slides.map((s) => s.bloc), [1, ...kinds.map((_, i) => i + 2), 20, 21]);
  assert.deepEqual(slides.map((s) => s.kind), ['deleted', 'image', 'video', 'audio', 'html', 'markdown', 'text', 'file', 'file', 'file',
    'deleted', 'written', 'written']);
  // counted by panel as the page does: a further content keeps its panel's rank, a section has none
  const panels = kinds.length + 1;
  assert.deepEqual(slides.map((s) => s.rank), [null, ...kinds.map((_, i) => i + 1), panels, panels]);
  assert.ok(slides.every((s) => s.total === panels));
});

test('a written panel without title or caption still has a name in the full screen', () => {
  const [slide] = deckSlides([{ id: 7, type: 'text', content: 'no heading here', archived: false }]);
  assert.equal(slide.name, '#7');
});
