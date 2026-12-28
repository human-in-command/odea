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

test('a custom color is darkened once; a slot takes its color of the light column', () => {
  const drawn = (hex) => lightSessionColor({ color_hex: hex, color_slot: 0 }, ['#000000']);
  assert.equal(drawn('#5bc971'), '#228131');
  assert.equal(drawn('#C194FF'), '#6c45ad');
  assert.equal(drawn('#fd55a0'), '#cf205f');
  assert.equal(lightSessionColor({ color_slot: 1 }, ['#000000', '#228131']), '#228131');
  assert.equal(lightSessionColor({ color_hex: '#c194ff', color_slot: 2 }, ['#000000', '#228131']), '#6c45ad');
  assert.equal(lightSessionColor({}, ['#5bc971']), null);
});

test('the forest gives the scene the slot color of its theme; a gold custom color falls back to the slot', () => {
  const session = { color_hex: '#ffcc33', color_slot: 2 };
  const slots = ['#c194ff', '#5bc971', '#6fb6ff'];
  const dark = darkSessionColor(session, slots);
  assert.equal(dark, '#6fb6ff');
  assert.equal(lightSessionColor(session, slots), '#6fb6ff');
  assert.equal(darkSessionColor({}, slots), null);
});

test('a server shade rank moves a session off its project color; rank 0 keeps it', () => {
  const slotsLight = ['#000000', '#228131'];
  const project = lightSessionColor({ color_slot: 1 }, slotsLight);
  assert.equal(lightSessionColor({ color_slot: 1, shade: 0 }, slotsLight), project);
  assert.equal(lightSessionColor({ color_slot: 1, shade: null }, slotsLight), project);
  const shaded = lightSessionColor({ color_slot: 1, shade: 3 }, slotsLight);
  assert.notEqual(shaded, project);
  assert.equal(lightSessionColor({ color_slot: 1, shade: 3 }, slotsLight), shaded);
});
