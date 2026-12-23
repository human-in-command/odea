/*
 * Odea — usage-top-pure.js: pure view-model builders and formatters for the top half
 * of the Usage screen (lot 2 of #1336 / #1380): headline status, paid/free/local
 * quota windows, handoffs & standby counts, and average call cost by context size.
 * Zero DOM, zero browser globals; tested by `tests/front/usage/usage-top.test.mjs`.
 */
// @ts-check

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/**
 * @typedef {Reply<'GET /api/v3/ui/usage'>} UiUsageResponse
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageHeadline} Apiv3UsageHeadline
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageSubscriptionsSummary} Apiv3UsageSubscriptionsSummary
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsagePaidQuotaWindow} Apiv3UsagePaidQuotaWindow
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsagePaidQuotaEstimate} Apiv3UsagePaidQuotaEstimate
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageAccountActivity} Apiv3UsageAccountActivity
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageHandoffsSummary} Apiv3UsageHandoffsSummary
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageContextCostSummary} Apiv3UsageContextCostSummary
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageContextBucket} Apiv3UsageContextBucket
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3BillingTier} Apiv3BillingTier
 */

import { currentAppLanguage, normalizeLanguage, translate } from '../i18n/i18n-pure.js';
import { formatDateTime, formatDecimal, formatInteger, formatPercent, formatShortDayDateTime,
  formatShortDayTime, formatTokensShort, formatUsd } from '../core/formats-pure.js';
import { moment } from '../plans/quota-forecast-pure.js';
import { classifyQuotaCardState, formatGaugeDelta } from './usage-quota-share-pure.js';

const IMMINENT_MS = 2 * 3600e3;

/** @type {Apiv3UsageContextBucket[]} */
const CONTEXT_BUCKET_ORDER = ['lt_100k', '100k_200k', '200k_300k', 'gt_300k'];

/** @type {ReadonlySet<string>} */
const PRESSURE_VERDICTS = new Set(['full', 'runs_out', 'likely_runs_out']);
/** @type {ReadonlySet<string>} */
const HOLDING_VERDICTS = new Set(['holds', 'likely_holds']);

/** @param {string|null|undefined} [lang] @returns {'fr'|'en'} */
function langOf(lang) {
  return normalizeLanguage(lang || currentAppLanguage()) || 'en';
}

/** @param {string} key @param {Record<string, string|number>} [vars] @param {string|null|undefined} [lang] @returns {string} */
function msg(key, vars, lang) {
  const l = langOf(lang);
  const raw = translate(l, key);
  if (!vars) return raw;
  return raw.replace(/\{(\w+)\}/g, (/** @type {string} */ _, /** @type {string} */ k) => (k in vars ? String(vars[k]) : `{${k}}`));
}

/** @param {string} base @param {number} n @param {string|null|undefined} [lang] @returns {string} */
function msgN(base, n, lang) {
  const l = langOf(lang);
  const key = (l === 'en' ? n === 1 : Math.abs(n) <= 1) ? `${base}_one` : `${base}_many`;
  return msg(key, { n: formatInteger(n, l) }, l);
}

/** @param {string|null|undefined} iso @param {number} nowMs @param {string|null|undefined} [lang] @returns {{rel: string, date: string}|null} */
function formatFutureHorizon(iso, nowMs, lang) {
  if (!iso) return null;
  const ms = Date.parse(iso);
  if (!Number.isFinite(ms)) return null;
  const l = langOf(lang);
  const date = formatShortDayDateTime(new Date(ms), l);
  const delta = ms - nowMs;
  if (delta <= 0) return { rel: date, date };
  const mins = Math.max(1, Math.round(delta / 60e3));
  if (mins < 60) return { rel: msg('usage_top.in_minutes', { n: formatInteger(mins, l) }, l), date };
  const hours = Math.round(delta / 3600e3);
  if (hours < 24) return { rel: msg('usage_top.in_hours', { n: formatInteger(hours, l) }, l), date };
  const days = Math.round(delta / (24 * 3600e3));
  if (days < 14) return { rel: msg('usage_top.in_days', { n: formatInteger(days, l) }, l), date };
  const weeks = Math.round(days / 7);
  return { rel: msg('usage_top.in_weeks', { n: formatInteger(weeks, l) }, l), date };
}

/** @param {Apiv3UsagePaidQuotaWindow} w @returns {boolean} */
function hasWindowActivity(w) {
  const r = w.reserve;
  if (!r) return false;
  return (r.tokens != null && r.tokens > 0)
    || (r.calls != null && r.calls > 0)
    || (r.consumed_pct != null && r.consumed_pct > 0);
}

/** @param {string|null|undefined} iso @param {number} nowMs @param {string|null|undefined} [lang] @returns {string|null} */
function formatInstant(iso, nowMs, lang) {
  if (!iso) return null;
  const ms = Date.parse(iso);
  if (!Number.isFinite(ms)) return null;
  if (lang) {
    const d = new Date(ms);
    return Math.abs(ms - nowMs) < 6.5 * 24 * 3600e3
      ? formatShortDayTime(d, lang)
      : formatDateTime(d, lang);
  }
  return moment(ms, nowMs);
}

/** @param {number|null|undefined} seconds @param {string|null|undefined} [lang] @returns {string} */
export function formatDurationSeconds(seconds, lang) {
  const l = langOf(lang);
  if (seconds == null || !Number.isFinite(seconds) || seconds < 0) return msg('usage_top.unknown', undefined, l);
  const s = Math.round(seconds);
  if (s < 60) return `${formatInteger(s, l)} s`;
  const m = Math.round(s / 60);
  if (m < 60) return `${formatInteger(m, l)} min`;
  const h = Math.floor(m / 60);
  const rem = m % 60;
  return rem === 0 ? `${formatInteger(h, l)} h` : `${formatInteger(h, l)} h ${formatInteger(rem, l)} min`;
}

/** @param {number|null|undefined} calls @param {boolean} [partial] @param {string|null|undefined} [lang] @returns {string} */
function formatCallsCount(calls, partial = false, lang) {
  const l = langOf(lang);
  if (calls == null || !Number.isFinite(calls)) return msg('usage_top.unknown', undefined, l);
  const base = msg('usage_top.calls_n', { n: formatInteger(calls, l) }, l);
  return partial ? `${base} (${msg('usage_top.partial', undefined, l)})` : base;
}

/** @param {number|null|undefined} usd @param {string|null|undefined} [lang] @returns {string} */
export function formatAvgCallCost(usd, lang) {
  const l = langOf(lang);
  if (usd == null || !Number.isFinite(usd)) return msg('usage_top.unknown', undefined, l);
  if (usd > 0 && usd < 0.1) {
    const cents = usd * 100;
    const num = formatDecimal(cents, 1, l);
    return l === 'en' ? `${num}¢` : `${num} ¢`;
  }
  return formatUsd(usd, l);
}

/** @param {UiUsageResponse|null|undefined} usage @returns {boolean} */
export function hasUsageTopData(usage) {
  if (!usage) return false;
  return Boolean(usage.headline || usage.subscriptions || usage.handoffs || usage.context_cost || usage.unread?.length);
}

/**
 * Builds the closed-list headline view model from `usage.headline`.
 * @param {Apiv3UsageHeadline|null|undefined} h
 * @param {number} [nowMs]
 * @param {string|null|undefined} [lang]
 * @param {Apiv3UsageSubscriptionsSummary|null|undefined} [subscriptions]
 */
export function buildHeadlineModel(h, nowMs = Date.now(), lang = undefined, subscriptions = undefined) {
  if (!h) return null;
  const l = langOf(lang);
  const from = formatShortDayTime(new Date(Date.parse(h.since)), l);
  const to = formatShortDayTime(new Date(Date.parse(h.until)), l);
  const account = h.primary_account_label || '';
  const resetsH = formatFutureHorizon(h.resets_at, nowMs, l);
  const fullH = formatFutureHorizon(h.full_at, nowMs, l);

  let title = '';
  let tone = 'calm';
  /** @type {string|null} */
  let titleDate = null;
  if (h.case === 'exhausted') {
    tone = 'bad';
    titleDate = resetsH ? resetsH.date : null;
    if (account && resetsH) title = msg('usage_top.headline_exhausted_until', { account, resets: resetsH.rel }, l);
    else if (account) title = msg('usage_top.headline_exhausted', { account }, l);
    else title = msg('usage_top.headline_exhausted_generic', undefined, l);
  } else if (h.case === 'runs_out') {
    tone = 'warn';
    titleDate = fullH ? fullH.date : null;
    if (account && fullH) title = msg('usage_top.headline_runs_out_at', { account, full: fullH.rel }, l);
    else if (account) title = msg('usage_top.headline_runs_out', { account }, l);
    else title = msg('usage_top.headline_runs_out_generic', undefined, l);
  } else if (h.case === 'insufficient') {
    tone = 'neutral';
    title = msg('usage_top.headline_insufficient', undefined, l);
  } else {
    tone = 'calm';
    title = msg('usage_top.headline_holds', undefined, l);
  }

  if (subscriptions && Array.isArray(subscriptions.paid) && subscriptions.paid.length > 0 && (tone === 'bad' || tone === 'warn')) {
    const paid = subscriptions.paid;
    const primaryInactive = h.primary_account_id != null && paid.some((w) =>
      w.tool_account_id === h.primary_account_id
      && (!h.primary_scope || w.scope === h.primary_scope)
      && (!h.primary_window || w.window === h.primary_window)
      && w.verdict === 'full'
      && !hasWindowActivity(w));
    const activeWindows = paid.filter((w) => hasWindowActivity(w));
    const allActiveHold = activeWindows.length > 0 && activeWindows.every((w) => HOLDING_VERDICTS.has(w.verdict));
    if (allActiveHold) tone = 'calm';
    else if (primaryInactive) tone = 'neutral';
  }

  const extraAffected = h.affected_count > 1 ? msg('usage_top.headline_affected_more', { n: h.affected_count - 1 }, l) : null;
  const callsText = formatCallsCount(h.measures ? h.measures.calls : null, Boolean(h.measures && h.measures.calls_partial), l);
  const sessionsText = msgN('usage_top.sessions', h.sessions, l);

  const shareText = (/** @type {number|null|undefined} */ pct) => (pct != null && Number.isFinite(pct) ? formatPercent(pct, 0, l) : msg('usage_top.unknown', undefined, l));
  /** @type {number|null|undefined} */
  const hoSucc = h.handoffs_succeeded;
  /** @type {number|null|undefined} */
  const hoTotal = h.handoffs_total;
  /** @type {number|null|undefined} */
  const wakesCount = h.wakes_count;
  const handoffsValue = hoSucc != null && Number.isFinite(hoSucc) && hoTotal != null && Number.isFinite(hoTotal)
    ? `${formatInteger(hoSucc, l)} / ${formatInteger(hoTotal, l)}`
    : msg('usage_top.unknown', undefined, l);
  const wakesSub = wakesCount != null && Number.isFinite(wakesCount)
    ? msgN('usage_top.fact_wakes', wakesCount, l)
    : msg('usage_top.unknown', undefined, l);
  const facts = [
    { key: 'paid', label: msg('usage_top.fact_paid', undefined, l), value: formatCallsCount(h.paid_calls, Boolean(h.paid_calls_partial), l), sub: shareText(h.paid_share_pct) },
    { key: 'free', label: msg('usage_top.fact_free', undefined, l), value: formatCallsCount(h.free_calls, Boolean(h.free_calls_partial), l), sub: shareText(h.free_share_pct) },
    { key: 'local', label: msg('usage_top.fact_local', undefined, l), value: formatCallsCount(h.local_calls, Boolean(h.local_calls_partial), l), sub: shareText(h.local_share_pct) },
    {
      key: 'handoffs',
      label: msg('usage_top.fact_handoffs', undefined, l),
      value: handoffsValue,
      sub: wakesSub,
    },
  ];

  return {
    tone,
    eyebrow: msg('usage_top.eyebrow_24h', { from, to }, l),
    meta: `${callsText} · ${sessionsText}`,
    title,
    titleDate,
    extraAffected,
    facts,
  };
}

/**
 * Formats a paid quota window row; `verdict === 'full'` always renders "Épuisé"/"Exhausted".
 * @param {Apiv3UsagePaidQuotaWindow} w
 * @param {number} nowMs
 * @param {string|null|undefined} [lang]
 * @param {Apiv3UsagePaidQuotaEstimate[]} [quotaEstimates]
 * @param {readonly string[]} [unread]
 */
function buildPaidQuotaRow(w, nowMs, lang, quotaEstimates = [], unread = undefined) {
  const l = langOf(lang);
  const utilPct = w.utilization != null && Number.isFinite(w.utilization) ? Math.max(0, Math.min(100, w.utilization)) : null;
  const elapsedPct = w.elapsed_pct != null && Number.isFinite(w.elapsed_pct) ? Math.max(0, Math.min(100, w.elapsed_pct)) : null;
  const resetH = formatFutureHorizon(w.resets_at, nowMs, l);
  const fullH = formatFutureHorizon(w.full_at, nowMs, l);
  const resetStr = resetH ? resetH.rel : msg('usage_top.unknown', undefined, l);
  const resetDate = resetH ? resetH.date : null;

  const estByAcc = new Map(quotaEstimates.map((e) => [e.tool_account_id, e]));
  const est = estByAcc.get(w.tool_account_id);
  /** @type {{ billingTier: Apiv3BillingTier, exhausted: boolean, idle: boolean }} */
  const acct = { billingTier: 'paid', exhausted: w.verdict === 'full' && !hasWindowActivity(w), idle: w.verdict === 'holds' && !hasWindowActivity(w) };
  const card = classifyQuotaCardState(est, acct, l);
  const gaugeDelta = formatGaugeDelta(est && est.gauge_delta_pct, l);

  let verdictText = msg('usage_top.verdict_unknown', undefined, l);
  /** @type {string|null} */
  let verdictDate = null;
  let tone = 'neutral';
  let isPressure = PRESSURE_VERDICTS.has(w.verdict);
  if (w.verdict === 'full') {
    const active = hasWindowActivity(w);
    tone = active ? 'bad' : 'neutral';
    isPressure = active;
    verdictDate = resetDate;
    verdictText = resetH ? msg('usage_top.verdict_exhausted_until', { when: resetH.rel }, l) : msg('usage_top.verdict_exhausted', undefined, l);
  } else if (w.verdict === 'runs_out') {
    const fullMs = w.full_at ? Date.parse(w.full_at) : NaN;
    tone = Number.isFinite(fullMs) && (fullMs - nowMs) < IMMINENT_MS ? 'bad' : 'warn';
    verdictDate = fullH ? fullH.date : null;
    const when = fullH ? fullH.rel : msg('usage_top.unknown', undefined, l);
    verdictText = msg('usage_top.verdict_runs_out', { when }, l);
  } else if (w.verdict === 'likely_runs_out') {
    tone = 'warn';
    verdictDate = fullH ? fullH.date : null;
    const when = fullH ? fullH.rel : msg('usage_top.unknown', undefined, l);
    verdictText = msg('usage_top.verdict_likely_runs_out', { when }, l);
  } else if (w.verdict === 'likely_holds') {
    tone = 'calm';
    verdictText = msg('usage_top.verdict_likely_holds', undefined, l);
  } else if (w.verdict === 'holds') {
    tone = 'calm';
    verdictText = msg('usage_top.verdict_holds', undefined, l);
  }

  let horizonSub = null;
  const earliest = formatInstant(w.full_earliest, nowMs, l);
  const latest = formatInstant(w.full_latest, nowMs, l);
  if (earliest && latest && earliest !== latest) {
    horizonSub = msg('usage_top.horizon_range', { from: earliest, to: latest }, l);
  }

  let reserveMain = msg(unread?.includes('cycle_volumes') ? 'unread.value' : 'usage_top.unknown', undefined, l);
  let reserveSub = null;
  if (w.reserve) {
    const parts = [];
    if (w.reserve.tokens != null && Number.isFinite(w.reserve.tokens)) parts.push(formatTokensShort(w.reserve.tokens, l));
    if (w.reserve.calls_measure === 'measured' && w.reserve.calls != null) {
      parts.push(msg('usage_top.calls_n', { n: formatInteger(w.reserve.calls, l) }, l));
    }
    if (parts.length > 0) reserveMain = parts.join(' · ');
    const subParts = [];
    if (w.reserve.consumed_pct != null && Number.isFinite(w.reserve.consumed_pct)) {
      subParts.push(msg('usage_top.reserve_consumed', { pct: formatPercent(w.reserve.consumed_pct, 0, l) }, l));
    }
    if (w.reserve.previous_cycle) subParts.push(msg('usage_top.reserve_prev_cycle', undefined, l));
    if (subParts.length > 0) reserveSub = subParts.join(' · ');
  }

  return {
    toolAccountId: w.tool_account_id,
    accountLabel: w.account_label,
    scopeWindow: [w.scope, w.window].filter(Boolean).join(' · '),
    isPressure,
    isHolding: HOLDING_VERDICTS.has(w.verdict),
    utilPct,
    utilText: utilPct != null ? formatPercent(utilPct, 0, l) : msg('usage_top.unknown', undefined, l),
    elapsedPct,
    verdictText,
    verdictDate,
    tone,
    horizonSub,
    resetText: resetStr,
    resetDate,
    reserveMain,
    reserveSub,
    cacheText: formatDurationSeconds(w.cache_duration_s, l),
    quotaState: card.state,
    quotaShareText: card.shareText,
    quotaGaugeDelta: gaugeDelta,
    quotaMarginExceedsShare: card.marginExceedsShare,
  };
}

/**
 * Formats a free or local account row (shown even at 0 calls).
 * @param {Apiv3UsageAccountActivity} a
 * @param {'free'|'local'} tier
 * @param {number} nowMs
 * @param {string|null|undefined} [lang]
 */
function buildActivityRow(a, tier, nowMs, lang) {
  const l = langOf(lang);
  const calls24 = a.calls_measure_24h === 'not_reported' || a.calls_24h == null
    ? msg('usage_top.unknown', undefined, l)
    : msgN('usage_top.calls', a.calls_24h, l);
  const calls7d = a.calls_measure_7d === 'not_reported' || a.calls_7d == null
    ? msg('usage_top.unknown', undefined, l)
    : msgN('usage_top.calls', a.calls_7d, l);
  const lastAct = formatInstant(a.last_activity_at, nowMs, l);
  return {
    tier,
    toolAccountId: a.tool_account_id,
    tierLabel: msg(tier === 'free' ? 'usage_top.tier_free' : 'usage_top.tier_local', undefined, l),
    accountLabel: a.account_label,
    provider: a.provider,
    available: a.available,
    statusLabel: msg(a.available ? 'usage_top.available' : 'usage_top.unavailable', undefined, l),
    activity24h: msg('usage_top.activity_24h', { calls: calls24, sessions: msgN('usage_top.sessions', a.sessions_24h, l) }, l),
    activity7d: msg('usage_top.activity_7d', { calls: calls7d, sessions: msgN('usage_top.sessions', a.sessions_7d, l) }, l),
    lastActivityText: lastAct ? msg('usage_top.last_activity', { when: lastAct }, l) : msg('usage_top.no_activity', undefined, l),
    outsideQuota: true,
    outsideQuotaText: msg('usage.quota_share_outside', {}, l),
  };
}

/**
 * Builds the quotas & tiers block view model from `usage.subscriptions`.
 * Collapsed by default: exposes only paid windows under pressure; when expanded,
 * exposes all paid windows plus free and local accounts.
 * @param {Apiv3UsageSubscriptionsSummary|null|undefined} sub
 * @param {number} [nowMs]
 * @param {string|null|undefined} [lang]
 * @param {boolean} [expanded]
 * @param {Apiv3UsagePaidQuotaEstimate[]} [quotaEstimates]
 * @param {readonly string[]} [unread] the parts of the answer that could not be read
 */
export function buildSubscriptionsModel(sub, nowMs = Date.now(), lang = undefined, expanded = false, quotaEstimates = [], unread = undefined) {
  if (!sub) return null;
  const l = langOf(lang);
  const from = formatShortDayTime(new Date(Date.parse(sub.since)), l);
  const to = formatShortDayTime(new Date(Date.parse(sub.until)), l);
  const paid = (sub.paid || []).map((w) => buildPaidQuotaRow(w, nowMs, l, quotaEstimates, unread));
  const free = (sub.free || []).map((a) => buildActivityRow(a, 'free', nowMs, l));
  const local = (sub.local || []).map((a) => buildActivityRow(a, 'local', nowMs, l));
  const pressurePaid = paid.filter((r) => r.isPressure);
  const isExpanded = Boolean(expanded);
  const hiddenCount = (paid.length - pressurePaid.length) + free.length + local.length;
  const visiblePaid = isExpanded ? paid : pressurePaid;
  const visibleFree = isExpanded ? free : [];
  const visibleLocal = isExpanded ? local : [];
  const allHolding = paid.every((r) => r.isHolding);
  const emptyPressureText = !isExpanded && pressurePaid.length === 0
    ? msg(allHolding ? 'usage_top.quotas_all_hold' : 'usage_top.quotas_no_known_pressure', undefined, l)
    : null;
  const toggleLabel = hiddenCount > 0
    ? (isExpanded
      ? msg('usage_top.quotas_show_less', undefined, l)
      : msgN('usage_top.quotas_show_more', hiddenCount, l))
    : null;
  return {
    title: msg('usage_top.quotas_title', undefined, l),
    period: msg('usage_top.quotas_period', { from, to }, l),
    columns: {
      account: msg('usage_top.col_account', undefined, l),
      used: msg('usage_top.col_used', undefined, l),
      horizon: msg('usage_top.col_horizon', undefined, l),
      reset: msg('usage_top.col_reset', undefined, l),
      reserve: msg('usage_top.col_reserve', undefined, l),
      cache: msg('usage_top.col_cache', undefined, l),
      share: msg('usage_top.col_share', undefined, l),
    },
    expanded: isExpanded,
    hiddenCount,
    emptyPressureText,
    toggleLabel,
    visiblePaid,
    visibleFree,
    visibleLocal,
    paid,
    free,
    local,
  };
}

/**
 * Builds the handoffs & standby view model from `usage.handoffs` (numbers only).
 * @param {Apiv3UsageHandoffsSummary|null|undefined} ho
 * @param {string|null|undefined} [lang]
 */
export function buildHandoffsModel(ho, lang = undefined) {
  if (!ho) return null;
  const l = langOf(lang);
  const from = formatShortDayTime(new Date(Date.parse(ho.since)), l);
  const to = formatShortDayTime(new Date(Date.parse(ho.until)), l);
  const causes = (ho.by_cause || []).map((c) => {
    const total = c.succeeded + c.failed;
    return {
      cause: c.cause,
      label: msg(`usage_top.cause_${c.cause}`, undefined, l),
      ratio: `${formatInteger(c.succeeded, l)} / ${formatInteger(total, l)}`,
      failedText: c.failed > 0 ? msg('usage_top.cause_failed', { n: formatInteger(c.failed, l) }, l) : null,
      medianText: msg('usage_top.cause_median', { dur: formatDurationSeconds(c.median_duration_s, l) }, l),
    };
  });
  const sleep = ho.sleep ? [
    msg('usage_top.sleep_hibernated', { n: formatInteger(ho.sleep.hibernated, l) }, l),
    msg('usage_top.sleep_woken', { n: formatInteger(ho.sleep.woken, l) }, l),
    msg('usage_top.sleep_failed', { n: formatInteger(ho.sleep.wake_failed, l) }, l),
    msg('usage_top.sleep_closed', { n: formatInteger(ho.sleep.closed, l) }, l),
  ] : [];
  return {
    title: msg('usage_top.handoffs_title', undefined, l),
    period: msg('usage_top.handoffs_period', { from, to }, l),
    totalLine: msg('usage_top.handoffs_total', {
      succeeded: formatInteger(ho.succeeded, l),
      failed: formatInteger(ho.failed, l),
      median: formatDurationSeconds(ho.median_duration_s, l),
    }, l),
    causes,
    sleepLabel: msg('usage_top.sleep_label', undefined, l),
    sleepItems: sleep,
  };
}

/**
 * Builds the long-conversation cost view model from `usage.context_cost` (no tuning advice).
 * @param {Apiv3UsageContextCostSummary|null|undefined} cc
 * @param {string|null|undefined} [lang]
 */
export function buildContextCostModel(cc, lang = undefined) {
  if (!cc) return null;
  const l = langOf(lang);
  const from = formatShortDayTime(new Date(Date.parse(cc.since)), l);
  const to = formatShortDayTime(new Date(Date.parse(cc.until)), l);
  const byKey = new Map((cc.buckets || []).map((b) => [b.bucket, b]));
  const ordered = CONTEXT_BUCKET_ORDER.map((k) => byKey.get(k)).filter(Boolean);
  const maxCost = ordered.reduce((m, b) => (b && b.avg_cost_usd != null && b.avg_cost_usd > m ? b.avg_cost_usd : m), 0);
  const buckets = ordered.map((b) => {
    const item = /** @type {NonNullable<typeof b>} */ (b);
    const barPct = maxCost > 0 && item.avg_cost_usd != null ? Math.max(4, Math.round((item.avg_cost_usd / maxCost) * 100)) : 0;
    return {
      bucket: item.bucket,
      label: msg(`usage_top.bucket_${item.bucket}`, undefined, l),
      callsText: msgN('usage_top.calls', item.calls, l),
      costText: formatAvgCallCost(item.avg_cost_usd, l),
      barPct,
    };
  });
  return {
    title: msg('usage_top.ctx_cost_title', undefined, l),
    subtitle: msg('usage_top.ctx_cost_sub', { from, to }, l),
    buckets,
  };
}

export { classifyQuotaCardState, formatGaugeDelta, formatQuotaShareText, formatSessionQuotaShare } from './usage-quota-share-pure.js';
