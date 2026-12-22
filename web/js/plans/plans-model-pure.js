// @ts-check
/*
 * Odea v2 — the user's interface, plans-model-pure.js:
 * Pure model of one provider of the plans ribbon: its windows, levels, trend and forecasts,
 * built from its accounts. DOM-free; the label helpers are injected by the caller.
 *
 * Native ES module, no build tool.
 */

import { REQUEST_HIST_MIN, SINCE_HIST_MIN, weekCreditBurn, scopeCreditCurves, windowBurn,
         blockState, shownWindows, shortWindow, windowSerie, prevails, mainScope, normalizeScope,
         weeklyTokenTotal, isBackupProvider, providerBillingTier, isManualOnlyProvider,
         isSuspendedProvider, isRequestQuota, quotaPercent, dailyRequestSeries, longestQuota,
         levelTier, isShortWindowTension, partitionProviderQuotas } from './plan-metering.js';
import { byPressure, forecastOf, forecastSentence, periodBurn } from './quota-forecast-pure.js';

/** @typedef {import('./account-quota-pure.js').SubscriptionAccount} SubscriptionAccount */
/** @typedef {import('./plan-metering.js').QuotaHistory} QuotaHistory */
/** @typedef {import('./quota-forecast-pure.js').ForecastData} ForecastData */
/** @typedef {import('./account-quota-pure.js').RibbonEntry} RibbonEntry */
/** @typedef {import('../../../tests/front/types/api.js').QuotaWindow} QuotaWindow */

/** The windows measured in months: their curve starts from the start of their period. */
const MONTH_WINDOWS = new Set(['cycle', 'month']);

/**
 * A quota group of a provider: its scope, its windows and their role in the sheet.
 * @typedef {object} QuotaGroup
 * @property {string|null} [scope]
 * @property {Array.<QuotaWindow & {reliability?: string|null}>} quotas
 */

/**
 * The item of the detail popover: a ribbon entry with the curves, forecasts and readings
 * the sheet draws.
 * @typedef {RibbonEntry & {
 *   name: string,
 *   fullLabel?: string,
 *   plan?: string|null,
 *   degrade?: boolean,
 *   primaryGroup?: QuotaGroup|null,
 *   secondaryPools?: QuotaGroup[],
 *   credit?: Array.<number|null>|null,
 *   period?: {step?: number, days?: number}|null,
 *   creditScopes?: Array.<{scope: string, points: Array.<number|null>}>|null,
 *   dayRequests?: {points: Array.<{t: number, used: number}>, limit: number, start: number}|null,
 *   usage7d?: import('./account-quota-pure.js').UsageBucket|null,
 *   deltas?: Array.<[number, string]>,
 *   forecasts?: Array.<{scope?: string|null, text: string, sub?: string|null}>,
 *   tokens7d?: number,
 *   fresh?: (import('../../../tests/front/types/api.js').QuotaWindow & {machine?: string|null, reliability?: string|null})|null,
 *   lastObserved?: boolean,
 *   cause?: string|null,
 *   causeDetail?: string|null,
 * }} PopoverEntry
 */

/**
 * A provider of the ribbon, built from its accounts: its name, its windows, its trend and
 * its forecast (the fields of its detail sheet).
 * @typedef {PopoverEntry & {
 *   provider: string,
 *   qs: QuotaWindow[],
 *   shown: QuotaWindow[],
 *   groups: Array<{scope: string, quotas: QuotaWindow[]}>,
 *   secondaryCount: number,
 *   binding: QuotaWindow|null,
 *   bindingPct: number|null,
 *   longResetShort: string|null,
 *   longWindowTag: string,
 *   shortWindow: QuotaWindow|null,
 *   shortPct: number|null,
 *   shortState: string|null,
 *   shortResetShort: string|null,
 *   shortTension: boolean,
 *   longest: QuotaWindow|null,
 *   longestPct: number|null,
 *   longestState: string,
 *   longestResetShort: string|null,
 *   state: string,
 *   ageS: number|null,
 *   stale: boolean,
 *   quotaUnreadable: boolean,
 *   backup: boolean,
 *   manualOnly: boolean,
 *   suspended: boolean,
 *   billingTier: string,
 *   cs: SubscriptionAccount[],
 * }} ProviderModel
 */

/**
 * What the model reads besides the accounts: the quota history, the 7-day usage, the
 * forecasts, the display name, and the label helpers of the screen.
 * @typedef {object} ModelContext
 * @property {QuotaHistory|null} hist
 * @property {Map<string, number[]>|null} usage
 * @property {Set<number>} manualOnlyIds
 * @property {number} nowMs
 * @property {ForecastData|null} forecast
 * @property {string} name
 * @property {(iso: string|null|undefined, nowMs: number) => string|null} dueShort
 * @property {(win: string) => string} windowTag
 */

/**
 * Picks the account in `cs` carrying the freshest measure for `(scope, win)`.
 * @param {SubscriptionAccount[]} cs
 * @param {string|null} win
 * @param {string|null} [scope]
 * @returns {{compte: SubscriptionAccount, quota: QuotaWindow}|null}
 */
export function windowAccount(cs, win, scope = null) {
  const want = scope == null ? null : normalizeScope(scope);
  /** @type {{compte: SubscriptionAccount, quota: QuotaWindow}|null} */
  let best = null;
  for (const c of cs) for (const q of c.quotas || []) {
    if (q.window !== win) continue;
    if (want !== null && normalizeScope(q.scope) !== want) continue;
    if (prevails(q, best && best.quota)) best = { compte: c, quota: q };
  }
  return best;
}

/**
 * The forecast of each scope, on its most pressing window: `[{ scope, text, sub }]`.
 * @param {Array<{scope: string, quotas: QuotaWindow[]}>} groups
 * @param {SubscriptionAccount[]} cs
 * @param {ModelContext} ctx
 */
export function scopeForecasts(groups, cs, ctx) {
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

/**
 * The levels of a provider: its partition into primary long window, optional 5 h short rail
 * and secondary pools, with each window's percentage, state and reset. The primary long
 * window always drives the headline percentage, the 6 px bar, the tile tint and the detail
 * status; the 5 h rail alerts independently at >= 85% without tinting the long window;
 * secondary pools never tint the tile.
 * @param {SubscriptionAccount[]} cs
 * @param {ModelContext} ctx
 * @param {QuotaWindow[]} shown
 * @param {Array<{scope: string, quotas: QuotaWindow[]}>} groups
 * @param {boolean} degrade
 */
export function providerLevels(cs, ctx, shown, groups, degrade) {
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

/**
 * The trend and the curves of a provider: the 30 min, 1 h and 24 h deltas, the 7-day credit
 * or request curve, the per-scope curves, the period burn and the forecasts of each scope.
 * @param {SubscriptionAccount[]} cs
 * @param {ModelContext} ctx
 * @param {ReturnType<typeof providerLevels>} levels
 * @param {boolean} degrade
 * @param {string} prov
 */
export function providerSeries(cs, ctx, levels, degrade, prov) {
  const { hist, usage, nowMs } = ctx;
  const { longWindow: longest, orderedGroups, partition } = levels;
  const trendScope = partition.primaryScope || mainScope(cs, nowMs);
  const win = shortWindow(cs, nowMs, trendScope);
  const ctend = win ? windowAccount(cs, win, trendScope) : null;
  const seriesEntry = windowSerie(ctend ? ctend.compte : null, hist, win, nowMs, REQUEST_HIST_MIN, trendScope);
  /** @type {Array<[number, string]>} */
  const deltas = [];
  if (!degrade) {
    /** @type {Array<[number, string]>} */
    const spans = [[30, '30 min'], [60, '1 h'], [SINCE_HIST_MIN, '24 h']];
    for (const [min, tag] of spans) {
      const burned = windowBurn(seriesEntry, nowMs, min);
      if (burned != null) deltas.push([burned, tag]);
    }
  }

  const tokens = usage ? usage.get(prov) : undefined;
  const tokens7d = weeklyTokenTotal(tokens);
  // The 7-day curve reads the credit burned on the longest window; a daily request-counted
  // quota draws today's progression against its daily limit instead.
  const accountIds = cs.flatMap((c) => (c.id != null ? [c.id] : []));
  // That of a limit longer than a week goes from the start of its period, once the forecasts
  // are read.
  const longestAccount = longest && cs.find((c) => (c.quotas || []).some((q) => q === longest));
  const longestEntry = longestAccount && forecastOf(ctx.forecast, longestAccount.id, longest.scope, longest.window);
  const monthly = longestEntry ? longestEntry.starts_at != null : !!longest && MONTH_WINDOWS.has(longest.window);
  const isDailyRequests = !!(longest && isRequestQuota(longest) && (longest.window === 'day' || longest.window === 'jour'));
  const curved = !isDailyRequests && longest && longest.unit !== 'amount';
  const period = curved && monthly ? periodBurn(longestEntry, longest, nowMs) : null;
  const credit = !curved ? null
    : monthly ? period && period.points : weekCreditBurn(accountIds, hist, longest.window, nowMs);
  // The detail sheet of a multi-scope subscription draws one curve per scope, each on its
  // own scale; the banner keeps the single merged curve (the most loaded bucket).
  const creditScopes = credit && !monthly && orderedGroups.length > 1 && longest
    ? scopeCreditCurves(orderedGroups.map((g) => g.scope ?? ''), accountIds, hist, longest.window, nowMs)
    : null;
  const dayRequests = isDailyRequests && !degrade && longest
    ? dailyRequestSeries(accountIds, hist, nowMs, longest.limit || undefined)
    : null;
  // Where each scope is heading before its reset (the server's forecast).
  const forecasts = degrade ? [] : scopeForecasts(orderedGroups, cs, ctx);
  return { deltas, tokens7d, credit, creditScopes, dayRequests, period, forecasts };
}

/**
 * Builds the display model of one provider from its accounts, quota history and 7-day usage.
 * @param {SubscriptionAccount[]} cs
 * @param {ModelContext} ctx
 * @returns {ProviderModel|null}
 */
export function buildProviderModel(cs, ctx) {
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
