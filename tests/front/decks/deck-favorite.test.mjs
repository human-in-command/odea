import test from 'node:test';
import assert from 'node:assert/strict';
import { canBeFavorite, mergeBlockUpdate, withFavorites } from '../../../web/js/decks/decks-pure.ts';

test('only a panel of its own can be a favorite', () => {
  assert.equal(canBeFavorite({ id: 1, type: 'text' }), true);
  for (const b of [{ id: 2, type: 'section' }, { id: 3, heading_only: true }, { id: 4, panel: 1 }, { id: 5, archived: true }]) {
    assert.equal(canBeFavorite(b), false);
  }
});

test('the server list moves the mark', () => {
  const blocks = withFavorites([{ id: 1, favorite: true }, { id: 2 }, { id: 3 }], [2]);
  assert.deepEqual(blocks.map((b) => !!b.favorite), [false, true, false]);
});

test('a reply about one block keeps its favorite mark', () => {
  assert.equal(mergeBlockUpdate({ id: 1, favorite: true }, { id: 1, status: 'kept' }).favorite, true);
});
