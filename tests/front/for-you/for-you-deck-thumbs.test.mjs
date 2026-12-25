import assert from 'node:assert/strict';
import test from 'node:test';
import { DECK_THUMBS_SHOWN, deckBlockImageIds, deckBoardCount, deckExcerpt, deckImageMarks, deckPanels,
  deckPreviewIds, thumbWindow } from '../../../web/js/for-you/for-you-deck-pure.js';

const section = (id, heading) => ({ id, type: 'section', heading, archived: false });
const chapter = (id) => ({ id, type: 'text', heading_only: true, content: `Chapter ${id}` });
const decision = (id) => ({ id, type: 'card', content: `Choose ${id}?`, status: 'open' });
const image = (id, attachmentId, caption, panel = null) => ({ id, type: 'attachment', caption, panel,
  attachment: { id: attachmentId, type: 'image/png', name: `${attachmentId}.png` } });

test('chapter headings are not panels: a deck of three panels counts three', () => {
  const blocks = [chapter(1), section(2, 'A'), decision(3), section(4, 'B'), chapter(5), section(6, 'C')];
  assert.equal(deckBoardCount(blocks), 3);
  assert.deepEqual(deckPanels(blocks).panels.map((p) => p.title), ['A', 'B', 'C']);
});

test('an archived panel is not counted as a board', () => {
  const blocks = [section(1, 'A'), { ...section(2, 'Old'), archived: true }, section(3, 'B')];
  assert.equal(deckBoardCount(blocks), 2);
});

test('an image is numbered with the panel it sits in, and keeps its caption', () => {
  const blocks = [section(1, 'A'), image(2, 501, ' Plan '), section(3, 'B'), image(4, 502, 'Vue', 3)];
  const marks = deckImageMarks(blocks);
  assert.deepEqual(marks.get(501), { panel: 1, caption: 'Plan' });
  assert.deepEqual(marks.get(502), { panel: 2, caption: 'Vue' });
});

test('an image before the first heading is in the untitled first panel', () => {
  const blocks = [image(1, 7, ''), section(2, 'A')];
  assert.deepEqual(deckImageMarks(blocks).get(7), { panel: 1, caption: '' });
});

test('an archived or deleted image gets no mark', () => {
  const blocks = [section(1, 'A'), { ...image(2, 8, 'x'), archived: true }, { ...image(3, 9, 'y'), attachment: { id: 9, type: 'image/png', deleted: true } }];
  assert.equal(deckImageMarks(blocks).size, 0);
});

test('six images or fewer are all shown', () => {
  assert.deepEqual(thumbWindow([1, 2, 3, 4, 5, 6]), { ids: [1, 2, 3, 4, 5, 6], more: 0 });
  assert.deepEqual(thumbWindow([]), { ids: [], more: 0 });
  assert.deepEqual(deckPreviewIds({ preview_attachment_ids: null }), []);
});

test('from ten images, eight are shown and a "+ N" tile stands for the rest', () => {
  assert.equal(DECK_THUMBS_SHOWN, 9);
  const nine = Array.from({ length: 9 }, (_, i) => i + 1);
  assert.deepEqual(thumbWindow(nine), { ids: nine, more: 0 });
  const ten = Array.from({ length: 10 }, (_, i) => i + 1);
  assert.deepEqual(thumbWindow(ten), { ids: ten.slice(0, 8), more: 2 });
});

test('the excerpt is the start of the document, trimmed; none when missing', () => {
  assert.equal(deckExcerpt({ excerpt: '  Une ligne.  ' }), 'Une ligne.');
  assert.equal(deckExcerpt({}), '');
});

test('the images of the document are read from its blocks, once, in order', () => {
  const blocks = [section(1, 'A'), image(2, 21, 'x'), image(3, 22, 'y'), image(4, 21, 'again'),
    { id: 5, type: 'text', content: 'no image' }, { ...image(6, 23, 'z'), archived: true }];
  assert.deepEqual(deckBlockImageIds(blocks), [21, 22]);
  assert.deepEqual(deckBlockImageIds(null), []);
});
