// @ts-check
/*
 * Odea v2 — usage-quota-share-pure.js:
 * Pure formatting and state classification helpers for estimated quota shares,
 * margins, and session quota attribution. DOM-free.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3BillingTier} Apiv3BillingTier */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsagePaidQuotaEstimate} Apiv3UsagePaidQuotaEstimate */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3QuotaEstimateState} Apiv3QuotaEstimateState */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsagePaidQuotaWindow} Apiv3UsagePaidQuotaWindow */

import { currentAppLanguage, normalizeLanguage, translate } from '../i18n/i18n-pure.js';
import { formatInteger, formatPercent, formatShortDayDateTime, formatTokensShort } from '../core/formats-pure.js';

/** @param {string|null|undefined} [lang] @returns {'fr'|'en'} */
function langOf(lang) {
  return normalizeLanguage(lang || currentAppLanguage()) || 'en';
}

/**
 * @param {string} key
 * @param {Record<string, string|number>} vars
 * @param {'fr'|'en'} lang
 * @returns {string}
 */
function msg(key, vars, lang) {
  return translate(lang, key, vars);
}

/**
 * Formats a decimal number with 1 fraction digit using the locale separator.
 * @param {number} n
 * @param {'fr'|'en'} lang
 * @returns {string}
 */
function formatOneDecimal(n, lang) {
  const fixed = n.toFixed(1);
  return lang === 'fr' ? fixed.replace('.', ',') : fixed;
}

/**
 * Formats the 24 h gauge variation (rise) of a paid subscription.
 * @param {number|null|undefined} deltaPct
 * @param {'fr'|'en'} lang
 * @returns {string}
 */
export function formatGaugeDelta(deltaPct, lang) {
  const l = lang;
  if (deltaPct == null || !Number.isFinite(deltaPct)) return '';
  const n = formatOneDecimal(deltaPct, l);
  return msg('usage.quota_gauge_delta', { n }, l);
}

/**
 * Formats an estimated quota share with its margin and measurement count.
 * Closed states:
 * - outside_quota (free/local): "outside quota" / "hors quota"
 * - insufficient_gauge | no_session_measures (or 0 measurements / missing share): "share unknown" / "part inconnue"
 * - measured with < 3 measurements or missing margin: "margin unknown (N meas.)" / "marge inconnue (N mes.)"
 * - measured with >= 3 measurements & margin: "~X.X ± Y.Y pts (N meas.)" / "~X,X ± Y,Y pts (N mes.)"
 * - any other combination: "" (no number)
 * @param {Pick<Apiv3UsagePaidQuotaEstimate, 'status'|'measure_count'|'estimated_share_pct'|'error_margin_pct'>|null|undefined} est
 * @param {string|null|undefined} [lang]
 * @param {{ billingTier?: Apiv3BillingTier }} [opts]
 * @returns {string}
 */
export function formatQuotaShareText(est, lang = undefined, opts = undefined) {
  const l = langOf(lang);
  if (opts?.billingTier === 'free' || opts?.billingTier === 'local') {
    return msg('usage.quota_share_outside', {}, l);
  }
  if (!est) return '';
  if (est.status === 'insufficient_gauge' || est.status === 'no_session_measures') {
    return msg('usage.quota_share_no_reading', {}, l);
  }
  if (est.status !== 'measured') {
    return '';
  }
  const count = typeof est.measure_count === 'number' && Number.isFinite(est.measure_count)
    ? Math.max(0, Math.round(est.measure_count))
    : 0;
  if (count === 0 || est.estimated_share_pct == null || !Number.isFinite(est.estimated_share_pct)) {
    return msg('usage.quota_share_no_reading', {}, l);
  }
  if (count < 3 || est.error_margin_pct == null || !Number.isFinite(est.error_margin_pct)) {
    return msg('usage.quota_share_no_margin', { n: count }, l);
  }
  return msg('usage.quota_share_measured', {
    share: formatOneDecimal(est.estimated_share_pct, l),
    margin: formatOneDecimal(est.error_margin_pct, l),
    n: count,
  }, l);
}

/**
 * Classifies a subscription card's quota state into a closed set of states.
 * Priority: outside_quota -> exhausted -> idle -> no_reading -> no_margin -> measured -> unknown.
 * @param {Apiv3UsagePaidQuotaEstimate|null|undefined} est
 * @param {{ billingTier?: Apiv3BillingTier, exhausted?: boolean, idle?: boolean }|null|undefined} [acct]
 * @param {string|null|undefined} [lang]
 */
export function classifyQuotaCardState(est, acct = undefined, lang = undefined) {
  const l = langOf(lang);
  const tier = acct?.billingTier;
  if (tier === 'free' || tier === 'local') {
    return {
      state: /** @type {const} */ ('outside_quota'),
      shareText: formatQuotaShareText(null, l, { billingTier: tier }),
      marginExceedsShare: false,
      exhausted: false,
      idle: false,
      outsideQuota: true,
    };
  }
  const exhausted = Boolean(acct?.exhausted);
  const idle = Boolean(acct?.idle);
  const count = est && typeof est.measure_count === 'number' && Number.isFinite(est.measure_count)
    ? Math.max(0, Math.round(est.measure_count))
    : 0;
  const shareText = est ? formatQuotaShareText(est, l) : '';
  const hasShare = Boolean(est && est.estimated_share_pct != null && Number.isFinite(est.estimated_share_pct));
  const hasMargin = Boolean(est && est.error_margin_pct != null && Number.isFinite(est.error_margin_pct));
  const marginExceedsShare = Boolean(
    est && est.status === 'measured' && count >= 3 && hasShare && hasMargin
    && /** @type {number} */ (est.error_margin_pct) > /** @type {number} */ (est.estimated_share_pct)
  );
  let state = /** @type {'measured'|'no_margin'|'no_reading'|'exhausted'|'idle'|'unknown'} */ ('unknown');
  if (exhausted) {
    state = 'exhausted';
  } else if (idle) {
    state = 'idle';
  } else if (est && (est.status === 'insufficient_gauge' || est.status === 'no_session_measures' || count === 0 || !hasShare)) {
    state = 'no_reading';
  } else if (est && est.status === 'measured' && hasShare && (count < 3 || !hasMargin)) {
    state = 'no_margin';
  } else if (est && est.status === 'measured' && count >= 3 && hasShare && hasMargin) {
    state = 'measured';
  }
  return {
    state,
    shareText,
    marginExceedsShare,
    exhausted,
    idle,
    outsideQuota: false,
  };
}

/**
 * Builds the quota detail drawer view model from a paid estimate, completed by its
 * paid window when provided (saturation horizon, remaining reserve).
 * Returns null when no estimate exists: no drawer, no guessed number (strict ground truth).
 * Line keys form a closed list: state, share, gauge_delta, measures, unpriced, unsplit,
 * horizon, reserve.
 * @param {Apiv3UsagePaidQuotaEstimate|null|undefined} est
 * @param {Apiv3UsagePaidQuotaWindow|null|undefined} [win]
 * @param {string|null|undefined} [lang]
 * @returns {{ lines: { key: string, label: string, value: string }[] } | null}
 */
export function buildQuotaDetailModel(est, win = undefined, lang = undefined) {
  const l = langOf(lang);
  if (!est) return null;
  /** @type {{ key: string, label: string, value: string }[]} */
  const lines = [];
  lines.push({
    key: 'state',
    label: msg('usage.quota_detail_state', {}, l),
    value: msg(`usage.quota_state_${est.status}`, {}, l),
  });
  const shareText = formatQuotaShareText(est, l);
  if (shareText) {
    lines.push({ key: 'share', label: msg('usage.quota_detail_share', {}, l), value: shareText });
  }
  const deltaText = formatGaugeDelta(est.gauge_delta_pct, l);
  if (deltaText) {
    lines.push({ key: 'gauge_delta', label: msg('usage.quota_detail_delta', {}, l), value: deltaText });
  }
  lines.push({
    key: 'measures',
    label: msg('usage.quota_detail_measures', {}, l),
    value: msg('usage.quota_detail_measures_v', {
      readings: formatInteger(est.gauge_readings, l),
      sessions: formatInteger(est.session_measures, l),
    }, l),
  });
  if (est.unpriced_share != null && Number.isFinite(est.unpriced_share)) {
    lines.push({ key: 'unpriced', label: msg('usage.quota_detail_unpriced', {}, l), value: formatPercent(est.unpriced_share, 1, l) });
  }
  if (est.unsplit_share != null && Number.isFinite(est.unsplit_share)) {
    lines.push({ key: 'unsplit', label: msg('usage.quota_detail_unsplit', {}, l), value: formatPercent(est.unsplit_share, 1, l) });
  }
  if (win) {
    const earliest = win.full_earliest ? Date.parse(win.full_earliest) : NaN;
    const latest = win.full_latest ? Date.parse(win.full_latest) : NaN;
    if (Number.isFinite(earliest)) {
      const from = formatShortDayDateTime(new Date(earliest), l);
      const value = Number.isFinite(latest) && latest !== earliest
        ? msg('usage.quota_detail_horizon_range', { from, to: formatShortDayDateTime(new Date(latest), l) }, l)
        : from;
      lines.push({ key: 'horizon', label: msg('usage.quota_detail_horizon', {}, l), value });
    }
    if (win.reserve) {
      const parts = [];
      if (win.reserve.tokens != null && Number.isFinite(win.reserve.tokens)) parts.push(formatTokensShort(win.reserve.tokens, l));
      if (win.reserve.calls_measure === 'measured' && win.reserve.calls != null) {
        parts.push(msg('usage_top.calls_n', { n: formatInteger(win.reserve.calls, l) }, l));
      }
      if (parts.length > 0) {
        lines.push({ key: 'reserve', label: msg('usage.quota_detail_reserve', {}, l), value: parts.join(' · ') });
      }
    }
  }
  return { lines };
}

/**
 * Formats a session's quota share for the sessions list 7th cell and detail view.
 * @param {number|null|undefined} sharePct
 * @param {number|null|undefined} marginPct
 * @param {string|null|undefined} billingTier
 * @param {string|null|undefined} [lang]
 * @returns {string}
 */
export function formatSessionQuotaShare(sharePct, marginPct, billingTier, lang = undefined) {
  const l = langOf(lang);
  if (billingTier === 'free') return msg('usage.quota_share_free', {}, l);
  if (billingTier === 'local') return msg('usage.quota_share_local', {}, l);
  if (sharePct == null || !Number.isFinite(sharePct)) return '—';
  const share = formatOneDecimal(sharePct, l);
  if (marginPct != null && Number.isFinite(marginPct)) {
    return msg('usage.quota_share_session', { share, margin: formatOneDecimal(marginPct, l) }, l);
  }
  return msg('usage.quota_share_session_no_margin', { share }, l);
}

/**
 * Builds the session quota attribution block of the session detail. Shown only for a
 * paid session with a known share: free and local sessions, and sessions without a share,
 * get no block (null), so no number is guessed (strict ground truth).
 * @param {number|null|undefined} sharePct
 * @param {number|null|undefined} marginPct
 * @param {string|null|undefined} billingTier
 * @param {string|null|undefined} [lang]
 * @returns {{ shareText: string, marginExceedsShare: boolean, note: string } | null}
 */
export function buildSessionQuotaModel(sharePct, marginPct, billingTier, lang = undefined) {
  const l = langOf(lang);
  if (billingTier === 'free' || billingTier === 'local') return null;
  if (sharePct == null || !Number.isFinite(sharePct)) return null;
  return {
    shareText: formatSessionQuotaShare(sharePct, marginPct, billingTier, l),
    marginExceedsShare: marginPct != null && Number.isFinite(marginPct) && marginPct > sharePct,
    note: msg('usage.quota_session_note', {}, l),
  };
}
