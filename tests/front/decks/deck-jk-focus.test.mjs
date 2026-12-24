// Where the focus goes when J or K chooses a panel (#2421): its card on a computer, nowhere on a phone.
//
// COMMAND: node --test tests/front/decks/deck-jk-focus.test.mjs
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { focusOfChosenPanel } from '../../../web/js/decks/decks-fields-pure.js';

test('on a computer, J or K puts the focus on the card of the chosen panel', () => {
  assert.deepEqual(focusOfChosenPanel('bureau', 12), { f: 'c12' });
});

test('on a phone, the chosen panel takes no focus request', () => {
  assert.equal(focusOfChosenPanel('mobile', 12), null);
});
