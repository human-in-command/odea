import { afterEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { onlyOpenField, passageAfterOpening, partRank, partCommentName, remarkKeyTarget } from '../../../web/js/decks/decks-fields-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const IMAGE = { type: 'image/png', name: 'a.png' };
const FILE = { type: 'application/pdf', name: 'a.pdf' };
const part = (id, over = {}) => ({ id, type: 'attachment', attachment: IMAGE, caption: null, remarks: [], ...over });

afterEach(() => setAppLanguage('fr'));

test('onlyOpenField opens the one field and closes every other', () => {
  const open = onlyOpenField(7);
  assert.deepEqual([...open], [7]);
  assert.notEqual(open, onlyOpenField(7), 'a new set each time, so no other field stays in the old one');
});

test('passageAfterOpening keeps the passage of the field it opens, or with a kept text', () => {
  const passage = { block: 4, anchor: { quote: 'x' } };
  assert.equal(passageAfterOpening(passage, 4, ''), passage);
  assert.equal(passageAfterOpening(passage, 9, 'a draft'), passage);
  assert.equal(passageAfterOpening(passage, 9, '   '), null, 'an empty passage on another block goes');
  assert.equal(passageAfterOpening(null, 9, 'x'), null);
});

test('partRank counts images and files of a panel apart', () => {
  const contents = [part(2), part(3, { attachment: FILE }), part(4), part(5)];
  assert.deepEqual(partRank(contents, 0), { kind: 'image', rank: 1, total: 3 });
  assert.deepEqual(partRank(contents, 2), { kind: 'image', rank: 2, total: 3 });
  assert.deepEqual(partRank(contents, 1), { kind: 'file', rank: 1, total: 1 });
});

test('partCommentName quotes the caption, else gives the rank, and closes with the remark count', () => {
  setAppLanguage('en');
  const warm = part(2, { caption: '  Warm   brick ', remarks: [{ id: 1 }] });
  assert.equal(partCommentName(warm, { kind: 'image', rank: 1, total: 1 }), 'Comment on “Warm brick”: 1 comment');
  const bare = part(3);
  assert.equal(partCommentName(bare, { kind: 'image', rank: 2, total: 3 }), 'Comment on image 2 of 3: no remarks');
  const file = part(4, { attachment: FILE });
  assert.equal(partCommentName(file, { kind: 'file', rank: 1, total: 2 }), 'Comment on file 1 of 2: no remarks');
  setAppLanguage('fr');
  assert.equal(partCommentName(bare, { kind: 'image', rank: 2, total: 3 }), 'Commenter image 2 sur 3 : aucune remarque');
});

test('the remark key opens the field of the chosen block on a computer, the sheet on a phone, the side column otherwise', () => {
  assert.equal(remarkKeyTarget({ mode: 'bureau', id: 12, archived: false }), 'field');
  assert.equal(remarkKeyTarget({ mode: 'bureau', id: 12, archived: true }), 'side');
  assert.equal(remarkKeyTarget({ mode: 'bureau', id: null, archived: false }), 'side');
  assert.equal(remarkKeyTarget({ mode: 'mobile', id: 12, archived: false }), 'sheet');
});
