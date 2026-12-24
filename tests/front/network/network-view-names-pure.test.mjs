import { test } from 'node:test';
import assert from 'node:assert/strict';
import { NAME_RETURN_WAIT_MS, boxesOverlap, nameMayReturn, placeNames } from '../../../web/js/network/network-view-names-pure.js';

const box = (x, y, w = 10, h = 4) => ({ x, y, w, h });

test('two names never overlap, the first placed wins', () => {
  const names = [
    { id: 'a', box: box(0, 0) },
    { id: 'b', box: box(5, 2) },
    { id: 'c', box: box(20, 0) },
  ];
  assert.deepEqual(placeNames(names, {}, 0), ['a', 'c']);
});

test('touching boxes do not overlap', () => {
  assert.equal(boxesOverlap(box(0, 0), box(10, 0)), false);
  assert.equal(boxesOverlap(box(0, 0), box(9, 0)), true);
});

test('a name that left waits 0.7 seconds before coming back', () => {
  const names = [{ id: 'a', box: box(0, 0) }];
  assert.equal(NAME_RETURN_WAIT_MS, 700);
  assert.deepEqual(placeNames(names, { a: 1000 }, 1699), []);
  assert.deepEqual(placeNames(names, { a: 1000 }, 1700), ['a']);
  assert.equal(nameMayReturn(null, 0), true);
});
