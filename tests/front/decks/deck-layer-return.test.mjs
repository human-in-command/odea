import test from 'node:test';
import assert from 'node:assert/strict';

import { roundChanged } from '../../../web/js/decks/decks-round-pure.js';

test('#2458: a deck read on return is mounted again only when its round moved', () => {
  assert.equal(roundChanged(3, 4), true);
  assert.equal(roundChanged(3, 3), false);
  assert.equal(roundChanged(null, 4), false);
  assert.equal(roundChanged(3, undefined), false);
});
