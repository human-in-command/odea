import assert from 'node:assert/strict';
import test from 'node:test';
import { DECK_THUMBS_SHOWN, deckBlockImageIds, deckExcerpt, deckImageMarks, deckPreviewIds,
  thumbWindow } from '../../../web/js/for-you/for-you-deck-pure.js';

const card = (id, content) => ({ id, type: 'card', content, status: 'open', choices: [{ key: 'a', label: 'A' }] });
const text = (id, content) => ({ id, type: 'text', content });
const chapter = (id) => ({ id, type: 'text', heading_only: true, content: `Chapter ${id}` });
const image = (id, attachmentId, caption, panel = null) => ({ id, type: 'attachment', caption, panel,
  attachment: { id: attachmentId, type: 'image/png', name: `${attachmentId}.png` } });

test('an image is numbered with the panel it is filed in, and keeps its caption', () => {
  const blocks = [card(1, 'Scope?'), image(2, 501, ' Plan ', 1), card(3, 'Budget?'), image(4, 502, 'Vue', 3)];
  const marks = deckImageMarks(blocks);
  assert.deepEqual(marks.get(501), { panel: 1, caption: 'Plan' });
  assert.deepEqual(marks.get(502), { panel: 2, caption: 'Vue' });
});

test('an image that opens a panel of its own is numbered with that panel', () => {
  const blocks = [text(1, 'Intro.'), image(2, 7, ''), chapter(3), card(4, 'Next?')];
  assert.deepEqual(deckImageMarks(blocks).get(7), { panel: 2, caption: '' });
});

test('an archived or deleted image gets no mark', () => {
  const blocks = [card(1, 'Scope?'), { ...image(2, 8, 'x'), archived: true },
    { ...image(3, 9, 'y'), attachment: { id: 9, type: 'image/png', deleted: true } }];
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
  const blocks = [card(1, 'A?'), image(2, 21, 'x'), image(3, 22, 'y'), image(4, 21, 'again'),
    text(5, 'no image'), { ...image(6, 23, 'z'), archived: true }];
  assert.deepEqual(deckBlockImageIds(blocks), [21, 22]);
  assert.deepEqual(deckBlockImageIds(null), []);
});
