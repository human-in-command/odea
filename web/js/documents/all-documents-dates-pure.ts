
import { formatDayMonth, formatHourMinute, formatWeekday, parisDayKey } from '../core/formats-pure.js';
import { tp } from '../i18n/i18n-pure.js';

function parseIso(iso: unknown): Date | null {
  if (!iso) return null;
  const d = new Date(String(iso).replace(/(\.\d{3})\d+/, '$1'));
  return isNaN(d.getTime()) ? null : d;
}

function ref(now: unknown): Date {
  return now instanceof Date && !isNaN(now.getTime()) ? now : new Date();
}

export function whenAt(iso: unknown, now: Date = new Date()): string {
  const d = parseIso(iso);
  if (!d) return '—';
  return parisDayKey(d) === parisDayKey(ref(now)) ? formatHourMinute(d) : `${formatDayMonth(d)} ${formatHourMinute(d)}`;
}

export function day(iso: unknown): string {
  const d = parseIso(iso);
  return d ? parisDayKey(d) : '';
}

export function dayLabel(key: string | null | undefined, now: Date = new Date()): string {
  if (!key) return tp('dt.no_date');
  const r = ref(now);
  if (key === parisDayKey(r)) return tp('docs.periode_jour');
  if (key === parisDayKey(new Date(r.getTime() - 86400e3))) return tp('dt.yesterday');
  const d = new Date(`${key}T12:00:00Z`);
  const t = formatWeekday(d);
  return t.charAt(0).toUpperCase() + t.slice(1);
}

export function inPeriod(iso: unknown, period: string | null | undefined, now: Date = new Date()): boolean {
  if (!period) return true;
  const d = parseIso(iso);
  if (!d) return false;
  const r = ref(now);
  if (period === 'jour') return parisDayKey(d) === parisDayKey(r);
  const n = period === '7j' ? 7 : period === '30j' ? 30 : null;
  return n === null ? true : r.getTime() - d.getTime() <= n * 86400e3;
}
