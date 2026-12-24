import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  chainsOf, cellAt, lifeAt, pastFactor, piecesOf, stampedActivity, strengthOf, stripeCount, widthOf,
  WIDTH_MIN, SAMPLE_MS, ENDED_DIM,
} from '../../../web/js/network/network-forest-columns-pure.js';

const T0 = Date.UTC(2026, 11, 24, 8, 0);
const H = 3600000;
const NOW = T0 + 4 * H;

function life(over) {
  return {
    code: 'a', startMs: T0, endMs: Infinity, hibernatedMs: null, wokenMs: null, successorCode: null, succession: null,
    efforts: [], context: [], activity: [], sess: { state: 'busy', hibernated: false, metrics: null }, lifetimeMin: 60,
    working: false, ...over,
  };
}

test('the width follows the context and stays at the least when it is unknown', () => {
  assert.equal(widthOf(null), WIDTH_MIN);
  assert.equal(widthOf(undefined), WIDTH_MIN);
  assert.equal(widthOf(0), WIDTH_MIN);
  assert.ok(widthOf(300000) > widthOf(30000));
  assert.ok(Math.abs(widthOf(300000) - (WIDTH_MIN + 41)) < 1e-9);
});

test('a handoff chain is one column, a launch without a successor is its own', () => {
  const lives = [
    life({ code: 'b', startMs: T0 + H, endMs: T0 + 2 * H, successorCode: 'c', succession: 'handoff' }),
    life({ code: 'a', startMs: T0, endMs: T0 + H, successorCode: 'b', succession: 'handoff' }),
    life({ code: 'c', startMs: T0 + 2 * H }),
    life({ code: 'z', startMs: T0 }),
  ];
  const chains = chainsOf(lives).map((c) => c.map((l) => l.code));
  assert.deepEqual(chains.map((c) => c.join('>')).sort(), ['a>b>c', 'z']);
});

test('a cycle of successors still gives each life one column', () => {
  const lives = [life({ code: 'p', successorCode: 'q' }), life({ code: 'q', successorCode: 'p' })];
  const chains = chainsOf(lives);
  assert.equal(chains.reduce((n, c) => n + c.length, 0), 2);
});

test('the life alive at an instant is the one whose span holds it', () => {
  const lives = [life({ code: 'a', startMs: T0, endMs: T0 + H }), life({ code: 'b', startMs: T0 + H })];
  chainsOf(lives);
  assert.equal(lifeAt(lives, T0 + 10 * 60000)?.code, 'a');
  assert.equal(lifeAt(lives, T0 + H)?.code, 'b');
  assert.equal(lifeAt(lives, T0 - 1), null);
});

test('the past fades from 1 at the instant toward its low', () => {
  assert.equal(pastFactor(0), 1);
  assert.ok(pastFactor(600) < 1);
  assert.ok(pastFactor(1e9) >= 0.46 - 1e-9);
});

test('an ended session stops at its end and is dimmed, with no present sign of its own', () => {
  const chain = chainsOf([life({ code: 'e', endMs: T0 + H, sess: { state: 'ended' } })])[0];
  const pieces = piecesOf(chain, T0, NOW, NOW);
  assert.equal(pieces.at(-1).toMs, T0 + H);
  assert.equal(pieces.at(-1).ended, true);
  assert.ok(Math.abs(strengthOf({ ...pieces[0], factor: 1 }) - ENDED_DIM) < 1e-9);
  assert.equal(cellAt(chain, T0 + 2 * H, NOW), null);
});

test('a hibernation shows as a thread in the past, a handoff as a step', () => {
  const hib = chainsOf([life({ code: 'h', endMs: T0 + H, hibernatedMs: T0 + H / 2, wokenMs: T0 + H, succession: 'hibernation', successorCode: 'g' }),
    life({ code: 'g', startMs: T0 + 2 * H })])[0];
  assert.equal(cellAt(hib, T0 + H * 0.75, NOW).kind, 'thread');
  assert.equal(cellAt(hib, T0 + 1.5 * H, NOW).kind, 'thread');
  const hand = chainsOf([life({ code: 'x', endMs: T0 + H, succession: 'handoff', successorCode: 'y' }),
    life({ code: 'y', startMs: T0 + H + SAMPLE_MS })])[0];
  assert.equal(cellAt(hand, T0 + H + 60000, NOW).kind, 'step');
});

test('the level in force sets the sides; an unknown level gives a round column', () => {
  const chain = chainsOf([life({ efforts: [{ at: T0, level: 'advanced' }, { at: T0 + H, level: 'max' }] })])[0];
  assert.equal(cellAt(chain, T0 + 60000, NOW).sides, 4);
  assert.equal(cellAt(chain, T0 + H + 60000, NOW).sides, 8);
  const round = chainsOf([life({ code: 'r' })])[0];
  assert.equal(cellAt(round, T0 + 60000, NOW).sides, 0);
});

test('the layer is work or rest from the activity, nothing beyond seven days', () => {
  const act = stampedActivity([{ start: new Date(T0).toISOString(), output: 5 }, { start: new Date(T0 + 600000).toISOString(), output: 0 }]);
  const chain = chainsOf([life({ activity: act })])[0];
  assert.equal(cellAt(chain, T0 + 60000, NOW).layer, 'work');
  assert.equal(cellAt(chain, T0 + 700000, NOW).layer, 'rest');
  const old = chainsOf([life({ code: 'old', startMs: T0 - 8 * 24 * H, endMs: T0 - 8 * 24 * H + H, activity: act })])[0];
  assert.equal(cellAt(old, T0 - 8 * 24 * H + 60000, NOW).layer, null);
});

test('pieces merge while they stay alike', () => {
  const chain = chainsOf([life({})])[0];
  const pieces = piecesOf(chain, T0, T0 + H, NOW);
  assert.equal(pieces.length, 1);
  assert.equal(pieces[0].toMs - pieces[0].fromMs, H);
});

test('the stripes of a hibernation are counted every sixteen units', () => {
  assert.equal(stripeCount(47), 2);
  assert.equal(stripeCount(-5), 0);
});
