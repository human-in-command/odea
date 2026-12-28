import { instanceParts } from '../core/formats-pure.ts';
import { MIN_MS, sinceWindow } from './network-strip-pure.ts';

export type HeatWindow = { bucket_min: number, buckets: number, since?: string|null };
export type RecentSeries = { since?: number|string, bucket_min: number, series: number[] };

// Over 3h uses 5 min buckets; coarser windows weight recent messages so heat stays comparable.
export const FINE_HEAT_MIN = 5;

export function instanceDayStart(ms: number): number {
  const p = instanceParts(new Date(ms));
  const h = Number(p.hour), m = Number(p.minute), s = Number(p.second);
  return ms - (((h * 60) + m) * 60 + s) * 1000 - (ms % 1000);
}

function sliceBounds(w: HeatWindow, i: number, sinceMilliseconds: number, nowMs: number): [number, number] {
  const b = w.bucket_min * MIN_MS;
  const start = w.bucket_min >= 1440
    ? instanceDayStart(nowMs) - (w.buckets - 1 - i) * 1440 * MIN_MS
    : sinceMilliseconds + i * b;
  return [start, Math.min(start + b, nowMs)];
}

const enMs = (x: number|string|null|undefined): number => (typeof x === 'number' ? x
  : Date.parse(String(x || '').replace(/(\.\d{3})\d+/, '$1')));

export function liveHeat(series: number[]|null|undefined, w: HeatWindow|null|undefined, nowMs: number, tauMin: number,
  { recents: recentOnes = 0, recentsMin: recentMin = 10, lastMs = null, instants: moments = null, recente: recentOne = null }: { recents?: number, recentsMin?: number, lastMs?: number|null, instants?: number[]|null, recente?: RecentSeries|null } = {}): number {
  if (!series || !w || !w.bucket_min) return 0;
  // Recompute window start from grid; partial last slice clamps negative midpoint age to 0.
  const since = sinceWindow(w, nowMs);
  if (!Number.isFinite(since) || !Number.isFinite(nowMs)) return 0;
  const age = (t: number) => Math.max(0, (nowMs - t) / MIN_MS);
    const inMiddle: (s: number[], start: number, stepMin: number) => number = (s, start, stepMin) => {
    let x = 0;
    s.forEach((n, i) => { if (n) x += n * Math.exp(-age(start + (i + 0.5) * stepMin * MIN_MS) / tauMin); });
    return x;
  };
  if (w.bucket_min <= FINE_HEAT_MIN) return 1 - Math.exp(-inMiddle(series, since, w.bucket_min) / 2.5);
  const total = series.reduce((a, v) => a + (v || 0), 0);
  const rSince = recentOne && Array.isArray(recentOne.series) && recentOne.bucket_min > 0
    ? enMs(recentOne.since) : NaN;
  if (Number.isFinite(rSince)) {
    const recent = (recentOne as RecentSeries);
    const n = recent.series.reduce((a, v) => a + (v || 0), 0);
    const sum = inMiddle(recent.series, rSince, recent.bucket_min)
      + periodLeft(series, w, since, nowMs, Math.min(n, total), rSince, age, tauMin);
    return 1 - Math.exp(-sum / 2.5);
  }
  let sum = 0;
    const knownList: number[] = (moments && moments.length ? moments : [(lastMs as number)])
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

function periodLeft(series: number[], w: HeatWindow, since: number, nowMs: number, alreadyCounted: number, bound: number, age: (t: number) => number, tauMin: number): number {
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
