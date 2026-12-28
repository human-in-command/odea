
import { TOOLS as SHEETS } from '../core/tools.ts';
import {
  mainScope,
  normalizeScope,
  parseIsoTime,
} from './plan-metering-core-pure.ts';

export type SubscriptionAccount = import('./account-quota-pure.ts').SubscriptionAccount;
export type QuotaWindow = import('../../../tests/front/types/api.js').QuotaWindow;

export type Measurement = QuotaWindow & {tool_account_id: number, measured_at: string, utilization: number};

export type QuotaHistory = {measurements?: Measurement[]};

export type SeriesPoint = {t: number, v: number};

export {
  normalizeScope,
  scopeLabel,
  compareQuotaOrder,
  QUOTA_READ_CODES,
  QUOTA_ABSENT_CODES,
  isNoRecentRateLimit,
  normalizeQuotaReadCode,
  localizeCause,
  shortCause,
  accountCause,
  prevails,
  measureLast,
  groupByScope,
  isQuotaWindowReset,
  shownWindows,
  mainScope,
  blockState,
  isRequestQuota,
  quotaPercent,
  quotaRequestCount,
  quotaDisplay,
  levelTier,
  isShortWindowTension,
  windowLengthRank,
  runsOf,
  stackedScopeCurves,
  scopeCurveModels,
} from './plan-metering-core-pure.ts';

export {
  PLANS_FOLDED_KEY,
  PLANS_GROUP_FOLDED_KEY,
  BILLING_TIER_ORDER,
  ribbonDisplayName,
  readPlansFolded,
  writePlansFolded,
  readFoldedGroups,
  writeFoldedGroups,
  compactTokens,
  retryCountdown,
  accountLiveUsage,
  ribbonGroupSummary,
  weeklyTokenTotal,
  providerBillingTier,
  ribbonTierLabel,
  isBackupProvider,
  isManualOnlyProvider,
  isSuspendedProvider,
  ribbonAccounts,
  ribbonKeepsAccount,
  bareLocalEntry,
  bareUnmeasuredEntry,
} from './plan-metering-ribbon-pure.ts';
export {
  dayCurveHeading,
  dailyRequestSeries,
  partitionProviderQuotas,
  longestQuota,
  orderProvidersByImportance,
} from './ribbon-quota-pure.ts';

export {
  isUnmeasuredConnected,
  providerHasMeter,
  subscriptionAvailable,
} from './subscription-availability-pure.ts';

// 2 days + margin: 24h delta compares last 24h against previous 24h (-48h reference).
export const SINCE_HIST_MIN = 24 * 60;
export const REQUEST_HIST_MIN = 2 * SINCE_HIST_MIN + 60;

const TREND_ORDER = ['5h', 'week', 'cycle'];

export function shortWindow(cs: SubscriptionAccount[], now: number|null, scope: string|null = null): string|null {
  const accounts = (cs as import('../../../tests/front/types/api.js').QuotaAccount[]);
  const target = scope == null ? mainScope(accounts, now) : normalizeScope(scope);
  const measured = new Set();
  const fresh = new Set();
  const collect = (filterScope: boolean) => {
    for (const c of cs) for (const q of c.quotas || []) {
      if (filterScope && normalizeScope(q.scope) !== target) continue;
      measured.add(q.window);
      if (now == null || !q.outdated) fresh.add(q.window);
    }
  };
  collect(true);
  if (!measured.size) collect(false);
  return TREND_ORDER.find((f) => fresh.has(f))
    || TREND_ORDER.find((f) => measured.has(f)) || null;
}

export function windowSerie(account: SubscriptionAccount|null|undefined, hist: QuotaHistory|null|undefined, window: string|null|undefined, now: number, sinceMin: number = SINCE_HIST_MIN, scope: string|null = null): SeriesPoint[] {
  if (!account || !hist || !window) return [];
  const cut = now - sinceMin * 60 * 1000;
  const wantScope = scope == null ? null : normalizeScope(scope);
  const seriesEntry: SeriesPoint[] = [];
  for (const m of hist.measurements || []) {
    const t = parseIsoTime(m.measured_at);
    if (m.tool_account_id !== account.id || m.window !== window || t == null || t < cut) continue;
    if (m.utilization == null) continue;
    if (wantScope !== null && normalizeScope(m.scope) !== wantScope) continue;
    const last = seriesEntry[seriesEntry.length - 1];
    if (last && last.t === t) last.v = Math.max(last.v, m.utilization);
    else seriesEntry.push({ t, v: m.utilization });
  }
  return seriesEntry;
}

function betweenUsage(seriesEntry: SeriesPoint[], of: number, a: number): number {
  let s = 0;
  for (let k = of + 1; k <= a; k++) {
    const dv = seriesEntry[k].v - seriesEntry[k - 1].v;
    if (dv >= 0) s += dv;
    else if (seriesEntry[k - 1].v - seriesEntry[k].v > 1 && seriesEntry[k].v < seriesEntry[k - 1].v * 0.5)
      s += Math.max(0, seriesEntry[k].v);
  }
  return s;
}

/** Null without a reading inside the period and near its start: nothing invented. */
export function windowBurn(seriesEntry: SeriesPoint[], now: number, min: number): number|null {
  const start = now - min * 60e3;
  let i = -1;
  while (i + 1 < seriesEntry.length && seriesEntry[i + 1].t <= start) i++;
  if (i < 0 || i === seriesEntry.length - 1 || start - seriesEntry[i].t > min * 30e3) return null;
  return betweenUsage(seriesEntry, i, seriesEntry.length - 1);
}

export const WEEK_MIN = 7 * 24 * 60;
export const SLICES_WEEK = 168;
export const DAYS_WEEK = 7;
export const AGG_WEEK = 4;

export function weekMarkers(nbSlices: number = SLICES_WEEK) {
  const strip24h = nbSlices > 24 ? { x: nbSlices - 24, largeur: 24 } : null;
  const checkedList = [];
  for (let j = 0; j * 24 <= nbSlices; j++) {
    const x = nbSlices - j * 24;
    checkedList.push({ x, recent: j === 1, bord: j === 0 || x === 0 });
  }
  return { bande24h: strip24h, coches: checkedList };
}

export function tokensByProviderFromTotals(totals: {tools?: Array<{tool: string, points?: Array<[number, number]>}>}|null|undefined, n = SLICES_WEEK): Map<string, number[]> {

  const out: Map<string, number[]> = new Map();
  if (!totals || !Array.isArray(totals.tools) || !(n > 0)) return out;
  for (const entry of totals.tools) {
    const tool = entry && entry.tool;
    const f = typeof tool === 'string' && Object.hasOwn(SHEETS, tool) ? SHEETS[tool].provider : undefined;
    if (!f) continue;
    const seriesEntry: number[] = out.get(f) || new Array(n).fill(0);
    for (const point of entry.points || []) {
      if (!Array.isArray(point)) continue;
      const [i, tokens] = point;
      if (!Number.isInteger(i) || i < 0 || i >= n) continue;
      if (typeof tokens !== 'number' || !Number.isFinite(tokens)) continue;
      seriesEntry[i] += tokens;
    }
    out.set(f, seriesEntry);
  }
  return out;
}

export const BUCKETS_WEEK = SLICES_WEEK / AGG_WEEK;
const BUCKET_WEEK_MS = AGG_WEEK * 3600 * 1000;

export function weekCreditBurn(accountIds: number[]|null|undefined, hist: QuotaHistory|null|undefined, window: string|null|undefined, nowMs: number|null|undefined,
  { scope = null, buckets = BUCKETS_WEEK, bucketMs = BUCKET_WEEK_MS }: {scope?: string|null, buckets?: number, bucketMs?: number} = {}): Array<number|null>|null {
  if (!hist || !window || nowMs == null || !(buckets > 0)) return null;
  const ids: Set<number> = new Set(accountIds || []);
  const wantScope = scope == null ? null : normalizeScope(scope);
  const start = nowMs - buckets * bucketMs;
  const series: Map<string, SeriesPoint[]> = new Map();
  for (const m of hist.measurements || []) {
    if (!ids.has(m.tool_account_id) || m.window !== window) continue;
    const sc = normalizeScope(m.scope);
    if (wantScope !== null && sc !== wantScope) continue;
    const t = parseIsoTime(m.measured_at);
    const v = Number(m.utilization);
    if (t == null || m.utilization == null || !Number.isFinite(v)) continue;
    const key = `${m.tool_account_id}|${sc}`;
    const list = series.get(key) || [];
    list.push({ t, v });
    series.set(key, list);
  }
  const out = new Array(buckets).fill(null);
  let any = false;
  for (const list of series.values()) {
    list.sort((a, b) => a.t - b.t);
    const burn: Array<number|null> = new Array(buckets).fill(null);
    for (let k = 0; k < list.length; k++) {
      const i = Math.floor((list[k].t - start) / bucketMs);
      if (i < 0 || i >= buckets) continue;
      const rise = k > 0 ? Math.max(0, list[k].v - list[k - 1].v) : 0;
      burn[i] = (burn[i] || 0) + rise;
    }
    for (let i = 0; i < buckets; i++) {
      const b = burn[i];
      if (b == null) continue;
      any = true;
      const prev = out[i];
      out[i] = prev == null ? b : Math.max(prev, b);
    }
  }
  return any ? out : null;
}

export function creditCurveSummary(points: Array<number|null>|null|undefined): {total: number, peak: number}|null {
  if (!Array.isArray(points)) return null;
  let total = 0, peak = 0, seen = false;
  for (const v of points) {
    if (v == null || !Number.isFinite(v)) continue;
    seen = true;
    total += v;
    if (v > peak) peak = v;
  }
  return seen ? { total, peak } : null;
}

export function scopeCreditCurves(scopes: string[]|null|undefined, accountIds: number[]|null|undefined, hist: QuotaHistory|null|undefined, window: string|null|undefined, nowMs: number|null|undefined,
  { buckets = BUCKETS_WEEK, bucketMs = BUCKET_WEEK_MS }: {buckets?: number, bucketMs?: number} = {}) {
  const wanted: string[] = [...new Set((scopes || []).map((s) => normalizeScope(s)))].filter((s) => s != null);
  if (wanted.length < 2) return null;
  const out = [];
  for (const scope of wanted) {
    const points = weekCreditBurn(accountIds, hist, window, nowMs, { scope, buckets, bucketMs });
    const summary = points && creditCurveSummary(points);
    if (!summary) continue;
    out.push({ scope, points, total: summary.total, peak: summary.peak });
  }
  return out.length >= 2 ? out : null;
}
