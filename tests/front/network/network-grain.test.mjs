import test from 'node:test';
import assert from 'node:assert/strict';
import { dither, keepsGrain } from '../../../web/js/network/network-grain-pure.ts';

test('the grain moves a quarter of the pixels down and a quarter up, colours together, alpha untouched', () => {
  const pixels = 100000, data = new Uint8ClampedArray(pixels * 4).fill(100);
  dither(data, 12345);
  const moved = { '-1': 0, 0: 0, 1: 0 };
  for (let i = 0; i < data.length; i += 4) {
    const step = data[i] - 100;
    assert.equal(data[i + 1] - 100, step);
    assert.equal(data[i + 2] - 100, step);
    assert.equal(data[i + 3], 100);
    moved[step] += 1;
  }
  assert.ok(Math.abs(moved['-1'] / pixels - 0.25) < 0.01);
  assert.ok(Math.abs(moved[1] / pixels - 0.25) < 0.01);
});

test('a resize keeps the grain, a new theme or a very different shape does not', () => {
  const kept = { version: 3, height: 900 };
  assert.equal(keepsGrain(kept, 3, 860), true);
  assert.equal(keepsGrain(kept, 4, 900), false);
  assert.equal(keepsGrain(kept, 3, 1600), false);
  assert.equal(keepsGrain(kept, 3, 600), false);
  assert.equal(keepsGrain(null, 3, 900), false);
});
