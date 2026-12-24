// Run: node --test tests/front/for-you/for-you-motion-pure.test.mjs

import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  duration, tiltDeg, ease, centres, indexAt, rowPose, cardPose, cardCut, haloShares, passPose, plan, positionAfter, waitBeforeStart, wheelStart,
  wheelSteps,
} from '../../../web/js/for-you/for-you-motion-pure.js';

const rows = (n) => Array.from({ length: n }, () => ({ kind: 'waiting' }));
const view = { openRow: 92, above: 320, below: 320, kind: 'waiting' };

test('the duration and the tilt grow with the square root of the jump', () => {
  assert.equal(duration(1) + 0, 450);
  assert.equal(Math.round(duration(10)), 774);
  assert.equal(Math.round(tiltDeg(4) * 10) / 10, 3.8);
  assert.ok(ease(0) === 0 && ease(1) === 1 && ease(0.5) > 0.5);
});

test('the position in the list gives the row, with its fraction', () => {
  const at = centres([{ kind: 'head' }, ...rows(3)]);
  assert.deepEqual(at, [22, 73, 131, 189]);
  assert.equal(indexAt(at, 73), 1);
  assert.equal(indexAt(at, 102), 1.5);
  assert.deepEqual(centres([{ kind: 'past' }, { kind: 'past' }]), [32, 96]);
  assert.equal(indexAt(at, 999), 3);
});

test('the halo goes from one colour to the next as the list does', () => {
  const colors = ['red', 'blue', 'blue', null];
  assert.deepEqual([...haloShares(colors, 0)], [['red', 1]]);
  assert.deepEqual([...haloShares(colors, 0.25)], [['red', 0.75], ['blue', 0.25]]);
  assert.deepEqual([...haloShares(colors, 1.5)], [['blue', 1]]);
  assert.deepEqual([...haloShares(colors, 2.5)], [['blue', 0.5]]);
});

test('a card is cut where the outline ends, on the side it slides to', () => {
  assert.deepEqual(cardCut(600, 600, 0), { top: 0, bottom: 0 });
  assert.deepEqual(cardCut(600, 600, -40), { top: 40, bottom: 0 });
  assert.deepEqual(cardCut(600, 500, 10), { top: 40, bottom: 60 });
});

test('rows turn away from the middle line, smaller and paler, and are gone before the tab', () => {
  assert.equal(rowPose(0, view).opacity, 0);
  assert.equal(rowPose(28, view).opacity, 0);
  assert.ok(rowPose(42, view).opacity > 0 && rowPose(42, view).opacity < rowPose(58, view).opacity);
  assert.equal(rowPose(20, { ...view, kind: 'head' }).opacity, 0);
  assert.equal(rowPose(0, view).turn + 0, 0);
  const near = rowPose(64, view);
  const far = rowPose(256, view);
  assert.ok(near.y > 64, 'the rows make room for the chosen one');
  assert.ok(far.z < near.z && far.opacity < near.opacity && far.turn < near.turn);
  assert.equal(rowPose(-64, view).y, -near.y);
  assert.ok(rowPose(64, { ...view, kind: 'past' }).opacity < near.opacity);
  assert.equal(rowPose(900, view).opacity, 0);
});

test('a card away from the position is gone, one in place is whole', () => {
  assert.deepEqual([cardPose(0).y, cardPose(0).opacity], [0, 1]);
  assert.equal(cardPose(1).y, 120);
  assert.equal(cardPose(-3).y, -120);
  assert.equal(cardPose(0.6).opacity, 0);
});

test('only the titles in between pass by', () => {
  const at = { from: 0, to: 6, height: 600 };
  assert.equal(passPose({ ...at, i: 3, p: 0 }).opacity, 0);
  assert.ok(passPose({ ...at, i: 3, p: 3 }).opacity > 0.5);
  assert.equal(passPose({ ...at, i: 3, p: 6 }).opacity, 0);
});

test('a motion ends exactly on its row, still, and can start again from where it is', () => {
  const at = centres(rows(11));
  const { moving, total, frames } = plan(at, at[0], 10);
  assert.equal(total, moving + 180);
  const last = frames.at(-1);
  assert.deepEqual([last.offset, last.s, last.tilt, last.z], [1, at[10], 0, 0]);
  assert.equal(frames[0].s, at[0]);
  assert.ok(frames.some((f) => f.tilt > 1));
  const there = positionAfter(at[0], at[10], 200, moving);
  assert.ok(there > at[0] && there < at[10]);
  assert.equal(plan(at, there, 2).frames[0].s, there);
});

test('one start every 150 ms', () => {
  assert.equal(waitBeforeStart(1000, 900), 50);
  assert.equal(waitBeforeStart(1000, 800), 0);
});

const feed = (events) => {
  let state = wheelStart();
  return events.map((e) => {
    const out = wheelSteps(state, { deltaMode: 0, ...e });
    state = out.state;
    return out.steps;
  });
};
const total = (steps) => steps.reduce((a, b) => a + b, 0);

test('five quick notches move by five questions', () => {
  const notches = Array.from({ length: 5 }, (_, i) => ({ deltaY: 100, wheelDeltaY: -120, time: 1000 + i * 40 }));
  assert.equal(total(feed(notches)), 5);
  assert.equal(total(feed(notches.map((e) => ({ ...e, deltaY: -100 })))), -5);
});

test('a touchpad: 30 px for the first question, 130 px for the next, the momentum ignored', () => {
  const slow = Array.from({ length: 40 }, (_, i) => ({ deltaY: 8, time: 1000 + i * 16 }));
  assert.equal(feed(slow.slice(0, 4)).filter(Boolean).length, 1);
  assert.equal(total(feed(slow)), 1 + Math.floor((40 - 4) * 8 / 130));
  const flick = [40, 60, 80].map((deltaY, i) => ({ deltaY, time: 1000 + i * 16 }))
    .concat(Array.from({ length: 30 }, (_, i) => ({ deltaY: Math.max(1, Math.round(40 * 0.85 ** i)), time: 1048 + i * 16 })));
  const moved = total(feed(flick));
  assert.ok(moved >= 1 && moved <= 2, `a flick moves a little, got ${moved}`);
});
