import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  capsOf, outside, placeNames, placesOf, sessionScore, threadScore, threadText, withMargin,
} from '../../../web/js/network/network-forest-names-pure.js';

const view = (over = {}) => ({ width: 1200, height: 800, distance: 5700, leftAt: new Map(), nowMs: 100000, anyChosen: false, reserved: [], ...over });
const item = (id, over = {}) => ({ id, kind: 'session', ax: 400, ay: 300, w: 80, h: 18, dy: -30, more: false, chosen: false, score: 1,
  shown: false, leftAt: null, ...over });

test('the names at opening: six discussions and nine sessions, fewer near, the most sessions far', () => {
  assert.deepEqual(capsOf(5700), { threads: 6, sessions: 9 });
  assert.deepEqual(capsOf(3000), { threads: 7, sessions: 13 });
  assert.deepEqual(capsOf(3000, 900), { threads: 3, sessions: 6 });
  assert.deepEqual(capsOf(3000, 1200), { threads: 7, sessions: 13 });
  assert.deepEqual(capsOf(1000), { threads: 9, sessions: 13 });
});

test('a discussion name keeps its text short, with its sign in front', () => {
  assert.equal(threadText('short'), '◇ short');
  assert.equal(threadText('x'.repeat(40)).length, 2 + 33 + 1);
});

test('the rank of a working session and of a chosen one comes first; a far discussion is pushed back by its people', () => {
  assert.ok(sessionScore({ distance: 1000, dist: 900, working: true, chosen: false }) > sessionScore({ distance: 1000, dist: 900, working: false, chosen: false }));
  assert.ok(sessionScore({ distance: 1000, dist: 900, working: false, chosen: true }) > 40);
  const near = threadScore({ distance: 5700, dist: 1000, members: 3, atMs: 0, nowMs: 0, chosen: false, on: false });
  const far = threadScore({ distance: 5700, dist: 1000, members: 3, atMs: 0, nowMs: 0, chosen: false, on: true });
  assert.ok(far < near);
});

test('two names never overlap, the margin is kept on the sides and above and below', () => {
  const placed = placeNames([item('a'), item('b', { ax: 402 })], view());
  assert.equal(placed.length, 1);
  assert.equal(placed[0].id, 'a');
  const far = placeNames([item('a'), item('b', { ax: 700 })], view());
  assert.equal(far.length, 2);
  const m = withMargin({ x: 0, y: 0, w: 10, h: 10 });
  assert.deepEqual(m, { x: -3, y: -2, w: 16, h: 14 });
});

test('a name that left waits 0.7 seconds before it comes back, unless it was shown or a choice is made', () => {
  assert.equal(placeNames([item('a', { leftAt: 99800 })], view()).length, 0);
  assert.equal(placeNames([item('a', { leftAt: 99800, shown: true })], view()).length, 1);
  assert.equal(placeNames([item('a', { leftAt: 99800 })], view({ anyChosen: true })).length, 1);
  assert.equal(placeNames([item('a', { leftAt: 99800, chosen: true })], view()).length, 1);
  assert.equal(placeNames([item('a', { leftAt: 99000 })], view()).length, 1);
});

test('the names keep off the bar, the top, the sky button and the view edges', () => {
  assert.equal(outside({ x: 10, y: 300, w: 50, h: 18 }, { width: 1200, height: 800 }, null), true);
  assert.equal(outside({ x: 1150, y: 300, w: 50, h: 18 }, { width: 1200, height: 800 }, null), true);
  assert.equal(outside({ x: 300, y: 700, w: 50, h: 18 }, { width: 1200, height: 800 }, null), true);
  assert.equal(outside({ x: 300, y: 300, w: 50, h: 18 }, { width: 1200, height: 800 }, null), false);
});

test('a discussion name tries its places around the node, a session name only above and beside its column', () => {
  assert.equal(placesOf(80, 18, false, true)[1].y, -20);
  assert.equal(placesOf(80, 18, false, false).length, 1);
  assert.equal(placesOf(80, 18, true, false).length, 4);
});

test('the human badge is never capped or delayed, reserves its box against project labels, and preserves hysteresis', () => {
  const human = item('h_me', { kind: 'human', ax: 500, ay: 300, w: 68, h: 22, dy: -30, more: true, leftAt: 99800 });
  const proj = item('podea', { kind: 'project', ax: 500, ay: 270, w: 72, h: 20, dy: 12, more: true });
  const delayed = item('s1', { ax: 800, ay: 300, leftAt: 99800 });
  const placed = placeNames([human, proj, delayed], view({
    reserved: [{ x: 472, y: 274, w: 56, h: 52 }],
  }));
  const ids = placed.map((p) => p.id);
  assert.ok(ids.includes('h_me'), 'human badge appears immediately without waiting');
  assert.ok(!ids.includes('s1'), 'human badge does not disable hysteresis for other labels');
  const hBox = placed.find((p) => p.id === 'h_me').box;
  assert.equal(hBox.y + hBox.h, 270, 'human badge sits cleanly above the reserved orb box');
  if (ids.includes('podea')) {
    const pBox = placed.find((p) => p.id === 'podea').box;
    const overlapX = hBox.x < pBox.x + pBox.w && hBox.x + hBox.w > pBox.x;
    const overlapY = hBox.y < pBox.y + pBox.h && hBox.y + hBox.h > pBox.y;
    assert.ok(!(overlapX && overlapY), 'project label never overlaps the human badge');
  }
});
