
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const JS = fileURLToPath(new URL('../../../web/js/', import.meta.url));
const I = await import(JS + 'i18n/i18n-pure.js');
const F = await import(JS + 'core/formats-pure.ts');

const INSTANT = new Date('2026-11-25T17:05:09Z'); // 18:05:09 Paris time (CET, UTC+1)
const ETE = new Date('2026-07-14T22:30:00Z');     // 15/07 00:30 Paris time (CEST, UTC+2)

test('languageLocale follows the active language and accepts an explicit language', () => {
  I.setAppLanguage('fr');
  assert.equal(F.languageLocale(), 'fr-FR');
  assert.equal(F.languageLocale('en'), 'en-US');
  I.setAppLanguage('en');
  assert.equal(F.languageLocale(), 'en-US');
  assert.equal(F.languageLocale('fr'), 'fr-FR');
  I.setAppLanguage('fr');
});

test('dates and times keep the Europe/Paris timezone in FR and EN', () => {
  assert.equal(F.formatHourMinute(INSTANT, 'fr'), '18:05');
  assert.equal(F.formatHourMinuteSecond(INSTANT, 'fr'), '18:05:09');
  assert.equal(F.formatDayMonth(INSTANT, 'fr'), '25/11');
  assert.equal(F.formatDateTime(INSTANT, 'fr'), '25/11 18:05');
  assert.equal(F.formatDateTime(ETE, 'fr'), '15/07 00:30');
  assert.match(F.formatHourMinute(INSTANT, 'en'), /06:05\s*PM/);
  assert.match(F.formatHourMinuteSecond(INSTANT, 'en'), /06:05:09\s*PM/);
  assert.equal(F.formatDayMonth(INSTANT, 'en'), '11/25');
  assert.match(F.formatDateTime(ETE, 'en'), /^07\/15 12:30\s*AM$/);
  assert.equal(F.instanceDayKey(ETE), '2026-07-15');
});

test('weekdays and short dates follow the active language', () => {
  assert.match(F.formatWeekday(INSTANT, 'fr'), /mercredi.*25\/11/i);
  assert.match(F.formatWeekday(INSTANT, 'en'), /wednesday.*11\/25/i);
  assert.match(F.formatShortDay(INSTANT, 'fr'), /mer\..*25\/11/i);
  assert.match(F.formatShortDay(INSTANT, 'en'), /wed.*11\/25/i);
  assert.match(F.formatShortDayTime(INSTANT, 'fr'), /mer\..*18:05/i);
  assert.match(F.formatShortDayTime(INSTANT, 'en'), /wed.*06:05\s*PM/i);
  assert.ok(F.formatShortDateTime(INSTANT, 'fr').includes('18:05'));
  assert.match(F.formatShortDateTime(INSTANT, 'en'), /6:05\s*PM/);
});

test('numbers and percentages follow fr-FR / en-US', () => {
  assert.equal(F.formatInteger(12345, 'fr').replace(/\u202f|\u00a0/g, ' '), '12 345');
  assert.equal(F.formatInteger(12345, 'en'), '12,345');
  assert.equal(F.formatDecimal(12.5, 1, 'fr'), '12,5');
  assert.equal(F.formatDecimal(12.5, 1, 'en'), '12.5');
  assert.equal(F.formatPercent(47, 1, 'fr'), '47 %');
  assert.equal(F.formatPercent(47, 1, 'en'), '47%');
  assert.equal(F.formatPercent(12.5, 1, 'fr'), '12,5 %');
  assert.equal(F.formatPercent(12.5, 1, 'en'), '12.5%');
  assert.equal(F.formatShare(0, 'fr'), '0 %');
  assert.equal(F.formatShare(0, 'en'), '0%');
  assert.equal(F.formatShare(0.004, 'fr'), '< 1 %');
  assert.equal(F.formatShare(0.004, 'en'), '< 1%');
  assert.equal(F.formatShare(0.47, 'fr'), '47 %');
  assert.equal(F.formatShare(0.47, 'en'), '47%');
});

test('base-1024 sizes follow o/Ko/Mo (FR) and B/KB/MB (EN)', () => {
  const MO = 1024 * 1024;
  assert.equal(F.formatSize(512, 'fr'), '512 o');
  assert.equal(F.formatSize(512, 'en'), '512 B');
  assert.equal(F.formatSize(240 * 1024, 'fr'), '240 Ko');
  assert.equal(F.formatSize(240 * 1024, 'en'), '240 KB');
  assert.equal(F.formatSize(1.5 * MO, 'fr'), '1,5 Mo');
  assert.equal(F.formatSize(1.5 * MO, 'en'), '1.5 MB');
  assert.equal(F.formatSize(10 * MO, 'en'), '10 MB');
});

test('tokens and USD amounts follow FR and EN', () => {
  assert.equal(F.formatUsage(2_475_567_240, 'fr'), '2,48 Md');
  assert.equal(F.formatUsage(2_475_567_240, 'en'), '2.48 B');
  assert.equal(F.formatUsage(13_000_000_000, 'fr'), '13 Md');
  assert.equal(F.formatUsage(13_000_000_000, 'en'), '13 B');
  assert.equal(F.formatTokensShort(6_500_000, 'fr'), '6,5 M');
  assert.equal(F.formatTokensShort(6_500_000, 'en'), '6.5 M');
  assert.equal(F.formatUsd(null, 'fr'), 'sans prix');
  assert.equal(F.formatUsd(null, 'en'), 'unpriced');
  assert.equal(F.formatUsd(0, 'fr'), '0 $');
  assert.equal(F.formatUsd(0, 'en'), '$0');
  assert.equal(F.formatUsd(0.001, 'fr'), '< 0,01 $');
  assert.equal(F.formatUsd(0.001, 'en'), '< $0.01');
  assert.equal(F.formatUsd(3.456, 'fr'), '3,46 $');
  assert.equal(F.formatUsd(3.456, 'en'), '$3.46');
  assert.equal(F.formatUsd(6012.3, 'fr'), '6 012 $');
  assert.equal(F.formatUsd(6012.3, 'en'), '$6,012');
});

test('dynamic switch via setAppLanguage', () => {
  I.setAppLanguage('en');
  assert.equal(F.formatSize(1536), '2 KB');
  assert.equal(F.formatUsd(3.456), '$3.46');
  assert.equal(F.formatDayMonth(INSTANT), '11/25');
  I.setAppLanguage('fr');
  assert.equal(F.formatSize(1536), '2 Ko');
  assert.equal(F.formatUsd(3.456), '3,46 $');
  assert.equal(F.formatDayMonth(INSTANT), '25/11');
});

test('instance timezone: west of UTC, east of UTC, midnight crossing, DST, and Europe/Paris fallback', async () => {
  const W = await import(JS + 'wakeups/wakeups-pure.ts');
  const WD = await import(JS + 'wakeups/wakeups-display-pure.ts');

  const midnightCross = new Date('2026-07-15T02:30:00Z');
  const nyDstBefore = new Date('2026-03-08T06:30:00Z');
  const nyDstAfter = new Date('2026-03-08T07:30:00Z');
  const tokyoNextDay = new Date('2026-07-14T16:30:00Z');

  F.setInstanceTimeZone('America/New_York');
  assert.equal(F.getInstanceTimeZone(), 'America/New_York');
  assert.equal(F.instanceDayKey(midnightCross), '2026-07-14');
  assert.equal(F.formatDateTime(midnightCross, 'fr'), '14/07 22:30');
  assert.equal(F.formatHourMinute(nyDstBefore, 'fr'), '01:30');
  assert.equal(F.formatHourMinute(nyDstAfter, 'fr'), '03:30');
  assert.deepEqual(W.instanceTimeOf(midnightCross), { date: '2026-07-14', time: '22:30', weekday: 2 });
  assert.equal(WD.dateOrTime('2026-07-15T02:30:00Z', new Date('2026-07-14T23:00:00Z')), '22:30');

  F.setInstanceTimeZone('Asia/Tokyo');
  assert.equal(F.getInstanceTimeZone(), 'Asia/Tokyo');
  assert.equal(F.instanceDayKey(tokyoNextDay), '2026-07-15');
  assert.equal(F.formatDateTime(tokyoNextDay, 'fr'), '15/07 01:30');
  assert.deepEqual(W.instanceTimeOf(tokyoNextDay), { date: '2026-07-15', time: '01:30', weekday: 3 });
  assert.equal(WD.dateOrTime('2026-07-14T16:30:00Z', new Date('2026-07-15T05:00:00Z')), '01:30');

  F.setInstanceTimeZone('');
  assert.equal(F.getInstanceTimeZone(), 'Europe/Paris');
  F.setInstanceTimeZone('Invalid/Zone');
  assert.equal(F.getInstanceTimeZone(), 'Europe/Paris');

  F.setInstanceTimeZone('Europe/Paris');
  assert.equal(F.formatHourMinute(INSTANT, 'fr'), '18:05');
  assert.equal(F.instanceDayKey(ETE), '2026-07-15');
  assert.equal(F.formatHourMinute(new Date('2026-03-29T00:30:00Z'), 'fr'), '01:30');
  assert.equal(F.formatHourMinute(new Date('2026-03-29T01:30:00Z'), 'fr'), '03:30');
});
