import test from 'node:test';
import assert from 'node:assert/strict';

import { plateBaseHeight, plateHeadroom, plateLayout } from '../../../web/js/network/network-plate-layout-pure.ts';

const PX = 144;
const CAP = 62;

test('an ordinary capital keeps the plate height and text position it had before', () => {
  assert.equal(plateBaseHeight(PX), Math.ceil(PX * 1.3));
  const layout = plateLayout(PX, CAP, CAP);
  assert.equal(layout.H, 188);
  assert.equal(layout.baseline, 188 / 2 + PX * 0.04);
  assert.equal(layout.badgeY, 188 / 2);
});

test('round capitals overshooting the cap line by a few pixels add no room', () => {
  assert.equal(plateHeadroom(PX, CAP + 0.02 * PX, CAP), 0);
  assert.equal(plateHeadroom(PX, CAP + PX * 0.03, CAP), 0);
  assert.deepEqual(plateLayout(PX, CAP + 2, CAP), plateLayout(PX, CAP, CAP));
});

test('a missing or non-finite measure adds no room', () => {
  assert.equal(plateHeadroom(PX, Number.NaN, CAP), 0);
  assert.equal(plateHeadroom(PX, CAP + 40, Number.NaN), 0);
  assert.equal(plateHeadroom(PX, Number.POSITIVE_INFINITY, CAP), 0);
  assert.equal(plateLayout(PX, undefined, undefined).H, 188);
});

test('an accent adds whole pixels of room at the top, enough to lift it off the cap line', () => {
  const accent = CAP + 26;
  const room = plateHeadroom(PX, accent, CAP);
  assert.equal(Number.isInteger(room), true);
  assert.ok(room >= accent - CAP - PX * 0.03, `room ${room} too small`);
  assert.ok(room <= accent - CAP - PX * 0.03 + 1, `room ${room} too large`);
});

test('an accent keeps the letters size and their distance from the bottom, the badge stays on the letters', () => {
  const plain = plateLayout(PX, CAP, CAP);
  const accented = plateLayout(PX, CAP + 26, CAP);
  const room = accented.H - plain.H;
  assert.ok(room > 0);
  assert.equal(accented.baseline - plain.baseline, room);
  assert.equal(accented.H - accented.baseline, plain.H - plain.baseline);
  assert.equal(accented.badgeY, plain.badgeY + room);
  assert.equal(accented.baseline - accented.badgeY, plain.baseline - plain.badgeY);
});

test('the top of the tallest accent stays at the cap line of an ordinary label, less the overshoot allowance', () => {
  const accent = CAP + 26;
  const layout = plateLayout(PX, accent, CAP);
  const inkTop = layout.baseline - accent;
  const capTop = plateLayout(PX, CAP, CAP).baseline - CAP;
  assert.ok(inkTop <= capTop, 'accent must not sit below the cap line');
  assert.ok(capTop - inkTop <= PX * 0.03 + 1, 'accent must not rise more than the allowance above the cap line');
  assert.ok(inkTop >= capTop - PX * 0.03 - 1, 'accent must not rise above the allowance');
});

test('the room grows with the measured ascent and never shrinks a plate', () => {
  let previous = 0;
  for (const extra of [0, 5, 10, 20, 40]) {
    const room = plateHeadroom(PX, CAP + extra, CAP);
    assert.ok(room >= previous);
    previous = room;
  }
  assert.equal(plateHeadroom(PX, CAP - 30, CAP), 0);
});

test('a cedilla adds room at the bottom only, the letters and the badge stay where they were', () => {
  const plain = plateLayout(PX, CAP, CAP, 0, 0);
  const low = plateLayout(PX, CAP, CAP, 29, 0);
  assert.deepEqual(plain, plateLayout(PX, CAP, CAP));
  assert.equal(low.H, plain.H + plateHeadroom(PX, 29, 0));
  assert.ok(low.H > plain.H);
  assert.equal(low.baseline, plain.baseline);
  assert.equal(low.badgeY, plain.badgeY);
  assert.deepEqual(plateLayout(PX, CAP, CAP, PX * 0.03, 0), plain);
});

test('an accented capital and a cedilla each get their own room', () => {
  const plain = plateLayout(PX, CAP, CAP, 0, 0);
  const accented = plateLayout(PX, CAP + 26, CAP, 0, 0);
  const both = plateLayout(PX, CAP + 26, CAP, 29, 0);
  assert.equal(both.H - accented.H, plateHeadroom(PX, 29, 0));
  assert.equal(both.baseline, accented.baseline);
  assert.equal(both.badgeY - plain.badgeY, accented.H - plain.H);
});
