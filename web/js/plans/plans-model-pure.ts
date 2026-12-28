import { REQUEST_HIST_MIN, SINCE_HIST_MIN, weekCreditBurn, scopeCreditCurves, windowBurn,
         blockState, shownWindows, shortWindow, windowSerie, prevails, mainScope, normalizeScope,
         weeklyTokenTotal, isBackupProvider, providerBillingTier, isManualOnlyProvider,
         isSuspendedProvider, isRequestQuota, quotaPercent, dailyRequestSeries, longestQuota,
         levelTier, isShortWindowTension, partitionProviderQuotas } from './plan-metering.ts';
import { byPressure, forecastOf, forecastSentence, periodBurn } from './quota-forecast-pure.ts';

export type SubscriptionAccount = import('./account-quota-pure.ts').SubscriptionAccount;
export type QuotaHistory = import('./plan-metering.ts').QuotaHistory;
export type ForecastData = import('./quota-forecast-pure.ts').ForecastData;
export type RibbonEntry = import('./account-quota-pure.ts').RibbonEntry;
export type QuotaWindow = import('../../../tests/front/types/api.js').QuotaWindow;

const MONTH_WINDOWS = new Set(['cycle', 'month']);

export type QuotaGroup = {
  scope?: string|null;
  quotas: Array<QuotaWindow & {reliability?: string|null}>;
};

export type PopoverEntry = RibbonEntry & {
  name: string,
  fullLabel?: string,
  plan?: string|null,
  degrade?: boolean,
  primaryGroup?: QuotaGroup|null,
  secondaryPools?: QuotaGroup[],
  credit?: Array<number|null>|null,
  period?: {step?: number, days?: number}|null,
  creditScopes?: Array<{scope: string, points: Array<number|null>}>|null,
  dayRequests?: {points: Array<{t: number, used: number}>, limit: number, start: number}|null,
  usage7d?: import('./account-quota-pure.ts').UsageBucket|null,
  deltas?: Array<[number, string]>,
  forecasts?: Array<{scope?: string|null, text: string, sub?: string|null}>,
  tokens7d?: number,
  fresh?: (import('../../../tests/front/types/api.js').QuotaWindow & {machine?: string|null, reliability?: string|null})|null,
  lastObserved?: boolean,
  cause?: string|null,
  causeDetail?: string|null,
};

export type ProviderModel = PopoverEntry & {
  provider: string,
  qs: QuotaWindow[],
  shown: QuotaWindow[],
  groups: Array<{scope: string, quotas: QuotaWindow[]}>,
  secondaryCount: number,
  binding: QuotaWindow|null,
  bindingPct: number|null,
  longResetShort: string|null,
  longWindowTag: string,
  shortWindow: QuotaWindow|null,
  shortPct: number|null,
  shortState: string|null,
  shortResetShort: string|null,
  shortTension: boolean,
  longest: QuotaWindow|null,
  longestPct: number|null,
  longestState: string,
  longestResetShort: string|null,
  state: string,
  ageS: number|null,
  stale: boolean,
  quotaUnreadable: boolean,
  backup: boolean,
  manualOnly: boolean,
  suspended: boolean,
  billingTier: string,
  cs: SubscriptionAccount[],
};

export type ModelContext = {
  hist: QuotaHistory|null;
  usage: Map<string, number[]>|null;
  manualOnlyIds: Set<number>;
  nowMs: number;
  forecast: ForecastData|null;
  name: string;
  dueShort: (iso: string|null|undefined, nowMs: number) => string|null;
  windowTag: (win: string) => string;
};

export function windowAccount(cs: SubscriptionAccount[], win: string|null, scope: string|null = null): {compte: SubscriptionAccount, quota: QuotaWindow}|null {
  const want = scope == null ? null : normalizeScope(scope);
  let best: {compte: SubscriptionAccount, quota: QuotaWindow}|null = null;
  for (const c of cs) for (const q of c.quotas || []) {
    if (q.window !== win) continue;
    if (want !== null && normalizeScope(q.scope) !== want) continue;
    if (prevails(q, best && best.quota)) best = { compte: c, quota: q };
  }
  return best;
}

export function scopeForecasts(groups: Array<{scope: string, quotas: QuotaWindow[]}>, cs: SubscriptionAccount[], ctx: ModelContext) {
  const out = [];
  for (const g of groups) {
    let worst = null;
    for (const q of g.quotas) {
      const account = cs.find((c) => (c.quotas || []).some((x) => x === q));
      const entry = account && forecastOf(ctx.forecast, account.id, q.scope, q.window);
      const seen = { q, forecast: entry && entry.forecast, startsAt: entry && entry.starts_at, pct: Number(q.utilization) };
      if (!worst || byPressure(seen, worst) < 0) worst = seen;
    }
    const said = worst && forecastSentence(worst.forecast, worst.q.resets_at, ctx.nowMs, worst.startsAt);
    if (said) out.push({ scope: g.scope, ...said });
  }
  return out;
}

/** Long window drives headline/bar/tint; 5h rail alerts at >=85% without tinting long window. */
export function providerLevels(cs: SubscriptionAccount[], ctx: ModelContext, shown: QuotaWindow[], groups: Array<{scope: string, quotas: QuotaWindow[]}>, degrade: boolean) {
  const { nowMs } = ctx;
  const explicitPrimaryScope = cs.map((c) => c && c.primary_scope)
    .find((s) => s != null && String(s).trim() !== '') ?? null;
  const partition = partitionProviderQuotas(groups, explicitPrimaryScope);
  const orderedGroups = partition.primaryGroup
    ? [partition.primaryGroup, ...partition.secondaryPools]
    : groups;
  const longWindow = partition.longWindow || longestQuota(shown) || shown[0];
  const longPct = quotaPercent(longWindow);
  const longState = levelTier(longWindow, degrade, nowMs);
  const longResetShort = longWindow ? ctx.dueShort(longWindow.resets_at, nowMs) : null;
  const longWindowTag = longWindow ? ctx.windowTag(longWindow.window) : '';

  const shortWin = partition.shortWindow;
  const shortPct = shortWin ? quotaPercent(shortWin) : null;
  const shortState = shortWin ? levelTier(shortWin, degrade, nowMs) : null;
  const shortResetShort = shortWin ? ctx.dueShort(shortWin.resets_at, nowMs) : null;
  const shortTension = isShortWindowTension(shortWin, degrade);
  return { partition, orderedGroups, longWindow, longPct, longState, longResetShort,
    longWindowTag, shortWin, shortPct, shortState, shortResetShort, shortTension };
}

export function providerSeries(cs: SubscriptionAccount[], ctx: ModelContext, levels: ReturnType<typeof providerLevels>, degrade: boolean, prov: string) {
  const { hist, usage, nowMs } = ctx;
  const { longWindow: longest, orderedGroups, partition } = levels;
  const trendScope = partition.primaryScope || mainScope(cs, nowMs);
  const win = shortWindow(cs, nowMs, trendScope);
  const ctend = win ? windowAccount(cs, win, trendScope) : null;
  const seriesEntry = windowSerie(ctend ? ctend.compte : null, hist, win, nowMs, REQUEST_HIST_MIN, trendScope);
  const deltas: Array<[number, string]> = [];
  if (!degrade) {
    const spans: Array<[number, string]> = [[30, '30 min'], [60, '1 h'], [SINCE_HIST_MIN, '24 h']];
    for (const [min, tag] of spans) {
      const burned = windowBurn(seriesEntry, nowMs, min);
      if (burned != null) deltas.push([burned, tag]);
    }
  }

  const tokens = usage ? usage.get(prov) : undefined;
  const tokens7d = weeklyTokenTotal(tokens);
  const accountIds = cs.flatMap((c) => (c.id != null ? [c.id] : []));
  const longestAccount = longest && cs.find((c) => (c.quotas || []).some((q) => q === longest));
  const longestEntry = longestAccount && forecastOf(ctx.forecast, longestAccount.id, longest.scope, longest.window);
  const monthly = longestEntry ? longestEntry.starts_at != null : !!longest && MONTH_WINDOWS.has(longest.window);
  const isDailyRequests = !!(longest && isRequestQuota(longest) && (longest.window === 'day' || longest.window === 'jour'));
  const curved = !isDailyRequests && longest && longest.unit !== 'amount';
  const period = curved && monthly ? periodBurn(longestEntry, longest, nowMs) : null;
  const credit = !curved ? null
    : monthly ? period && period.points : weekCreditBurn(accountIds, hist, longest.window, nowMs);
  // Banner keeps the single merged curve; detail sheet draws one per scope.
  const creditScopes = credit && !monthly && orderedGroups.length > 1 && longest
    ? scopeCreditCurves(orderedGroups.map((g) => g.scope ?? ''), accountIds, hist, longest.window, nowMs)
    : null;
  const dayRequests = isDailyRequests && !degrade && longest
    ? dailyRequestSeries(accountIds, hist, nowMs, longest.limit || undefined)
    : null;
  const forecasts = degrade ? [] : scopeForecasts(orderedGroups, cs, ctx);
  return { deltas, tokens7d, credit, creditScopes, dayRequests, period, forecasts };
}

export function buildProviderModel(cs: SubscriptionAccount[], ctx: ModelContext): ProviderModel|null {
  const { quotas: qs, shown, groups, fresh } = shownWindows(cs, ctx.nowMs);
  if (!qs.length) return null;
  const prov = cs[0].provider || '';
  const { ageS, stale, cause, causeDetail, quotaUnreadable, degrade, lastObserved } = blockState(cs, ctx.nowMs);
  const levels = providerLevels(cs, ctx, shown, groups, degrade);
  const series = providerSeries(cs, ctx, levels, degrade, prov);
  const { partition, orderedGroups, longWindow, longPct, longState, longResetShort,
    longWindowTag, shortWin, shortPct, shortState, shortResetShort, shortTension } = levels;
  const longest = longWindow;
  return {
    provider: prov,
    name: ctx.name,
    plan: cs.map((c) => c.plan).find(Boolean) || null,
    fullLabel: cs.map((c) => c.label || c.provider_label || c.provider).join(' + '),
    billingTier: providerBillingTier(cs),
    backup: isBackupProvider(cs),
    manualOnly: isManualOnlyProvider(cs, ctx.manualOnlyIds),
    suspended: isSuspendedProvider(cs),
    tokens7d: series.tokens7d,
    cs,
    qs,
    shown,
    groups: orderedGroups,
    primaryGroup: partition.primaryGroup,
    secondaryPools: partition.secondaryPools,
    secondaryCount: partition.secondaryPools.length,
    fresh,
    binding: longWindow,
    bindingPct: longPct,
    longWindow,
    longPct,
    longState,
    longResetShort,
    longWindowTag,
    shortWindow: shortWin,
    shortPct,
    shortState,
    shortResetShort,
    shortTension,
    longest,
    longestPct: longPct,
    longestState: longState,
    longestResetShort: longResetShort,
    state: longState,
    ageS,
    stale,
    cause,
    causeDetail,
    quotaUnreadable,
    degrade,
    lastObserved,
    credit: series.credit,
    creditScopes: series.creditScopes,
    dayRequests: series.dayRequests,
    period: series.period,
    forecasts: series.forecasts,
    deltas: series.deltas,
  };
}
