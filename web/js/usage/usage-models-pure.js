// @ts-check
/*
 * Odea — usage-models-pure.js: view-model of the comparison of models by launch
 * level (#836). Facts only: the server's order is kept. DOM-free.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/usage/models'>} UsageModelsResponse */
/** @typedef {NonNullable<UsageModelsResponse['paid']>[number]} UsageModelRow */

import { translate } from '../i18n/i18n-pure.js';
import { formatInteger } from '../core/formats-pure.js';
import { exploreLevelLabel } from './usage-explore-pure.js';
import { formatDurationSeconds } from './usage-top-pure.js';
import { formatQuotaShareText } from './usage-quota-share-pure.js';

/**
 * The route of the period the Usage screen shows.
 * @param {{ window: string, from?: string|null, to?: string|null }} filter
 * @returns {string}
 */
export function buildUsageModelsUrl(filter) {
  const p = new URLSearchParams();
  if (filter.window === 'custom' && filter.from && filter.to) {
    p.set('from', filter.from);
    p.set('to', filter.to);
  } else {
    p.set('window', filter.window === 'custom' ? '24h' : filter.window);
  }
  return `/api/v3/ui/usage/models?${p.toString()}`;
}

/** @param {number|null|undefined} n @param {'fr'|'en'} lang @returns {string} */
function figure(n, lang) {
  return n == null ? '—' : formatInteger(Math.round(n), lang);
}

/** @param {UsageModelRow} row @param {'fr'|'en'} lang @returns {string} */
function shareText(row, lang) {
  if (row.billing_tier !== 'paid') return formatQuotaShareText(null, lang, { billingTier: row.billing_tier });
  if (row.median_share_pct == null) return '—';
  return formatQuotaShareText({
    status: 'measured',
    measure_count: row.measure_count ?? 0,
    estimated_share_pct: row.median_share_pct,
    error_margin_pct: row.median_margin_pct,
  }, lang);
}

/** @param {UsageModelRow} row @param {'fr'|'en'} lang */
function rowModel(row, lang) {
  const plan = row.billing_tier === 'paid'
    ? [row.account_label || row.provider, row.window].filter(Boolean).join(' · ')
    : translate(lang, `usage.models_tier_${row.billing_tier}`);
  const duration = row.median_duration_s == null ? '—' : formatDurationSeconds(row.median_duration_s, lang);
  const handoffs = row.average_handoffs == null
    ? '—'
    : (lang === 'fr' ? row.average_handoffs.toFixed(1).replace('.', ',') : row.average_handoffs.toFixed(1));
  return {
    level: row.level ? exploreLevelLabel(row.level, lang) : '—',
    model: row.model,
    plan,
    launches: formatInteger(row.launches, lang),
    tooFew: !row.enough,
    share: shareText(row, lang),
    requests: figure(row.median_requests, lang),
    duration,
    handoffs,
    ranOut: formatInteger(row.ran_out, lang),
    incidents: formatInteger(row.incidents, lang),
  };
}

/**
 * Paid rows first, then the free and local ones; the notes say what is missing
 * and why. Null without a response: nothing is shown that was not read.
 * @param {UsageModelsResponse|null|undefined} res
 * @param {'fr'|'en'} lang
 */
export function buildUsageModelsTable(res, lang) {
  if (!res) return null;
  const rows = [...(res.paid ?? []), ...(res.unshared ?? [])].map((r) => rowModel(r, lang));
  /** @type {string[]} */
  const notes = [];
  if (rows.some((r) => r.tooFew)) notes.push(translate(lang, 'usage.models_too_few', { n: res.min_launches }));
  if (res.unknown_share > 0) notes.push(translate(lang, 'usage.models_unknown_share', { n: res.unknown_share }));
  if (res.mixed_plans > 0) notes.push(translate(lang, 'usage.models_mixed_plans', { n: res.mixed_plans }));
  return { rows, notes };
}
