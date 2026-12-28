// @ts-check

import { tp } from '../i18n/i18n-pure.ts';
import { instanceDayKey } from '../core/formats-pure.ts';

/** @typedef {{series?: number[]|null}} Series */
/** @typedef {Series & {sessions?: Series[]|null, humans?: Series[]|null}} StripThread */
/** @typedef {{since?: string|null, bucket_min: number, buckets: number}} StripWindow */
/**
 * @typedef {{step_min: number,
 *   sessions?: {slices?: {output?: number, start: string}[]|null}[]|null}} TokensHistory
 */

/**
 * @param {StripThread[]|null|undefined} threadList
 */
export function replayByStroke(threadList) {
  return (threadList || []).some((t) => (t.sessions || []).some((p) => Array.isArray(p.series))
    || (t.humans || []).some((p) => Array.isArray(p.series)));
}

/**
 * @param {StripThread[]|null|undefined} threadList @param {number} buckets
 */
export function histogram(threadList, buckets) {
  const out = new Array(Math.max(0, buckets | 0)).fill(0);
  for (const t of threadList || []) {
    (t.series || []).forEach((/** @type {number} */ n, /** @type {number} */ i) => { if (i < out.length) out[i] += n || 0; });
  }
  return out;
}

/**
 * @param {number[]|null|undefined} series @param {number} cut
 */
export function volumeUpTo(series, cut) {
  let n = 0;
  for (let i = 0; i <= Math.min(cut, (series || []).length - 1); i++) n += series?.[i] || 0;
  return n;
}

/**
 * @param {number} n @param {number} max
 */
export function barLevel(n, max) {
  if (!n || !max) return 0;
  const v = n / max;
  return v > 0.75 ? 3 : v > 0.45 ? 2 : 1;
}

/**
 * @param {number|null|undefined} cut @param {number} buckets
 */
export function cutBound(cut, buckets) {
  if (cut === null || cut === undefined || !Number.isFinite(cut) || buckets < 1) return null;
  const c = Math.max(0, Math.min(buckets - 1, Math.round(cut)));
  return c >= buckets - 1 ? null : c;
}

/**
 * @param {number} x @param {number} buckets
 */
export function cutOfPoint(x, buckets) {
  if (buckets < 1 || !Number.isFinite(x)) return 0;
  return Math.max(0, Math.min(buckets - 1, Math.floor(Math.max(0, Math.min(1, x)) * buckets)));
}

/**
 * @param {number} sinceMilliseconds @param {number} bucketMin @param {number} i
 */
export function sliceStart(sinceMilliseconds, bucketMin, i) {
  return sinceMilliseconds + i * bucketMin * 60000;
}

/**
 * @param {StripWindow|null|undefined} w @param {number} nowStampMs
 */
export function sinceWindow(w, nowStampMs) {
  // Trim microseconds to 3 fraction digits for browsers with strict Date.parse.
  const d = w && w.since ? Date.parse(String(w.since).replace(/(\.\d{3})\d+/, '$1')) : NaN;
  if (Number.isFinite(d)) return d;
  if (!w || !(w.bucket_min > 0) || !(w.buckets > 0)) return NaN;
  const pas = w.bucket_min * 60000;
  return Math.floor(nowStampMs / pas) * pas - (w.buckets - 1) * pas;
}

export const RECENT_SLICES = 24;
export const RECENT_BUCKET_MIN = 5;

/** Recent grid. @param {number} nowStampMs */
export function sinceRecent(nowStampMs) {
  const pas = RECENT_BUCKET_MIN * 60000;
  return Math.floor(nowStampMs / pas) * pas - (RECENT_SLICES - 1) * pas;
}

export const HISTORY_MAX_MIN = 7 * 24 * 60;
export const HISTORY_STEP_MAX = 60;

/** History step. @param {number} bucketMin */
export function historyStep(bucketMin) {
  const b = Math.max(1, bucketMin | 0);
  for (let p = Math.min(HISTORY_STEP_MAX, b); p > 1; p--) if (b % p === 0) return p;
  return 1;
}

export const moment = (/** @type {string|null|undefined} */ iso) => Date.parse(String(iso || '').replace(/(\.\d{3})\d+/, '$1')) || 0;

export const MIN_MS = 60000;

/**
 * @param {StripWindow|null|undefined} w @param {number} nowMs
 */
export function queryTokens(w, nowMs) {
  if (!w || !(w.buckets > 0) || !(w.bucket_min > 0)) return null;
  const since = sinceWindow(w, nowMs);
  if (!Number.isFinite(since) || !Number.isFinite(nowMs)) return null;
  const periodMinutes = w.bucket_min >= 1440
    ? Math.ceil((nowMs - since) / 60000)
    : w.buckets * w.bucket_min;
  return {
    since: Math.max(1, Math.min(HISTORY_MAX_MIN, periodMinutes)),
    step: w.bucket_min >= 1440 ? HISTORY_STEP_MAX : historyStep(w.bucket_min),
    tronquee: periodMinutes > HISTORY_MAX_MIN,
  };
}

/** Paris day. @param {number} ms */
export function instanceDay(ms) {
  const [a, m, j] = instanceDayKey(new Date(ms)).split('-').map(Number);
  return Math.round(Date.UTC(a, m - 1, j) / 86400000);
}

/**
 * Bucket by slice midpoint because history and overview reads have slightly different clocks.
 * @param {TokensHistory|null|undefined} hist @param {StripWindow|null|undefined} w
 * @param {number} nowMs
 */
export function tokensBySlice(hist, w, nowMs) {
  const n = Math.max(0, ((w && w.buckets) || 0) | 0);
  const out = new Array(n).fill(0);
  const since = w ? sinceWindow(w, nowMs) : NaN;
  if (!w || !n || !hist || !Number.isFinite(since)) return out;
  const halfStep = Math.max(1, hist.step_min | 0) * 30000;
  const dailyMode = w.bucket_min >= 1440;
  const day0 = dailyMode ? instanceDay(since) : 0;
  for (const s of hist.sessions || []) {
    for (const t of s.slices || []) {
      const v = t.output || 0;
      const start = Date.parse(t.start);
      if (!v || !Number.isFinite(start)) continue;
      const middle = start + halfStep;
      const i = dailyMode ? instanceDay(middle) - day0
        : Math.floor((middle - since) / (w.bucket_min * 60000));
      if (i < 0) continue;
      out[Math.min(n - 1, i)] += v;
    }
  }
  return out;
}

/**
 * @param {string|null|undefined} total @param {boolean} [truncated]
 */
export function tokensTitle(total, truncated) {
  if (!total) return '';
  return tp(truncated ? 'net.tokens_tip_trunc' : 'net.tokens_tip', { total });
}

export function readingStep(/** @type {number} */ buckets) {
  return Math.max(120, Math.min(350, Math.round(6000 / Math.max(1, buckets))));
}

// Floor tau at bucket_min so threads do not appear dead between 4 h slices.
export function replayTau(/** @type {number} */ bucketMin, /** @type {number} */ tauMin) {
  return Math.max(tauMin, bucketMin);
}

/**
 * @param {number[]|null|undefined} series @param {number|null|undefined} cut
 * @param {number} bucketMin @param {number} tauMin
 */
export function heatAt(series, cut, bucketMin, tauMin) {
  if (!series || cut === null || cut === undefined) return 0;
  const tau = replayTau(bucketMin, tauMin);
  let sum = 0;
  for (let i = 0; i <= Math.min(cut, series.length - 1); i++) {
    if (series[i]) sum += series[i] * Math.exp(-((cut - i) * bucketMin) / tau);
  }
  return 1 - Math.exp(-sum / 2.5);
}

/**
 * @param {number} windowHours
 * @param {string} mode
 * @returns {string}
 */
export function tokensCacheKey(windowHours, mode) {
  return `${windowHours}|${mode}`;
}

/**
 * @template {{ key: string }} T
 * @param {T | null | undefined} cached
 * @param {string} key
 * @returns {T | null}
 */
export function matchingTokensRead(cached, key) {
  return cached && cached.key === key ? cached : null;
}
