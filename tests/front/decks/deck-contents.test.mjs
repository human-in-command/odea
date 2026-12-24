// The files of a deck: one list and a closed set of kinds, the same for every display (the
// renderer table is held to the list by the type checker).
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-contents.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { classifyDeckAttachment, deckContents, documentMedia } from '../../../web/js/decks/decks-pure.js';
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
  assert.deepEqual(documentMedia(blocks).map((m) => m.bloc), [1, 5]);
});

test('a panel that carries a file stays a card, out of any table', () => {
  const choices = [{ key: 'kept', label: 'Keep' }];
  const panel = (id, extra) => ({ id, type: 'text', content: `P${id}`, status: 'to_review', choices, recommended: 'kept', ...extra });
  const blocks = [panel(1), panel(2), panel(3, { type: 'attachment', attachment: { id: 8, name: 'r.pdf', type: 'application/pdf' } }), panel(4), panel(5)];
  assert.equal(tableGroups(blocks).size, 0);
});
