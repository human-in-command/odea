import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  barFirst, barHourMarks, barPart, hourLabel, isPast, keyMinute, minuteOfPart, zoneOffsetMs,
} from '../../../web/js/network/network-forest-data-pure.js';
import { formatHourMinute } from '../../../web/js/core/formats-pure.js';

const NOW = Date.UTC(2026, 11, 24, 12, 0);

test('the bar starts at the period, and at the default without one', () => {
  assert.equal(barFirst(Number.NaN, NOW), -840);
  assert.equal(barFirst(NOW + 1, NOW), -840);
  assert.equal(barFirst(NOW - 3 * 3600000, NOW), -180);
  assert.equal(barFirst(NOW - 1e13, NOW), -43200);
});

const near = (a, b) => assert.ok(Math.abs(a - b) < 1e-9, `${a} != ${b}`);

test('a place of the bar and an instant are each other', () => {
  assert.equal(barPart(0, -840), 1);
  assert.equal(barPart(-840, -840), 0);
  assert.equal(barPart(-420, -840), 0.5);
  assert.equal(minuteOfPart(0.5, -840), -420);
  near(minuteOfPart(2, -840), 0);
});

test('the keys move the instant by 5 minutes, by 30 with Shift, by an hour with Page keys', () => {
  assert.equal(keyMinute('ArrowLeft', false, 0, -840), -5);
  assert.equal(keyMinute('ArrowUp', false, -100, -840), -95);
  assert.equal(keyMinute('ArrowRight', true, -100, -840), -70);
  assert.equal(keyMinute('PageDown', false, -100, -840), -160);
  assert.equal(keyMinute('PageUp', true, -30, -840), 0);
  assert.equal(keyMinute('Home', false, -100, -840), -840);
  assert.equal(keyMinute('End', false, -100, -840), 0);
  assert.equal(keyMinute('ArrowLeft', false, -839, -840), -840);
  assert.equal(keyMinute('a', false, 0, -840), null);
});

test('the past starts a little before now', () => {
  assert.equal(isPast(-1), true);
  assert.equal(isPast(-0.5), false);
  assert.equal(isPast(0), false);
});

test('the hour of an instant is written as the other screens write it', () => {
  assert.equal(hourLabel(-60, NOW, 'en'), formatHourMinute(new Date(NOW - 3600000), 'en'));
  assert.equal(hourLabel(0, NOW, 'fr'), formatHourMinute(new Date(NOW), 'fr'));
});

test('the hours of the bar are whole hours of the clock, the even ones carry a label', () => {
  const now = Date.UTC(2026, 11, 24, 18, 1);
  const marks = barHourMarks(-840, now, 0);
  for (const mark of marks) assert.equal((now + mark.minute * 60000) % 3600000, 0);
  assert.ok(marks[0].minute >= -840 && marks.at(-1).minute <= 0);
  assert.equal(marks.find((mark) => mark.minute === -1).label, true);
  assert.equal(marks.find((mark) => mark.minute === -61).label, false);
  assert.equal(marks.find((mark) => mark.minute === -1).part, barPart(-1, -840));
});

test('the zone offset is read at the instant, in milliseconds', () => {
  assert.equal(zoneOffsetMs(NOW), -new Date(NOW).getTimezoneOffset() * 60000);
});
