export interface InstanceParts {
  year?: string;
  month?: string;
  day?: string;
  hour?: string;
  minute?: string;
  second?: string;
}

export interface InitialsOptions {
  stopWords?: Set<string>;
}

import { currentAppLanguage, normalizeLanguage, translate } from '../i18n/i18n-pure.ts';

const DEFAULT_TZ = 'Europe/Paris';
let instanceTimeZone = DEFAULT_TZ;

export function getInstanceTimeZone(): string {
  return instanceTimeZone;
}

export function setInstanceTimeZone(tz: string | null | undefined) {
  const candidate = typeof tz === 'string' ? tz.trim() : '';
  if (!candidate) {
    instanceTimeZone = DEFAULT_TZ;
    return;
  }
  try {
    new Intl.DateTimeFormat('en-US', { timeZone: candidate });
    instanceTimeZone = candidate;
  } catch (e) {
    instanceTimeZone = DEFAULT_TZ;
  }
}

function resolvedLanguage(languageCode?: string | null): string {
  return normalizeLanguage(languageCode) || currentAppLanguage();
}

export function languageLocale(languageCode?: string | null): string {
  return resolvedLanguage(languageCode) === 'en' ? 'en-US' : 'fr-FR';
}

// Cache Intl formatters per (locale, profile) to avoid re-instantiating on each 5s poll.
const CACHE_DT = new Map<string, Intl.DateTimeFormat>();
const CACHE_NF = new Map<string, Intl.NumberFormat>();

function dt(key: string, opts: Intl.DateTimeFormatOptions, languageCode: string | null | undefined): Intl.DateTimeFormat {
  const loc = languageLocale(languageCode);
  const k = `${instanceTimeZone}|${loc}|${key}`;
  let f = CACHE_DT.get(k);
  if (!f) {
    f = new Intl.DateTimeFormat(loc, { timeZone: instanceTimeZone, ...opts });
    CACHE_DT.set(k, f);
  }
  return f;
}

function nf(maxFrac: number, languageCode: string | null | undefined): Intl.NumberFormat {
  const loc = languageLocale(languageCode);
  const k = `${loc}|${maxFrac}`;
  let f = CACHE_NF.get(k);
  if (!f) {
    f = new Intl.NumberFormat(loc, { maximumFractionDigits: maxFrac });
    CACHE_NF.set(k, f);
  }
  return f;
}

const CACHE_DAY_KEY = new Map<string, Intl.DateTimeFormat>();
const CACHE_PARTS = new Map<string, Intl.DateTimeFormat>();

function fmtDayKey(): Intl.DateTimeFormat {
  let f = CACHE_DAY_KEY.get(instanceTimeZone);
  if (!f) {
    f = new Intl.DateTimeFormat('fr-CA', {
      timeZone: instanceTimeZone, year: 'numeric', month: '2-digit', day: '2-digit',
    });
    CACHE_DAY_KEY.set(instanceTimeZone, f);
  }
  return f;
}

function fmtParts() {
  let f = CACHE_PARTS.get(instanceTimeZone);
  if (!f) {
    f = new Intl.DateTimeFormat('en-GB', {
      timeZone: instanceTimeZone, hourCycle: 'h23',
      year: 'numeric', month: '2-digit', day: '2-digit',
      hour: '2-digit', minute: '2-digit', second: '2-digit',
    });
    CACHE_PARTS.set(instanceTimeZone, f);
  }
  return f;
}

export function instanceDayKey(d: Date): string {
  return fmtDayKey().format(d);
}

export function instanceParts(d: Date): InstanceParts {
  const parts: Record<string, string> = {};
  for (const p of fmtParts().formatToParts(d)) parts[p.type] = p.value;
  return parts;
}

export function initials(name: string | null | undefined, opts?: InitialsOptions | null): string {
  const stopWords = opts && opts.stopWords;
  const found = (String(name || '').normalize('NFC').match(/[\p{L}\p{N}]+/gu) || []) as string[];
  const words = found
    .filter((w) => !stopWords || !stopWords.has(w.toLowerCase()));
  if (!words.length) return '?';
  const letters = words.length > 1
    ? [...words[0]][0] + [...words[1]][0]
    : [...words[0]].slice(0, 2).join('');
  return letters.toLocaleUpperCase('fr-FR');
}

export function formatHourMinute(d: Date, languageCode?: string | null): string {
  return dt('hm', { hour: '2-digit', minute: '2-digit' }, languageCode).format(d);
}

export function formatHourMinuteSecond(d: Date, languageCode?: string | null): string {
  return dt('hms', { hour: '2-digit', minute: '2-digit', second: '2-digit' }, languageCode).format(d);
}

export function formatDayMonth(d: Date, languageCode?: string | null): string {
  return dt('dm', { day: '2-digit', month: '2-digit' }, languageCode).format(d);
}

export function formatDateTime(d: Date, languageCode?: string | null): string {
  return `${formatDayMonth(d, languageCode)} ${formatHourMinute(d, languageCode)}`;
}

export function formatWeekday(d: Date, languageCode?: string | null): string {
  return dt('jsem', { weekday: 'long', day: '2-digit', month: '2-digit' }, languageCode).format(d);
}

export function formatShortDay(d: Date, languageCode?: string | null): string {
  return dt('jcourt', { weekday: 'short', day: '2-digit', month: '2-digit' }, languageCode).format(d);
}

export function formatShortDayTime(d: Date, languageCode?: string | null): string {
  return dt('jhcourt', { weekday: 'short', hour: '2-digit', minute: '2-digit' }, languageCode).format(d);
}

export function formatShortDayDateTime(d: Date, languageCode?: string | null): string {
  return dt('jhdcourt', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }, languageCode).format(d);
}

export function formatShortDateTime(d: Date, languageCode?: string | null): string {
  return dt('dch', { dateStyle: 'short', timeStyle: 'short' }, languageCode).format(d);
}

function formatNumber(n: number, maxFrac = 0, languageCode?: string | null): string {
  return nf(maxFrac, languageCode).format(Number(n || 0));
}

export function decimalMark(x: string): string {
  return resolvedLanguage() === 'en' ? String(x) : String(x).replace('.', ',');
}

export function formatInteger(n: number, languageCode?: string | null): string {
  return formatNumber(Math.round(Number(n || 0)), 0, languageCode);
}

export function formatDecimal(n: number, maxFrac = 1, languageCode?: string | null): string {
  return formatNumber(Number(n || 0), maxFrac, languageCode);
}

export function formatPercent(n: number, maxFrac = 1, languageCode?: string | null): string {
  const num = formatDecimal(n, maxFrac, languageCode);
  return resolvedLanguage(languageCode) === 'en' ? `${num}%` : `${num} %`;
}

export function formatShare(part: number, languageCode?: string | null): string {
  const en = resolvedLanguage(languageCode) === 'en';
  if (!(part > 0)) return en ? '0%' : '0 %';
  if (part < 0.01) return en ? '< 1%' : '< 1 %';
  return formatPercent(Math.round(part * 100), 0, languageCode);
}

export function formatSize(n: number, languageCode?: string | null): string {
  const en = resolvedLanguage(languageCode) === 'en';
  if (n < 1024) return `${n} ${en ? 'B' : 'o'}`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} ${en ? 'KB' : 'Ko'}`;
  const mo = Math.round(n / (1024 * 1024) * 10) / 10;
  return en ? `${mo} MB` : `${String(mo).replace('.', ',')} Mo`;
}

export function formatUsage(n: number | null | undefined, languageCode?: string | null): string {
  if (n == null || !Number.isFinite(n)) return '—';
  const v = Math.max(0, Math.round(n));
  if (v < 1000) return String(v);
  if (v < 1e6) return `${Math.round(v / 1000)} k`;
  if (v < 1e9) return `${Math.round(v / 1e6)} M`;
  const en = resolvedLanguage(languageCode) === 'en';
  if (en) return `${(v / 1e9).toFixed(2).replace(/\.00$/, '')} B`;
  return `${(v / 1e9).toFixed(2).replace('.', ',').replace(/,00$/, '')} Md`;
}

export function formatTokensShort(n: number, languageCode?: string | null): string {
  if (n >= 1e6) return `${formatDecimal(n / 1e6, 1, languageCode)} M`;
  if (n >= 1e3) return `${Math.round(n / 1e3)} k`;
  return String(n);
}

export function formatUsd(v: number | null | undefined, languageCode?: string | null): string {
  const l = resolvedLanguage(languageCode);
  if (v == null || !Number.isFinite(v)) return translate(l, 'usage.unpriced');
  if (l === 'en') {
    if (v <= 0) return '$0';
    if (v < 0.01) return '< $0.01';
    if (v < 10) return `$${v.toFixed(2)}`;
    return `$${formatInteger(Math.round(v), 'en')}`;
  }
  if (v <= 0) return '0 $';
  if (v < 0.01) return '< 0,01 $';
  if (v < 10) return `${v.toFixed(2).replace('.', ',')} $`;
  return `${formatInteger(Math.round(v), 'fr').replace(/\u202f|\u00a0/g, ' ')} $`;
}
