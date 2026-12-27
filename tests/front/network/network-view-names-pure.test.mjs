import { test } from 'node:test';
import assert from 'node:assert/strict';
import { NAME_GAP_PX, NAME_RETURN_WAIT_MS, boxesOverlap, humLabel, humanNodeLabel, nameMayReturn, placeNames } from '../../../web/js/network/network-view-names-pure.js';

const box = (x, y, w = 10, h = 4) => ({ x, y, w, h });

test('two names never overlap, the first placed wins', () => {
  const names = [
    { id: 'a', box: box(0, 0) },
    { id: 'b', box: box(5, 2) },
    { id: 'c', box: box(20, 0) },
  ];
  assert.deepEqual(placeNames(names, {}, 0), ['a', 'c']);
});

test('touching boxes do not overlap without gap, and keep 6 px air when gap applies', () => {
  assert.equal(NAME_GAP_PX, 6);
  assert.equal(boxesOverlap(box(0, 0), box(10, 0)), false);
  assert.equal(boxesOverlap(box(0, 0), box(9, 0)), true);
  assert.equal(boxesOverlap(box(0, 0), box(10, 0), NAME_GAP_PX), true);
  assert.equal(boxesOverlap(box(0, 0), box(15, 0), NAME_GAP_PX), true);
  assert.equal(boxesOverlap(box(0, 0), box(16, 0), NAME_GAP_PX), false);
  assert.deepEqual(placeNames([
    { id: 'a', box: box(0, 0) },
    { id: 'tight', box: box(15, 0) },
    { id: 'clear', box: box(16, 0) },
  ], {}, 0), ['a', 'clear']);
});

test('a name that left waits 0.7 seconds before coming back', () => {
  const names = [{ id: 'a', box: box(0, 0) }];
  assert.equal(NAME_RETURN_WAIT_MS, 700);
  assert.deepEqual(placeNames(names, { a: 1000 }, 1699), []);
  assert.deepEqual(placeNames(names, { a: 1000 }, 1700), ['a']);
  assert.equal(nameMayReturn(null, 0), true);
});

test('humanNodeLabel resolves the real g.hviz human node shape without .label', () => {
  const realNode = { humain: { handle: 'alice@example', name: 'alice' }, peerName: 'alice', invite: false, teammate: false };
  const humans = [{ handle: 'alice@example', name: 'alice', invite: false, teammate: false }];
  assert.equal(humLabel(humans[0]), 'Alice');
  assert.equal(humanNodeLabel(realNode, humans), 'Alice');
  assert.equal(humanNodeLabel(realNode), 'Alice');
  assert.equal(humanNodeLabel({ label: 'Fallback' }), 'Fallback');
  assert.equal(humanNodeLabel(null, humans), '');
});
