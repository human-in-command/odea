import { test } from 'node:test';
import assert from 'node:assert/strict';
import { darkSessionColor, lightProjectColor, lightSessionColor } from '../../../web/js/network/network-view-colors-pure.js';

test('three project colors give the approved light values', () => {
  assert.equal(lightProjectColor('#c194ff'), '#6c45ad');
  assert.equal(lightProjectColor('#fd55a0'), '#cf205f');
  assert.equal(lightProjectColor('#5bc971'), '#228131');
});

test('an invalid color gives null, black stays black', () => {
  assert.equal(lightProjectColor('purple'), null);
  assert.equal(lightProjectColor('#000000'), '#000000');
});

test('a session is darkened once, from the color of the dark theme', () => {
  const drawn = (hex) => lightSessionColor({ color_hex: hex, color_slot: 0 }, ['#000000']);
  assert.equal(drawn('#5bc971'), '#228131');
  assert.equal(drawn('#C194FF'), '#6c45ad');
  assert.equal(drawn('#fd55a0'), '#cf205f');
  assert.equal(lightSessionColor({ color_slot: 1 }, ['#000000', '#5bc971']), '#228131');
  assert.equal(lightSessionColor({ color_hex: '#ffcc33', color_slot: 2 }, ['#c194ff', '#5bc971']), '#6c45ad');
  assert.equal(lightSessionColor({}, ['#5bc971']), null);
});

test('the scene dark colour converts to the light colour once', () => {
  const session = { color_hex: '#ffcc33', color_slot: 2 };
  const slots = ['#c194ff', '#5bc971', '#6fb6ff'];
  const dark = darkSessionColor(session, slots);
  assert.equal(lightSessionColor(session, slots), lightProjectColor(dark));
  assert.equal(darkSessionColor({}, slots), null);
});
