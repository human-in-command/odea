import { tp } from '../i18n/i18n-pure.ts';
import { instanceDayKey } from '../core/formats-pure.ts';


export type Series = { series?: number[] | null };
export type StripThread = Series & { sessions?: Series[] | null; humans?: Series[] | null };
export type StripWindow = { since?: string | null; bucket_min: number; buckets: number };
export type TokensHistory = { step_min: number; sessions?: { slices?: { output?: number; start: string }[] | null }[] | null };

export function replayByStroke(threadList: StripThread[]|null|undefined) {
  return (threadList || []).some((t) => (t.sessions || []).some((p) => Array.isArray(p.series))
    || (t.humans || []).some((p) => Array.isArray(p.series)));
}

export function histogram(threadList: StripThread[]|null|undefined, buckets: number) {
  const out = new Array(Math.max(0, buckets | 0)).fill(0);
  for (const t of threadList || []) {
    (t.series || []).forEach((n: number, i: number) => { if (i < out.length) out[i] += n || 0; });
  }
  return out;
}

export function volumeUpTo(series: number[]|null|undefined, cut: number) {
  let n = 0;
  for (let i = 0; i <= Math.min(cut, (series || []).length - 1); i++) n += series?.[i] || 0;
  return n;
}

export function barLevel(n: number, max: number) {
  if (!n || !max) return 0;
  const v = n / max;
  return v > 0.75 ? 3 : v > 0.45 ? 2 : 1;
}

export function cutBound(cut: number|null|undefined, buckets: number) {
  if (cut === null || cut === undefined || !Number.isFinite(cut) || buckets < 1) return null;
  const c = Math.max(0, Math.min(buckets - 1, Math.round(cut)));
  return c >= buckets - 1 ? null : c;
}

export function cutOfPoint(x: number, buckets: number) {
  if (buckets < 1 || !Number.isFinite(x)) return 0;
  return Math.max(0, Math.min(buckets - 1, Math.floor(Math.max(0, Math.min(1, x)) * buckets)));
}

export function sliceStart(sinceMilliseconds: number, bucketMin: number, i: number) {
  return sinceMilliseconds + i * bucketMin * 60000;
}

export function sinceWindow(w: StripWindow|null|undefined, nowStampMs: number) {
  // Trim microseconds to 3 fraction digits for browsers with strict Date.parse.
  const d = w && w.since ? Date.parse(String(w.since).replace(/(\.\d{3})\d+/, '$1')) : NaN;
  if (Number.isFinite(d)) return d;
  if (!w || !(w.bucket_min > 0) || !(w.buckets > 0)) return NaN;
  const pas = w.bucket_min * 60000;
  return Math.floor(nowStampMs / pas) * pas - (w.buckets - 1) * pas;
}

export const RECENT_SLICES = 24;
export const RECENT_BUCKET_MIN = 5;

export function sinceRecent(nowStampMs: number) {
  const pas = RECENT_BUCKET_MIN * 60000;
  return Math.floor(nowStampMs / pas) * pas - (RECENT_SLICES - 1) * pas;
}

export const HISTORY_MAX_MIN = 7 * 24 * 60;
export const HISTORY_STEP_MAX = 60;

export function historyStep(bucketMin: number) {
  const b = Math.max(1, bucketMin | 0);
  for (let p = Math.min(HISTORY_STEP_MAX, b); p > 1; p--) if (b % p === 0) return p;
  return 1;
}

export const moment = (iso: string|null|undefined) => Date.parse(String(iso || '').replace(/(\.\d{3})\d+/, '$1')) || 0;

export const MIN_MS = 60000;

export function queryTokens(w: StripWindow|null|undefined, nowMs: number) {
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

export function instanceDay(ms: number) {
  const [a, m, j] = instanceDayKey(new Date(ms)).split('-').map(Number);
  return Math.round(Date.UTC(a, m - 1, j) / 86400000);
}

export function tokensBySlice(hist: TokensHistory|null|undefined, w: StripWindow|null|undefined, nowMs: number) {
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

export function tokensTitle(total: string|null|undefined, truncated?: boolean) {
  if (!total) return '';
  return tp(truncated ? 'net.tokens_tip_trunc' : 'net.tokens_tip', { total });
}

export function readingStep(buckets: number) {
  return Math.max(120, Math.min(350, Math.round(6000 / Math.max(1, buckets))));
}

// Floor tau at bucket_min so threads do not appear dead between 4 h slices.
export function replayTau(bucketMin: number, tauMin: number) {
  return Math.max(tauMin, bucketMin);
}

export function heatAt(series: number[]|null|undefined, cut: number|null|undefined, bucketMin: number, tauMin: number) {
  if (!series || cut === null || cut === undefined) return 0;
  const tau = replayTau(bucketMin, tauMin);
  let sum = 0;
  for (let i = 0; i <= Math.min(cut, series.length - 1); i++) {
    if (series[i]) sum += series[i] * Math.exp(-((cut - i) * bucketMin) / tau);
  }
  return 1 - Math.exp(-sum / 2.5);
}

export function tokensCacheKey(windowHours: number, mode: string): string {
  return `${windowHours}|${mode}`;
}

export function matchingTokensRead<T extends { key: string }>(cached: T | null | undefined, key: string): T | null {
  return cached && cached.key === key ? cached : null;
}
