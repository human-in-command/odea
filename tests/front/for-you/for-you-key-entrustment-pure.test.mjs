import assert from 'node:assert/strict';
import test from 'node:test';
import {
  keyEntrustmentAwaitsAnswer, keyEntrustmentLines,
} from '../../../web/js/for-you/for-you-key-entrustment-pure.ts';

const card = { id: 1, state: 'pending', label: 'Alice', machine: 'box', stops_tools: [] };

test('the card says where the key is, where it will serve and that it is one-way', () => {
  assert.deepEqual(keyEntrustmentLines(card).map((line) => line.key), ['ke.found', 'ke.everywhere', 'ke.one_way']);
});

test('tools that would lose the key are named before the yes', () => {
  const lines = keyEntrustmentLines({ ...card, stops_tools: ['one', 'two'] });
  assert.equal(lines.at(-1).key, 'ke.stops');
  assert.equal(lines.at(-1).values.tools, 'one, two');
});

test('an accepted request has nothing left to answer', () => {
  assert.equal(keyEntrustmentAwaitsAnswer(card), true);
  assert.equal(keyEntrustmentAwaitsAnswer({ ...card, state: 'approved' }), false);
});
