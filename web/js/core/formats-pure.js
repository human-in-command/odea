// @ts-check

/**
 * @typedef {object} ParisParts
 * @property {string} [year]
 * @property {string} [month]
 * @property {string} [day]
 * @property {string} [hour]
 * @property {string} [minute]
 * @property {string} [second]
 */

/**
 * @typedef {object} InitialsOptions
 * @property {Set<string>} [stopWords]
 */

import { currentAppLanguage, normalizeLanguage, translate } from '../i18n/i18n-pure.js';

const DEFAULT_TZ = 'Europe/Paris';
let instanceTimeZone = DEFAULT_TZ;

/** @returns {string} */
export function getInstanceTimeZone() {
  return instanceTimeZone;
}

/** @param {string|null|undefined} tz */
export function setInstanceTimeZone(tz) {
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

/** @param {string|null|undefined} [languageCode] @returns {string} */
function resolvedLanguage(languageCode) {
  return normalizeLanguage(languageCode) || currentAppLanguage();
}

/** @param {string|null|undefined} [languageCode] @returns {string} */
export function languageLocale(languageCode) {
  return resolvedLanguage(languageCode) === 'en' ? 'en-US' : 'fr-FR';
}

// Cache Intl formatters per (locale, profile) to avoid re-instantiating on each 5s poll.
/** @type {Map<string, Intl.DateTimeFormat>} */
const CACHE_DT = new Map();
/** @type {Map<string, Intl.NumberFormat>} */
const CACHE_NF = new Map();

/** @param {string} key @param {Intl.DateTimeFormatOptions} opts @param {string|null|undefined} languageCode @returns {Intl.DateTimeFormat} */
function dt(key, opts, languageCode) {
  const loc = languageLocale(languageCode);
  const k = `${instanceTimeZone}|${loc}|${key}`;
  let f = CACHE_DT.get(k);
  if (!f) {
    f = new Intl.DateTimeFormat(loc, { timeZone: instanceTimeZone, ...opts });
    CACHE_DT.set(k, f);
  }
  return f;
}

/** @param {number} maxFrac @param {string|null|undefined} languageCode @returns {Intl.NumberFormat} */
function nf(maxFrac, languageCode) {
  const loc = languageLocale(languageCode);
  const k = `${loc}|${maxFrac}`;
  let f = CACHE_NF.get(k);
  if (!f) {
    f = new Intl.NumberFormat(loc, { maximumFractionDigits: maxFrac });
    CACHE_NF.set(k, f);
  }
  return f;
}

/** @type {Map<string, Intl.DateTimeFormat>} */
const CACHE_DAY_KEY = new Map();
/** @type {Map<string, Intl.DateTimeFormat>} */
const CACHE_PARTS = new Map();

/** @returns {Intl.DateTimeFormat} */
function fmtDayKey() {
  let f = CACHE_DAY_KEY.get(instanceTimeZone);
  if (!f) {
    f = new Intl.DateTimeFormat('fr-CA', {
      timeZone: instanceTimeZone, year: 'numeric', month: '2-digit', day: '2-digit',
    });
    CACHE_DAY_KEY.set(instanceTimeZone, f);
  }
  return f;
}

/** @returns {Intl.DateTimeFormat} */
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

/** @param {Date} d @returns {string} */
export function parisDayKey(d) {
  return fmtDayKey().format(d);
}

/** @param {Date} d @returns {ParisParts} */
export function parisParts(d) {
  /** @type {Record<string, string>} */
  const parts = {};
  for (const p of fmtParts().formatToParts(d)) parts[p.type] = p.value;
  return parts;
}

/** @param {string|null|undefined} name @param {InitialsOptions|null|undefined} [opts] @returns {string} */
export function initials(name, opts) {
  const stopWords = opts && opts.stopWords;
  const found = /** @type {string[]} */ (String(name || '').normalize('NFC').match(/[\p{L}\p{N}]+/gu) || []);
  const words = found
    .filter((w) => !stopWords || !stopWords.has(w.toLowerCase()));
  if (!words.length) return '?';
  const letters = words.length > 1
    ? [...words[0]][0] + [...words[1]][0]
    : [...words[0]].slice(0, 2).join('');
  return letters.toLocaleUpperCase('fr-FR');
}

/** @param {Date} d @param {string|null|undefined} [languageCode] @returns {string} */
export function formatHourMinute(d, languageCode) {
  return dt('hm', { hour: '2-digit', minute: '2-digit' }, languageCode).format(d);
}

/** @param {Date} d @param {string|null|undefined} [languageCode] @returns {string} */
export function formatHourMinuteSecond(d, languageCode) {
  return dt('hms', { hour: '2-digit', minute: '2-digit', second: '2-digit' }, languageCode).format(d);
}

/** @param {Date} d @param {string|null|undefined} [languageCode] @returns {string} */
export function formatDayMonth(d, languageCode) {
  return dt('dm', { day: '2-digit', month: '2-digit' }, languageCode).format(d);
}

/** @param {Date} d @param {string|null|undefined} [languageCode] @returns {string} */
export function formatDateTime(d, languageCode) {
  return `${formatDayMonth(d, languageCode)} ${formatHourMinute(d, languageCode)}`;
}

/** @param {Date} d @param {string|null|undefined} [languageCode] @returns {string} */
export function formatWeekday(d, languageCode) {
  return dt('jsem', { weekday: 'long', day: '2-digit', month: '2-digit' }, languageCode).format(d);
}

/** @param {Date} d @param {string|null|undefined} [languageCode] @returns {string} */
export function formatShortDay(d, languageCode) {
  return dt('jcourt', { weekday: 'short', day: '2-digit', month: '2-digit' }, languageCode).format(d);
}

/** @param {Date} d @param {string|null|undefined} [languageCode] @returns {string} */
export function formatShortDayTime(d, languageCode) {
  return dt('jhcourt', { weekday: 'short', hour: '2-digit', minute: '2-digit' }, languageCode).format(d);
}

/** @param {Date} d @param {string|null|undefined} [languageCode] @returns {string} */
export function formatShortDayDateTime(d, languageCode) {
  return dt('jhdcourt', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }, languageCode).format(d);
}

/** @param {Date} d @param {string|null|undefined} [languageCode] @returns {string} */
export function formatShortDateTime(d, languageCode) {
  return dt('dch', { dateStyle: 'short', timeStyle: 'short' }, languageCode).format(d);
}

/** @param {number} n @param {number} [maxFrac] @param {string|null|undefined} [languageCode] @returns {string} */
function formatNumber(n, maxFrac = 0, languageCode) {
  return nf(maxFrac, languageCode).format(Number(n || 0));
}

/** @param {string} x @returns {string} */
export function decimalMark(x) {
  return resolvedLanguage() === 'en' ? String(x) : String(x).replace('.', ',');
}

/** @param {number} n @param {string|null|undefined} [languageCode] @returns {string} */
export function formatInteger(n, languageCode) {
  return formatNumber(Math.round(Number(n || 0)), 0, languageCode);
}

/** @param {number} n @param {number} [maxFrac] @param {string|null|undefined} [languageCode] @returns {string} */
export function formatDecimal(n, maxFrac = 1, languageCode) {
  return formatNumber(Number(n || 0), maxFrac, languageCode);
}

/** @param {number} n @param {number} [maxFrac] @param {string|null|undefined} [languageCode] @returns {string} */
export function formatPercent(n, maxFrac = 1, languageCode) {
  const num = formatDecimal(n, maxFrac, languageCode);
  return resolvedLanguage(languageCode) === 'en' ? `${num}%` : `${num} %`;
}

/** @param {number} part @param {string|null|undefined} [languageCode] @returns {string} */
export function formatShare(part, languageCode) {
  const en = resolvedLanguage(languageCode) === 'en';
  if (!(part > 0)) return en ? '0%' : '0 %';
  if (part < 0.01) return en ? '< 1%' : '< 1 %';
  return formatPercent(Math.round(part * 100), 0, languageCode);
}

/** @param {number} n @param {string|null|undefined} [languageCode] @returns {string} */
export function formatSize(n, languageCode) {
  const en = resolvedLanguage(languageCode) === 'en';
  if (n < 1024) return `${n} ${en ? 'B' : 'o'}`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} ${en ? 'KB' : 'Ko'}`;
  const mo = Math.round(n / (1024 * 1024) * 10) / 10;
  return en ? `${mo} MB` : `${String(mo).replace('.', ',')} Mo`;
}

/** @param {number|null|undefined} n @param {string|null|undefined} [languageCode] @returns {string} */
export function formatUsage(n, languageCode) {
  if (n == null || !Number.isFinite(n)) return '—';
  const v = Math.max(0, Math.round(n));
  if (v < 1000) return String(v);
  if (v < 1e6) return `${Math.round(v / 1000)} k`;
  if (v < 1e9) return `${Math.round(v / 1e6)} M`;
  const en = resolvedLanguage(languageCode) === 'en';
  if (en) return `${(v / 1e9).toFixed(2).replace(/\.00$/, '')} B`;
  return `${(v / 1e9).toFixed(2).replace('.', ',').replace(/,00$/, '')} Md`;
}

/** @param {number} n @param {string|null|undefined} [languageCode] @returns {string} */
export function formatTokensShort(n, languageCode) {
  if (n >= 1e6) return `${formatDecimal(n / 1e6, 1, languageCode)} M`;
  if (n >= 1e3) return `${Math.round(n / 1e3)} k`;
  return String(n);
}

/** @param {number|null|undefined} v @param {string|null|undefined} [languageCode] @returns {string} */
export function formatUsd(v, languageCode) {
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
