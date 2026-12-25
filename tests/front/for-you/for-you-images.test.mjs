import assert from 'node:assert/strict';
import test from 'node:test';
import { imageSpan } from '../../../web/js/for-you/for-you-images-pure.js';

test('one image takes the full width', () => {
  assert.equal(imageSpan(1), 'full');
});

test('several images on one paragraph go two per row, at most', () => {
  for (const count of [2, 3, 5]) assert.equal(imageSpan(count), 'half', `count ${count}`);
});
