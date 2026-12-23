// Odea v2 — the tracks that cross are taken up and laid again, the others keep their bed.
import test from 'node:test';
import assert from 'node:assert/strict';
import { rerouter } from '../../../web/js/network/network-city-reroute-pure.js';

const track = (...points) => ({ sig: '', cells: [], pad: null, tracks: [{ net: '', end: '', points: points.map(([x, z]) => ({ x, z })) }] });
const across = track([0, 50], [100, 50]), down = track([50, 0], [50, 100]), around = track([50, 0], [120, 0], [120, 100], [50, 100]);

/** Runs the router to its end; `price` counts the corners. */
function run(board, free, ways) {
  const step = rerouter(board, [], free, {
    *again(id) { yield* ways[id] || []; },
    set: (id, laid) => board.set(id, laid),
    price: (laid) => laid.tracks[0].points.length,
  });
  let turns = 0;
  while (!step()) assert.ok(turns++ < 100, 'it ends');
}

test('a track that crosses takes a way around', () => {
  const board = new Map([['a', across], ['b', down]]);
  run(board, ['a', 'b'], { a: [across], b: [down, around] });
  assert.equal(board.get('b'), around);
  assert.equal(board.get('a'), across);
});

test('a track laid before keeps its bed, even when it crosses', () => {
  const board = new Map([['a', across], ['b', down]]);
  run(board, ['a'], { a: [across], b: [around] });
  assert.equal(board.get('b'), down);
});

test('a way that costs more than the crossing is not taken', () => {
  const board = new Map([['a', across], ['b', down]]), long = track(...Array.from({ length: 40 }, (_, i) => [200 + i, i % 2]));
  run(board, ['a', 'b'], { a: [across], b: [long] });
  assert.equal(board.get('b'), down);
});
