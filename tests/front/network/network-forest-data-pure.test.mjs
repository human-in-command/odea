import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  barFirst, hourLabel, zoneOffsetMs,
} from '../../../web/js/network/network-forest-data-pure.js';
import { formatHourMinute } from '../../../web/js/core/formats-pure.js';

const NOW = Date.UTC(2026, 11, 24, 12, 0);

test('the bar starts at the period, and at the default without one', () => {
  assert.equal(barFirst(Number.NaN, NOW), -840);
  assert.equal(barFirst(NOW + 1, NOW), -840);
  assert.equal(barFirst(NOW - 3 * 3600000, NOW), -180);
  assert.equal(barFirst(NOW - 1e13, NOW), -43200);
});

test('the hour of an instant is written as the other screens write it', () => {
  assert.equal(hourLabel(-60, NOW, 'en'), formatHourMinute(new Date(NOW - 3600000), 'en'));
  assert.equal(hourLabel(0, NOW, 'fr'), formatHourMinute(new Date(NOW), 'fr'));
});

test('the zone offset is read at the instant, in milliseconds', () => {
  assert.equal(zoneOffsetMs(NOW), -new Date(NOW).getTimezoneOffset() * 60000);
});
