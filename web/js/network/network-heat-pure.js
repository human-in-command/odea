// @ts-check

import { instanceParts } from '../core/formats-pure.ts';
import { MIN_MS, sinceWindow } from './network-strip-pure.js';

/**
 * @typedef {{ bucket_min: number, buckets: number, since?: string|null }} HeatWindow
 */
/**
 * @typedef {{ since?: number|string, bucket_min: number, series: number[] }} RecentSeries
 */

// Over 3h uses 5 min buckets; coarser windows weight recent messages so heat stays comparable.
export const FINE_HEAT_MIN = 5;

/**
 * @param {number} ms
 * @returns {number}
 */
export function instanceDayStart(ms) {
  const p = instanceParts(new Date(ms));
  const h = Number(p.hour), m = Number(p.minute), s = Number(p.second);
  return ms - (((h * 60) + m) * 60 + s) * 1000 - (ms % 1000);
}

/**
 * @param {HeatWindow} w
 * @param {number} i
 * @param {number} sinceMilliseconds
 * @param {number} nowMs
 * @returns {[number, number]}
 */
function sliceBounds(w, i, sinceMilliseconds, nowMs) {
  const b = w.bucket_min * MIN_MS;
  const start = w.bucket_min >= 1440
    ? instanceDayStart(nowMs) - (w.buckets - 1 - i) * 1440 * MIN_MS
    : sinceMilliseconds + i * b;
  return [start, Math.min(start + b, nowMs)];
}

/**
 * @param {number|string|null|undefined} x
 * @returns {number}
 */
const enMs = (x) => (typeof x === 'number' ? x
  : Date.parse(String(x || '').replace(/(\.\d{3})\d+/, '$1')));

/**
 * @param {number[]|null|undefined} series
 * @param {HeatWindow|null|undefined} w
 * @param {number} nowMs
 * @param {number} tauMin
 * @param {{ recents?: number, recentsMin?: number, lastMs?: number|null, instants?: number[]|null, recente?: RecentSeries|null }} [options]
 * @returns {number}
 */
export function liveHeat(series, w, nowMs, tauMin,
  { recents: recentOnes = 0, recentsMin: recentMin = 10, lastMs = null, instants: moments = null, recente: recentOne = null } = {}) {
  if (!series || !w || !w.bucket_min) return 0;
  // Recompute window start from grid; partial last slice clamps negative midpoint age to 0.
  const since = sinceWindow(w, nowMs);
  if (!Number.isFinite(since) || !Number.isFinite(nowMs)) return 0;
  const age = (/** @type {number} */ t) => Math.max(0, (nowMs - t) / MIN_MS);
  /** @type {(s: number[], start: number, stepMin: number) => number} */
  const inMiddle = (s, start, stepMin) => {
    let x = 0;
    s.forEach((n, i) => { if (n) x += n * Math.exp(-age(start + (i + 0.5) * stepMin * MIN_MS) / tauMin); });
    return x;
  };
  if (w.bucket_min <= FINE_HEAT_MIN) return 1 - Math.exp(-inMiddle(series, since, w.bucket_min) / 2.5);
  const total = series.reduce((a, v) => a + (v || 0), 0);
  const rSince = recentOne && Array.isArray(recentOne.series) && recentOne.bucket_min > 0
    ? enMs(recentOne.since) : NaN;
  if (Number.isFinite(rSince)) {
    const recent = /** @type {RecentSeries} */ (recentOne);
    const n = recent.series.reduce((a, v) => a + (v || 0), 0);
    const sum = inMiddle(recent.series, rSince, recent.bucket_min)
      + periodLeft(series, w, since, nowMs, Math.min(n, total), rSince, age, tauMin);
    return 1 - Math.exp(-sum / 2.5);
  }
  let sum = 0;
  /** @type {number[]} */
  const knownList = (moments && moments.length ? moments : [/** @type {number} */ (lastMs)])
    .filter((t) => Number.isFinite(t) && t <= nowMs && t >= since)
    .sort((a, b) => b - a).slice(0, total);
  const recentCount = Math.min(Math.max(0, Math.floor(recentOnes) || 0), total);
  for (const t of knownList) sum += Math.exp(-age(t) / tauMin);
  // Attribute undated recent messages to midpoint before the oldest dated one.
  const undated = Math.max(0, recentCount - knownList.length);
  const oldest = knownList.length ? knownList[knownList.length - 1] : nowMs;
  if (undated) sum += undated * Math.exp(-age((nowMs - recentMin * MIN_MS + oldest) / 2) / tauMin);
  const bound = undated ? nowMs - recentMin * MIN_MS : oldest;
  sum += periodLeft(series, w, since, nowMs, knownList.length + undated, bound, age, tauMin);
  return 1 - Math.exp(-sum / 2.5);
}

/**
 * @param {number[]} series
 * @param {HeatWindow} w
 * @param {number} since
 * @param {number} nowMs
 * @param {number} alreadyCounted
 * @param {number} bound
 * @param {(t: number) => number} age
 * @param {number} tauMin
 * @returns {number}
 */
function periodLeft(series, w, since, nowMs, alreadyCounted, bound, age, tauMin) {
  let sum = 0;
  let remaining = alreadyCounted;
  for (let i = series.length - 1; i >= 0; i--) {
    let n = series[i] || 0;
    if (!n) continue;
    const k = Math.min(n, remaining);
    n -= k; remaining -= k;
    if (!n) continue;
    const [start, end] = sliceBounds(w, i, since, nowMs);
    const top = Math.max(start, Math.min(end, bound));
    sum += n * Math.exp(-age((start + top) / 2) / tauMin);
  }
  return sum;
}
