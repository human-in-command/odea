// @ts-check
// Quota selection, partition and order of the plans ribbon: the longest window, the
// primary/secondary split of a provider's quotas, the daily request curve, and the order of
// the provider entries. Split from plan-metering-ribbon-pure.js to keep each module under
// the size cap; plan-metering.js re-exports every name, so callers are unchanged.
import { tp } from '../i18n/i18n-pure.js';
import { formatDecimal, formatInteger, formatPercent } from '../core/formats-pure.js';
import { compactTokens } from './plan-metering-ribbon-pure.js';
import { DEFAULT_DAILY_REQUEST_LIMIT, normalizeScope, parseIsoTime, quotaOrderValue,
         quotaRequestCount, scopeRank, windowLengthRank } from './plan-metering-core-pure.js';
/** @typedef {import('../../../tests/front/types/api.js').QuotaWindow} QuotaWindow */
/** @typedef {import('./account-quota-pure.js').RibbonEntry} RibbonEntry */

/** Billing tier rank of the ribbon groups: local first, then free, then paid. */
/** @type {Record<string, number>} */
const BILLING_TIER_GROUP = { local: 0, free: 1, paid: 2 };

/**
 * Heading and aria label for a daily request progression curve: the percentage is the
 * main figure, with the raw request count kept as a discreet detail.
 */
/**
 * @param {{points: Array.<{used: number}>, limit: number}|null|undefined} series
 * @returns {{title: string, right: string, pct: number, pctText: string, count: string, aria: string}|null}
 */
export function dayCurveHeading(series) {
  if (!series || !Array.isArray(series.points) || !series.points.length || !(series.limit > 0)) return null;
  const last = series.points[series.points.length - 1];
  const pct = Math.round(Math.max(0, Math.min(100, (last.used / series.limit) * 100)) * 10) / 10;
  const pctText = formatPercent(pct, 1);
  const count = `${formatInteger(last.used)} / ${formatInteger(series.limit)}`;
  return {
    title: tp('forfaits.activity_today'),
    right: `${pctText} · ${count}`,
    pct,
    pctText,
    count,
    aria: tp('forfaits.day_curve_aria', {
      pct: pctText,
      used: formatInteger(last.used),
      limit: formatInteger(series.limit),
    }),
  };
}

/**
 * Today's used requests for a daily request-counted quota, from the quota history: the
 * readings of the UTC day in progress, oldest to newest, simultaneous ones merged by
 * keeping the highest use. Matches both `jour` (legacy) and `day` window names.
 */
/**
 * @param {number[]|null|undefined} accountIds
 * @param {{measurements?: Array.<QuotaWindow & {tool_account_id: number, measured_at: string}>}|null|undefined} hist
 * @param {number|null|undefined} nowMs
 * @param {number} [limit]
 * @returns {{points: Array.<{t: number, used: number}>, limit: number, start: number}|null}
 */
export function dailyRequestSeries(accountIds, hist, nowMs, limit = DEFAULT_DAILY_REQUEST_LIMIT) {
  if (!hist || nowMs == null || !(limit > 0)) return null;
  /** @type {Set<number>} */
  const ids = new Set(accountIds || []);
  const day = new Date(nowMs);
  const start = Date.UTC(day.getUTCFullYear(), day.getUTCMonth(), day.getUTCDate());
  /** @type {Map<number, number>} */
  const byTime = new Map();
  for (const m of hist.measurements || []) {
    if (!ids.has(m.tool_account_id) || (m.window !== 'jour' && m.window !== 'day')) continue;
    const req = quotaRequestCount(m, limit);
    if (!req) continue;
    const t = parseIsoTime(m.measured_at);
    if (t == null || t < start || t > nowMs) continue;
    const prev = byTime.get(t);
    if (prev == null || req.used > prev) byTime.set(t, req.used);
  }
  if (!byTime.size) return null;
  const points = [...byTime.entries()]
    .sort((a, b) => a[0] - b[0])
    .map(([t, used]) => ({ t, used }));
  return { points, limit, start };
}

/**
 * Picks the longest quota window of a provider for the collapsed ribbon (week or cycle,
 * never 5 h when a longer window exists). When multiple scopes share the longest window,
 * picks the most loaded scope (highest utilization first, tie-broken by earliest reset).
 */
/**
 * @param {QuotaWindow[]|null|undefined} shown
 * @returns {QuotaWindow|null}
 */
export function longestQuota(shown) {
  if (!Array.isArray(shown) || !shown.length) return null;
  const pctQuotas = shown.filter((q) => q && q.unit !== 'amount');
  const pool = pctQuotas.length ? pctQuotas : shown;
  const maxRank = Math.max(...pool.map((q) => windowLengthRank(q.window)));
  const longest = pool.filter((q) => windowLengthRank(q.window) === maxRank);
  /** @type {QuotaWindow|null} */
  let best = null;
  for (const q of longest) {
    if (!best) {
      best = q;
      continue;
    }
    const bu = quotaOrderValue(best);
    const qu = quotaOrderValue(q);
    if (qu !== bu) {
      if (qu > bu) best = q;
      continue;
    }
    const bt = parseIsoTime(best.resets_at) ?? Infinity;
    const qt = parseIsoTime(q.resets_at) ?? Infinity;
    if (qt < bt) best = q;
  }
  return best;
}

/**
 * Partitions a provider's scope-grouped quotas into `primaryScope`, `primaryGroup`,
 * `longWindow`, `shortWindow`, and `secondaryPools`.
 */
/**
 * @param {Array.<{scope?: string|null, quotas?: QuotaWindow[]}>|null|undefined} groups
 * @param {string|null} [primaryScope]
 * @returns {{primaryScope: string, primaryGroup: {scope: string, quotas: QuotaWindow[]}|null, longWindow: QuotaWindow|null, shortWindow: QuotaWindow|null, secondaryPools: Array<{scope: string, quotas: QuotaWindow[]}>}}
 */
export function partitionProviderQuotas(groups, primaryScope = null) {
  if (!Array.isArray(groups) || !groups.length) {
    return {
      primaryScope: '',
      primaryGroup: null,
      longWindow: null,
      shortWindow: null,
      secondaryPools: [],
    };
  }
  const normalized = groups.flatMap((g) => (g && Array.isArray(g.quotas) && g.quotas.length > 0
    ? [{ scope: normalizeScope(g.scope), quotas: g.quotas }] : []));
  if (!normalized.length) {
    return {
      primaryScope: '',
      primaryGroup: null,
      longWindow: null,
      shortWindow: null,
      secondaryPools: [],
    };
  }
  const ordered = [...normalized].sort((a, b) => {
    const r = scopeRank(a.scope) - scopeRank(b.scope);
    return r !== 0 ? r : a.scope.localeCompare(b.scope);
  });

  let primaryGroup = null;
  if (primaryScope != null) {
    const wanted = normalizeScope(primaryScope);
    primaryGroup = ordered.find((g) => g.scope === wanted) || null;
  }
  if (!primaryGroup) {
    primaryGroup = ordered[0];
  }

  const primaryQuotas = primaryGroup.quotas || [];
  const longWin = longestQuota(primaryQuotas) || primaryQuotas[0] || null;
  const fiveHour = primaryQuotas.find((q) => q && String(q.window || '').trim().toLowerCase() === '5h') || null;
  const shortWin = fiveHour && longWin && fiveHour !== longWin
    && String(longWin.window || '').trim().toLowerCase() !== '5h'
    ? fiveHour
    : null;
  const secondaryPools = ordered.filter((g) => g !== primaryGroup);

  return {
    primaryScope: primaryGroup.scope,
    primaryGroup,
    longWindow: longWin,
    shortWindow: shortWin,
    secondaryPools,
  };
}

/**
 * @param {RibbonEntry|null|undefined} entry
 * @returns {number}
 */
function importanceGroup(entry) {
  if (entry && entry.suspended) return 5;
  if (entry && entry.manualOnly) return 4;
  if (entry && entry.backup) return 3;
  const tier = String((entry && entry.billingTier) || 'paid').trim().toLowerCase();
  return Object.hasOwn(BILLING_TIER_GROUP, tier) ? BILLING_TIER_GROUP[tier] : BILLING_TIER_GROUP.paid;
}

/**
 * Orders providers by importance (`Local -> Free -> Paid`, then backup, manual-only,
 * suspended; within each group measured first, then highest 7-day tokens, then utilization,
 * then alphabetical). Returns a new sorted array without mutating `entries`.
 */
/**
 * @param {RibbonEntry[]|null|undefined} entries
 * @returns {RibbonEntry[]}
 */
export function orderProvidersByImportance(entries) {
  return [...(entries || [])].sort((a, b) => {
    const ga = importanceGroup(a);
    const gb = importanceGroup(b);
    if (ga !== gb) return ga - gb;
    const ua = a.unmeasured ? 1 : 0;
    const ub = b.unmeasured ? 1 : 0;
    if (ua !== ub) return ua - ub;
    const ta = Number(a.tokens7d || 0);
    const tb = Number(b.tokens7d || 0);
    if (ta !== tb) return tb - ta;
    const pa = Number(a.bindingPct ?? -1);
    const pb = Number(b.bindingPct ?? -1);
    if (pa !== pb) return pb - pa;
    return String(a.name || a.provider || '').localeCompare(String(b.name || b.provider || ''));
  });
}
