
import { TOOLS as SHEETS } from '../core/tools.js';
import {
  mainScope,
  normalizeScope,
  parseIsoTime,
  STALE_S,
} from './plan-metering-core-pure.js';

/** @typedef {import('./account-quota-pure.js').SubscriptionAccount} SubscriptionAccount */
/** @typedef {import('../../../tests/front/types/api.js').QuotaWindow} QuotaWindow */

/**
 * @typedef {QuotaWindow & {tool_account_id: number, measured_at: string, utilization: number}} Measurement
 */

/**
 * @typedef {{measurements?: Measurement[]}} QuotaHistory
 */

/**
 * @typedef {{t: number, v: number}} SeriesPoint
 */

export {
  STALE_S,
  SCOPE_ORDER,
  DEFAULT_DAILY_REQUEST_LIMIT,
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
  LEVEL_THRESHOLDS,
  quotaTier,
  levelTier,
  isShortWindowTension,
  windowLengthRank,
  runsOf,
  stackedScopeCurves,
  scopeCurveModels,
} from './plan-metering-core-pure.js';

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
  bareSuspendedEntry,
  bareUnmeasuredEntry,
} from './plan-metering-ribbon-pure.js';
export {
  dayCurveHeading,
  dailyRequestSeries,
  partitionProviderQuotas,
  longestQuota,
  orderProvidersByImportance,
} from './ribbon-quota-pure.js';

export {
  isUnmeasuredConnected,
  providerHasMeter,
  subscriptionAvailable,
} from './subscription-availability-pure.js';

// 2 days + margin: 24h delta compares last 24h against previous 24h (-48h reference).
export const SINCE_HIST_MIN = 24 * 60;
export const REQUEST_HIST_MIN = 2 * SINCE_HIST_MIN + 60;

const TREND_ORDER = ['5h', 'week', 'cycle'];

/**
 * @param {SubscriptionAccount[]} cs
 * @param {number|null} now
 * @param {string|null} [scope]
 * @returns {string|null}
 */
export function shortWindow(cs, now, scope = null) {
  const accounts = /** @type {import('../../../tests/front/types/api.js').QuotaAccount[]} */ (cs);
  const target = scope == null ? mainScope(accounts, now) : normalizeScope(scope);
  const measured = new Set();
  const fresh = new Set();
  /** @param {boolean} filterScope */
  const collect = (filterScope) => {
    for (const c of cs) for (const q of c.quotas || []) {
      if (filterScope && normalizeScope(q.scope) !== target) continue;
      measured.add(q.window);
      const t = parseIsoTime(q.measured_at);
      if (now == null || (t != null && (now - t) / 1000 <= STALE_S)) fresh.add(q.window);
    }
  };
  collect(true);
  if (!measured.size) collect(false);
  return TREND_ORDER.find((f) => fresh.has(f))
    || TREND_ORDER.find((f) => measured.has(f)) || null;
}

/**
 * @param {SubscriptionAccount|null|undefined} account
 * @param {QuotaHistory|null|undefined} hist
 * @param {string|null|undefined} window
 * @param {number} now
 * @param {number} [sinceMin]
 * @param {string|null} [scope]
 * @returns {SeriesPoint[]}
 */
export function windowSerie(account, hist, window, now, sinceMin = SINCE_HIST_MIN, scope = null) {
  if (!account || !hist || !window) return [];
  const cut = now - sinceMin * 60 * 1000;
  const wantScope = scope == null ? null : normalizeScope(scope);
  /** @type {SeriesPoint[]} */
  const seriesEntry = [];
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

/**
 * @param {SeriesPoint[]} seriesEntry
 * @param {number} of
 * @param {number} a
 * @returns {number}
 */
function betweenUsage(seriesEntry, of, a) {
  let s = 0;
  for (let k = of + 1; k <= a; k++) {
    const dv = seriesEntry[k].v - seriesEntry[k - 1].v;
    if (dv >= 0) s += dv;
    else if (seriesEntry[k - 1].v - seriesEntry[k].v > 1 && seriesEntry[k].v < seriesEntry[k - 1].v * 0.5)
      s += Math.max(0, seriesEntry[k].v);
  }
  return s;
}

/**
 * Null without a reading inside the period and near its start: nothing invented.
 * @param {SeriesPoint[]} seriesEntry
 * @param {number} now
 * @param {number} min
 * @returns {number|null}
 */
export function windowBurn(seriesEntry, now, min) {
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

/**
 * @param {number} [nbSlices]
 */
export function weekMarkers(nbSlices = SLICES_WEEK) {
  const strip24h = nbSlices > 24 ? { x: nbSlices - 24, largeur: 24 } : null;
  const checkedList = [];
  for (let j = 0; j * 24 <= nbSlices; j++) {
    const x = nbSlices - j * 24;
    checkedList.push({ x, recent: j === 1, bord: j === 0 || x === 0 });
  }
  return { bande24h: strip24h, coches: checkedList };
}

/**
 * @param {{start?: string, step_min?: number, sessions?: Array.<{tool: string, slices?: Array.<{start: string, input?: number, output?: number}>}>}|null|undefined} hist
 * @param {number} [n]
 * @returns {Map<string, number[]>}
 */
export function tokensByProvider(hist, n = SLICES_WEEK) {
  /** @type {Map<string, number[]>} */
  const out = new Map();
  if (!hist || !Array.isArray(hist.sessions) || !(n > 0)) return out;
  const t0 = parseIsoTime(hist.start);
  const stepMs = (hist.step_min || 60) * 60 * 1000;
  if (t0 == null) return out;
  for (const s of hist.sessions) {
    const f = Object.hasOwn(SHEETS, s.tool) ? SHEETS[s.tool].provider : undefined;
    if (!f) continue;
    /** @type {number[]} */
    const seriesEntry = out.get(f) || new Array(n).fill(0);
    for (const t of s.slices || []) {
      const dt = parseIsoTime(t.start);
      if (dt == null) continue;
      const i = Math.floor((dt - t0) / stepMs);
      if (i >= 0 && i < n) seriesEntry[i] += (t.input || 0) + (t.output || 0);
    }
    out.set(f, seriesEntry);
  }
  return out;
}

export const BUCKETS_WEEK = SLICES_WEEK / AGG_WEEK;
const BUCKET_WEEK_MS = AGG_WEEK * 3600 * 1000;

/**
 * @param {number[]|null|undefined} accountIds
 * @param {QuotaHistory|null|undefined} hist
 * @param {string|null|undefined} window
 * @param {number|null|undefined} nowMs
 * @param {{scope?: string|null, buckets?: number, bucketMs?: number}} [opts]
 * @returns {Array.<number|null>|null}
 */
export function weekCreditBurn(accountIds, hist, window, nowMs,
  { scope = null, buckets = BUCKETS_WEEK, bucketMs = BUCKET_WEEK_MS } = {}) {
  if (!hist || !window || nowMs == null || !(buckets > 0)) return null;
  /** @type {Set<number>} */
  const ids = new Set(accountIds || []);
  const wantScope = scope == null ? null : normalizeScope(scope);
  const start = nowMs - buckets * bucketMs;
  /** @type {Map<string, SeriesPoint[]>} */
  const series = new Map();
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
    /** @type {Array.<number|null>} */
    const burn = new Array(buckets).fill(null);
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

/**
 * @param {Array.<number|null>|null|undefined} points
 * @returns {{total: number, peak: number}|null}
 */
export function creditCurveSummary(points) {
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

/**
 * @param {string[]|null|undefined} scopes
 * @param {number[]|null|undefined} accountIds
 * @param {QuotaHistory|null|undefined} hist
 * @param {string|null|undefined} window
 * @param {number|null|undefined} nowMs
 * @param {{buckets?: number, bucketMs?: number}} [opts]
 */
export function scopeCreditCurves(scopes, accountIds, hist, window, nowMs,
  { buckets = BUCKETS_WEEK, bucketMs = BUCKET_WEEK_MS } = {}) {
  /** @type {string[]} */
  const wanted = [...new Set((scopes || []).map((s) => normalizeScope(s)))].filter((s) => s != null);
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
