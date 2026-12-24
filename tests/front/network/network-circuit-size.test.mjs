import { test } from 'node:test';
import assert from 'node:assert/strict';

import { BLOCK_HEIGHT, circuitHeight, circuitRadius, circuitWidth, rayToTower, tallestHeight } from '../../../web/js/network/network-circuit-size-pure.js';

const near = (got, want) => assert.ok(Math.abs(got - want) < 1e-9, `${got} != ${want}`);

test('a tower widens with the open threads its session wrote in, up to a limit', () => {
  for (const [threads, width] of [[0, 1.1], [1, 1.6], [4, 2.1], [16, 3.1], [100, 3.3]]) {
    near(circuitWidth(threads), width);
    near(circuitRadius(threads), 8 * width);
  }
});

test('one block is 20,000 tokens and 7 units high, one block at least', () => {
  for (const tokens of [null, undefined, 0, 1, 20_000]) assert.equal(circuitHeight(tokens, false), BLOCK_HEIGHT);
  assert.equal(circuitHeight(300_000, false), 105);
  assert.equal(circuitHeight(1_000_000, false), 350);
  near(circuitHeight(1_000_000, false) / circuitHeight(300_000, false), 10 / 3);
});

test('a hibernated session is one block high, whatever it left behind', () => {
  for (const tokens of [null, 300_000, 1_000_000]) assert.equal(circuitHeight(tokens, true), BLOCK_HEIGHT);
});

test('the tallest tower present is at least one block', () => {
  assert.equal(tallestHeight([]), BLOCK_HEIGHT);
  assert.equal(tallestHeight([7, 350, 105]), 350);
});

test('a ray meets the side or the roof of a tower, or nothing', () => {
  const tower = { x: 0, z: 0, r: 10, h: 100 }, level = { x: 1, y: 0, z: 0 }, down = { x: 0, y: -1, z: 0 };
  near(rayToTower({ x: -50, y: 50, z: 0 }, level, tower), 40);
  near(rayToTower({ x: 3, y: 150, z: 0 }, down, tower), 50);
  assert.equal(rayToTower({ x: -50, y: 101, z: 0 }, level, tower), null);
  assert.equal(rayToTower({ x: -50, y: 50, z: 11 }, level, tower), null);
  assert.equal(rayToTower({ x: 50, y: 50, z: 0 }, level, tower), null);
});
