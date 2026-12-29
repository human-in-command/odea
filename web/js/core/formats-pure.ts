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

export interface CollateOptions {
  numeric?: boolean;
  sensitivity?: 'base' | 'accent' | 'case' | 'variant';
}

import { currentAppLanguage, languageLocale as i18nLanguageLocale, normalizeLanguage, translate } from '../i18n/i18n-pure.ts';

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
    new Intl.DateTimeFormat(undefined, { timeZone: candidate });
    instanceTimeZone = candidate;
  } catch {
    instanceTimeZone = DEFAULT_TZ;
  }
}

function resolvedLanguage(languageCode?: string | null): string {
  return normalizeLanguage(languageCode) || currentAppLanguage();
}

export function languageLocale(languageCode?: string | null): string {
  return i18nLanguageLocale(resolvedLanguage(languageCode));
}

// Cache Intl formatters per (locale, profile) to avoid re-instantiating on each 5s poll.
const CACHE_DT = new Map<string, Intl.DateTimeFormat>();
const CACHE_NF = new Map<string, Intl.NumberFormat>();
const CACHE_COLLATOR = new Map<string, Intl.Collator>();
const CACHE_DECIMAL_SEP = new Map<string, string>();
const CACHE_PARTS = new Map<string, Intl.DateTimeFormat>();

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

function nf(key: string, opts: Intl.NumberFormatOptions, languageCode: string | null | undefined): Intl.NumberFormat {
  const loc = languageLocale(languageCode);
  const k = `${loc}|${key}`;
  let f = CACHE_NF.get(k);
  if (!f) {
    f = new Intl.NumberFormat(loc, opts);
    CACHE_NF.set(k, f);
  }
  return f;
}

function fmtParts(): Intl.DateTimeFormat {
  let f = CACHE_PARTS.get(instanceTimeZone);
  if (!f) {
    f = new Intl.DateTimeFormat(undefined, {
      timeZone: instanceTimeZone,
      calendar: 'iso8601',
      numberingSystem: 'latn',
      hourCycle: 'h23',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
    CACHE_PARTS.set(instanceTimeZone, f);
  }
  return f;
}

function normalizeSpaces(text: string): string {
  return text.replace(/\u202f|\u00a0/g, ' ');
}

export function instanceParts(d: Date): InstanceParts {
  const parts: Record<string, string> = {};
  for (const p of fmtParts().formatToParts(d)) parts[p.type] = p.value;
  return parts;
}

export function instanceDayKey(d: Date): string {
  const p = instanceParts(d);
  return `${p.year}-${p.month}-${p.day}`;
}

export function compareText(a: unknown, b: unknown, opts: CollateOptions = {}, languageCode?: string | null): number {
  const loc = languageLocale(languageCode);
  const key = `${loc}|${opts.numeric ? 1 : 0}|${opts.sensitivity || ''}`;
  let collator = CACHE_COLLATOR.get(key);
  if (!collator) {
    collator = new Intl.Collator(loc, opts);
    CACHE_COLLATOR.set(key, collator);
  }
  return collator.compare(String(a ?? ''), String(b ?? ''));
}

export function initials(name: string | null | undefined, opts?: InitialsOptions | null): string {
  const stopWords = opts && opts.stopWords;
  const found = (String(name || '').normalize('NFC').match(/[\p{L}\p{N}]+/gu) || []) as string[];
  const words = found.filter((w) => !stopWords || !stopWords.has(w.toLowerCase()));
  if (!words.length) return '?';
  const letters = words.length > 1
    ? [...words[0]][0] + [...words[1]][0]
    : [...words[0]].slice(0, 2).join('');
  return letters.toLocaleUpperCase(languageLocale());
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
  return nf(`dec:${maxFrac}`, { maximumFractionDigits: maxFrac }, languageCode).format(Number(n || 0));
}

export function decimalMark(x: string, languageCode?: string | null): string {
  const loc = languageLocale(languageCode);
  let sep = CACHE_DECIMAL_SEP.get(loc);
  if (!sep) {
    sep = nf('dec:1', { maximumFractionDigits: 1 }, languageCode).formatToParts(1.1).find((p) => p.type === 'decimal')?.value ?? '.';
    CACHE_DECIMAL_SEP.set(loc, sep);
  }
  return sep === '.' ? String(x) : String(x).replace('.', sep);
}

export function formatInteger(n: number, languageCode?: string | null): string {
  return formatNumber(Math.round(Number(n || 0)), 0, languageCode);
}

export function formatDecimal(n: number, maxFrac = 1, languageCode?: string | null): string {
  return formatNumber(Number(n || 0), maxFrac, languageCode);
}

export function formatFixedDecimal(n: number, frac = 1, languageCode?: string | null): string {
  return nf(`fix:${frac}`, { minimumFractionDigits: frac, maximumFractionDigits: frac, useGrouping: false }, languageCode).format(Number(n || 0));
}

export function formatPercent(n: number, maxFrac = 1, languageCode?: string | null): string {
  return normalizeSpaces(nf(`pct:${maxFrac}`, { style: 'percent', maximumFractionDigits: maxFrac }, languageCode).format(Number(n || 0) / 100));
}

export function formatShare(part: number, languageCode?: string | null): string {
  if (!(part > 0)) return formatPercent(0, 0, languageCode);
  if (part < 0.01) return `< ${formatPercent(1, 0, languageCode)}`;
  return formatPercent(Math.round(part * 100), 0, languageCode);
}

export function formatSize(n: number, languageCode?: string | null): string {
  const l = resolvedLanguage(languageCode);
  if (n < 1024) return `${n} ${translate(l, 'fmt.unit_b')}`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} ${translate(l, 'fmt.unit_kb')}`;
  const mb = Math.round(n / (1024 * 1024) * 10) / 10;
  return `${formatDecimal(mb, 1, l)} ${translate(l, 'fmt.unit_mb')}`;
}

export function formatUsage(n: number | null | undefined, languageCode?: string | null): string {
  if (n == null || !Number.isFinite(n)) return '—';
  const v = Math.max(0, Math.round(n));
  if (v < 1000) return String(v);
  if (v < 1e6) return `${Math.round(v / 1000)} k`;
  if (v < 1e9) return `${Math.round(v / 1e6)} M`;
  const l = resolvedLanguage(languageCode);
  return `${formatDecimal(Math.round((v / 1e9) * 100) / 100, 2, l)} ${translate(l, 'fmt.unit_billion')}`;
}

export function formatTokensShort(n: number, languageCode?: string | null): string {
  if (n >= 1e6) return `${formatDecimal(n / 1e6, 1, languageCode)} M`;
  if (n >= 1e3) return `${Math.round(n / 1e3)} k`;
  return String(n);
}

function formatUsdAmount(amount: number, frac: number, languageCode: string): string {
  return normalizeSpaces(nf(`usd:${frac}`, {
    style: 'currency',
    currency: 'USD',
    currencyDisplay: 'narrowSymbol',
    minimumFractionDigits: frac,
    maximumFractionDigits: frac,
  }, languageCode).format(amount));
}

export function formatUsd(v: number | null | undefined, languageCode?: string | null): string {
  const l = resolvedLanguage(languageCode);
  if (v == null || !Number.isFinite(v)) return translate(l, 'usage.unpriced');
  if (v <= 0) return formatUsdAmount(0, 0, l);
  if (v < 0.01) return `< ${formatUsdAmount(0.01, 2, l)}`;
  if (v < 10) return formatUsdAmount(v, 2, l);
  return formatUsdAmount(Math.round(v), 0, l);
}
