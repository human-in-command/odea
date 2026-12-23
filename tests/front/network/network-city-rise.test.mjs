// what a tower of the city shows from one frame to the next (network-city-rise-pure.js).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cacheWarmth, climbSpeed, outputRate, rise } from '../../../web/js/network/network-city-rise-pure.js';

const at = (now, over) => ({ read: 50, rate: 0, now, ...over });

test('a new height is joined, never jumped to, up as down', () => {
  const first = rise(undefined, at(0));
  assert.equal(first.h, 50);
  assert.equal(rise(first, at(0.5, { read: 150 })).h, 62);
  assert.equal(rise(first, at(60, { read: 150 })).h, 150);
  assert.equal(rise(first, at(0.5, { read: 20 })).h, 46);
  assert.equal(rise(first, at(0.5, { read: 20, still: true })).h, 20);
});

test('the light climbs faster with more tokens, within its bounds', () => {
  assert.equal(climbSpeed(0), 2);
  assert.ok(climbSpeed(5000) - climbSpeed(500) > 2);
  assert.equal(climbSpeed(1e9), 10);
  assert.equal(outputRate([900_000, 1000, 2000, 3000]), 400);
  assert.equal(outputRate(undefined), 0);
});

test('a change of speed never moves the light', () => {
  const first = rise(undefined, at(0, { start: 0.5 }));
  assert.equal(first.run, 0.5);
  const soon = rise(first, at(0.02, { rate: 1e9 }));
  assert.ok(soon.run > 0.5 && soon.run < 0.51);
  assert.ok(soon.speed > 2 && soon.speed < 2.1);
});

test('a cache is warm, goes out over its last quarter, and nothing is guessed', () => {
  const now = Date.parse('2026-12-23T12:00:00Z'), ago = (min) => new Date(now - min * 60_000).toISOString();
  assert.equal(cacheWarmth(ago(10), 60, now), 1);
  assert.ok(Math.abs(cacheWarmth(ago(52.5), 60, now) - 0.5) < 1e-9);
  assert.equal(cacheWarmth(ago(61), 60, now), 0);
  assert.equal(cacheWarmth(ago(1), undefined, now), 0);
  assert.equal(cacheWarmth(null, 60, now), 0);
});
