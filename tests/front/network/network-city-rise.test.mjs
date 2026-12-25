// what a tower of the city shows from one frame to the next (network-city-rise-pure.js).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cacheWarmth, climbSpeed, outputRate, rise, risesForView } from '../../../web/js/network/network-city-rise-pure.js';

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

test('leaving the forest or switching between city and circuit resets tower rises and snaps while gliding', () => {
  const tall = new Map([['s1', rise(undefined, at(0, { read: 200 }))]]);
  assert.deepEqual(risesForView(tall, { forest: false, round: false, wasRound: false }), { rises: tall, snap: false });
  const inForest = risesForView(tall, { forest: true, round: false, wasRound: false });
  assert.deepEqual(inForest, { rises: undefined, snap: false });
  const firstCity = risesForView(inForest.rises, { forest: false, round: false, wasRound: false, switched: true });
  assert.deepEqual(firstCity, { rises: undefined, snap: true });
  const highFrame = rise(firstCity.rises?.get('s1'), at(0, { read: 200, still: firstCity.snap }));
  assert.equal(highFrame.h, 200);
  const gliding = risesForView(new Map([['s1', highFrame]]), { forest: false, round: false, wasRound: false, snap: firstCity.snap, gliding: true });
  assert.equal(gliding.snap, true);
  assert.equal(rise(gliding.rises?.get('s1'), at(0.1, { read: 30, still: gliding.snap })).h, 30);
  const settled = risesForView(gliding.rises, { forest: false, round: false, wasRound: false, snap: gliding.snap, gliding: false });
  assert.equal(settled.snap, false);
  assert.equal(risesForView(tall, { forest: false, round: true, wasRound: false }).snap, true);
  assert.equal(risesForView(tall, { forest: false, round: false, wasRound: true }).snap, true);
});
