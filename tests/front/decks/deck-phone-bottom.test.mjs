import { test } from 'node:test';
import assert from 'node:assert/strict';
import { choiceStep } from '../../../web/js/decks/decks-phone-pure.js';

test('the choices stay side by side when every name fits on one line', () => {
  assert.equal(choiceStep({ rowFits: true, stackHeight: 500, screenHeight: 844 }), 'row');
});

test('one under the other while the bottom is at most a third of the screen', () => {
  assert.equal(choiceStep({ rowFits: false, stackHeight: 281, screenHeight: 844 }), 'stack');
  assert.equal(choiceStep({ rowFits: false, stackHeight: 282, screenHeight: 844 }), 'end');
});

test('at the end of the panel when the stack would take more than a third of the screen', () => {
  assert.equal(choiceStep({ rowFits: false, stackHeight: 400, screenHeight: 640 }), 'end');
});
