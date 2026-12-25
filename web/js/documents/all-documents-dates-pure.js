// @ts-check

import { formatDayMonth, formatHourMinute, formatWeekday, parisDayKey } from '../core/formats-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/**
 * @param {unknown} iso
 * @returns {Date | null}
 */
function parseIso(iso) {
  if (!iso) return null;
  const d = new Date(String(iso).replace(/(\.\d{3})\d+/, '$1'));
  return isNaN(d.getTime()) ? null : d;
}

/**
 * @param {unknown} now
 * @returns {Date}
 */
function ref(now) {
  return now instanceof Date && !isNaN(now.getTime()) ? now : new Date();
}

/**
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
 * @param {unknown} iso
 * @returns {string}
 */
export function day(iso) {
  const d = parseIso(iso);
  return d ? parisDayKey(d) : '';
}

/**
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
