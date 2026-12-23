// @ts-check
/*
 * Odea v2 — all-documents-dates-pure.js: the dates of the all-threads Documents view: the time
 * of a line ("09:04" today, "09/10 18:30" before), the Paris day it falls on, the divider of a
 * day and the periods of the chips. Pure: no DOM, no network.
 */

import { formatDayMonth, formatHourMinute, formatWeekday, parisDayKey } from '../core/formats-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/**
 * The instant of an ISO date, or null when it is not one.
 * @param {unknown} iso
 * @returns {Date | null}
 */
function parseIso(iso) {
  if (!iso) return null;
  const d = new Date(String(iso).replace(/(\.\d{3})\d+/, '$1'));
  return isNaN(d.getTime()) ? null : d;
}

/**
 * The reference instant: `now` when it is a date, else the current time.
 * @param {unknown} now
 * @returns {Date}
 */
function ref(now) {
  return now instanceof Date && !isNaN(now.getTime()) ? now : new Date();
}

/**
 * "09:04" the same day, otherwise "09/10 18:30", Paris time.
 * @param {unknown} iso
 * @param {Date} [now]
 * @returns {string}
 */
export function whenAt(iso, now = new Date()) {
  const d = parseIso(iso);
  if (!d) return '—';
  return parisDayKey(d) === parisDayKey(ref(now)) ? formatHourMinute(d) : `${formatDayMonth(d)} ${formatHourMinute(d)}`;
}

/**
 * The Paris day of an instant, "2026-10-30"; '' without a date.
 * @param {unknown} iso
 * @returns {string}
 */
export function day(iso) {
  const d = parseIso(iso);
  return d ? parisDayKey(d) : '';
}

/**
 * The divider of a day: "Aujourd’hui", "Hier", otherwise "jeudi 28/10".
 * @param {string | null | undefined} key
 * @param {Date} [now]
 * @returns {string}
 */
export function dayLabel(key, now = new Date()) {
  if (!key) return tp('dt.no_date');
  const r = ref(now);
  if (key === parisDayKey(r)) return tp('docs.periode_jour');
  if (key === parisDayKey(new Date(r.getTime() - 86400e3))) return tp('dt.yesterday');
  const d = new Date(`${key}T12:00:00Z`);
  const t = formatWeekday(d);
  return t.charAt(0).toUpperCase() + t.slice(1);
}

/**
 * Does the activity fall within the period? `jour`: the Paris day; `7j`, `30j`: the last 24
 * h × N. Without a date: only "all".
 * @param {unknown} iso
 * @param {string | null | undefined} period
 * @param {Date} [now]
 * @returns {boolean}
 */
export function inPeriod(iso, period, now = new Date()) {
  if (!period) return true;
  const d = parseIso(iso);
  if (!d) return false;
  const r = ref(now);
  if (period === 'jour') return parisDayKey(d) === parisDayKey(r);
  const n = period === '7j' ? 7 : period === '30j' ? 30 : null;
  return n === null ? true : r.getTime() - d.getTime() <= n * 86400e3;
}
