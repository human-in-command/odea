import test from 'node:test';
import assert from 'node:assert/strict';

import { returnAfterRead, roundChanged } from '../../../web/js/decks/decks-round-pure.js';

test('#2458: a deck read on return is mounted again only when its round moved', () => {
  assert.equal(roundChanged(3, 4), true);
  assert.equal(roundChanged(3, 3), false);
  assert.equal(roundChanged(null, 4), false);
  assert.equal(roundChanged(3, undefined), false);
});

test('#2458: a return holds while the layer is parked again, remounts on a failed or moved read, reveals otherwise', () => {
  assert.equal(returnAfterRead(true, 3, 4, true), 'hold');
  assert.equal(returnAfterRead(false, 3, 4, false), 'remount');
  assert.equal(returnAfterRead(false, 3, 4, true), 'remount');
  assert.equal(returnAfterRead(false, 3, 3, true), 'reveal');
});
