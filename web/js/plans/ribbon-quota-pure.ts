import { tp } from '../i18n/i18n-pure.js';
import { formatDecimal, formatInteger, formatPercent } from '../core/formats-pure.ts';
import { type compactTokens } from './plan-metering-ribbon-pure.ts';
import { normalizeScope, parseIsoTime, quotaOrderValue,
         quotaRequestCount, windowLengthRank } from './plan-metering-core-pure.ts';
export type QuotaWindow = import('../../../tests/front/types/api.js').QuotaWindow;
export type RibbonEntry = import('./account-quota-pure.ts').RibbonEntry;

const BILLING_TIER_GROUP: Record<string, number> = { local: 0, free: 1, paid: 2 };

export function dayCurveHeading(series: {points: Array<{used: number}>, limit: number}|null|undefined): {title: string, right: string, pct: number, pctText: string, count: string, aria: string}|null {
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

export function dailyRequestSeries(accountIds: number[]|null|undefined, hist: {measurements?: Array<QuotaWindow & {tool_account_id: number, measured_at: string}>}|null|undefined, nowMs: number|null|undefined, limit?: number): {points: Array<{t: number, used: number}>, limit: number, start: number}|null {
  if (!hist || nowMs == null || limit == null || !(limit > 0)) return null;
  const ids: Set<number> = new Set(accountIds || []);
  const day = new Date(nowMs);
  const start = Date.UTC(day.getUTCFullYear(), day.getUTCMonth(), day.getUTCDate());
  const byTime: Map<number, number> = new Map();
  for (const m of hist.measurements || []) {
    if (!ids.has(m.tool_account_id) || (m.window !== 'jour' && m.window !== 'day')) continue;
    const req = quotaRequestCount({ ...m, limit });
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

export function longestQuota(shown: QuotaWindow[]|null|undefined): QuotaWindow|null {
  if (!Array.isArray(shown) || !shown.length) return null;
  const pctQuotas = shown.filter((q) => q && q.unit !== 'amount');
  const pool = pctQuotas.length ? pctQuotas : shown;
  const maxRank = Math.max(...pool.map((q) => windowLengthRank(q.window)));
  const longest = pool.filter((q) => windowLengthRank(q.window) === maxRank);
  let best: QuotaWindow|null = null;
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

export function partitionProviderQuotas(groups: Array<{scope?: string|null, quotas?: QuotaWindow[]}>|null|undefined, primaryScope: string|null = null): {primaryScope: string, primaryGroup: {scope: string, quotas: QuotaWindow[]}|null, longWindow: QuotaWindow|null, shortWindow: QuotaWindow|null, secondaryPools: Array<{scope: string, quotas: QuotaWindow[]}>} {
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
  const ordered = normalized;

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

function importanceGroup(entry: RibbonEntry|null|undefined): number {
  if (entry && entry.suspended) return 5;
  if (entry && entry.manualOnly) return 4;
  if (entry && entry.backup) return 3;
  const tier = String((entry && entry.billingTier) || 'paid').trim().toLowerCase();
  return Object.hasOwn(BILLING_TIER_GROUP, tier) ? BILLING_TIER_GROUP[tier] : BILLING_TIER_GROUP.paid;
}

export function orderProvidersByImportance(entries: RibbonEntry[]|null|undefined): RibbonEntry[] {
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
