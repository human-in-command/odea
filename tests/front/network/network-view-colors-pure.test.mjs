import { test } from 'node:test';
import assert from 'node:assert/strict';
import { lightNameColor, lightProjectColor } from '../../../web/js/network/network-view-colors-pure.js';

test('three project colors give the approved light values', () => {
  assert.equal(lightProjectColor('#c194ff'), '#6c45ad');
  assert.equal(lightProjectColor('#fd55a0'), '#cf205f');
  assert.equal(lightProjectColor('#5bc971'), '#228131');
});

test('a name is lightened without the division, to at most 0.33', () => {
  assert.equal(lightNameColor('#c194ff'), '#633f9f');
});

test('an invalid color gives null, black stays black', () => {
  assert.equal(lightProjectColor('purple'), null);
  assert.equal(lightProjectColor('#000000'), '#000000');
});
