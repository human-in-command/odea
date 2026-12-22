// @ts-check
/*
 * Odea v2 — usage-quota-share-pure.js:
 * Pure formatting and state classification helpers for estimated quota shares,
 * margins, and session quota attribution. DOM-free.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3BillingTier} Apiv3BillingTier */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsagePaidQuotaEstimate} Apiv3UsagePaidQuotaEstimate */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3QuotaEstimateState} Apiv3QuotaEstimateState */

import { currentAppLanguage, normalizeLanguage, translate } from '../i18n/i18n-pure.js';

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
 * @param {Apiv3UsagePaidQuotaEstimate|null|undefined} est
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
