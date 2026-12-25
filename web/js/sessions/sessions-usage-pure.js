// @ts-check

/**
 * @typedef {import('./session-row-pure.js').SessionLine} SessionLine
 * @typedef {import('../../../tests/front/types/api.js').BillingTier} BillingTier
 */

import { tp } from '../i18n/i18n-pure.js';

/** @param {SessionLine|null|undefined} s @returns {string} */
export function sessionAccountKey(s) { return (s && (s.account_label || s.provider)) || ''; }

/** @param {SessionLine|null|undefined} s @returns {number|null} */
export function sessionUsageTokens(s) {
  const u = s && s.usage;
  if (!u) return null;
  if (typeof u.tokens === 'number') return u.tokens;
  return (u.input || 0) + (u.output || 0) + (u.cache_read || 0) + (u.cache_write || 0) || null;
}

// Server-computed API equivalent, never a bill; independent of usage-pure.js.
/** @param {SessionLine|null|undefined} s @returns {number|null} */
export function sessionEstimatedCost(s) {
  const u = s && s.usage;
  if (!u) return null;
  return typeof u.estimated_cost_usd === 'number' && Number.isFinite(u.estimated_cost_usd)
    ? u.estimated_cost_usd
    : null;
}

/** @param {number|null|undefined} n @returns {string|null} */
export function usageTokensText(n) {
  if (n == null) return null;
  if (n >= 1e6) return `${(n / 1e6).toFixed(n >= 1e7 ? 0 : 1)} M`;
  if (n >= 1e3) return `${Math.round(n / 1e3)} k`;
  return String(n);
}

/** @param {number|null|undefined} c @returns {string|null} */
export function usageCostText(c) {
  if (c === 0) return '$0';
  return c == null ? null : `~$${c >= 100 ? Math.round(c) : c.toFixed(2)}`;
}

/** @param {SessionLine|null|undefined} s @returns {string|null} */
export function sessionUsageText(s) {
  return [usageTokensText(sessionUsageTokens(s)), usageCostText(sessionEstimatedCost(s))]
    .filter(Boolean).join(' · ') || null;
}

/** @param {SessionLine|null|undefined} s @returns {string|null} */
export function sessionUsageTitle(s) {
  const u = s && s.usage;
  if (!u) return null;
  return tp('ss.usage_tip', {
    in: usageTokensText(u.input) || '0', out: usageTokensText(u.output) || '0',
    cr: usageTokensText(u.cache_read) || '0', cw: usageTokensText(u.cache_write) || '0',
    req: u.requests != null ? u.requests : '—',
  });
}

export const SESSION_PERIODS = [['24h', 'ss.period_24h'], ['7d', 'ss.period_7d'], ['30d', 'ss.period_30d']];

// Cumulative buckets (24h <= 7d <= 30d); empty filter already shows all sessions.
/** @param {SessionLine|null|undefined} s @param {number} nowMs @returns {string[]} */
export function sessionPeriods(s, nowMs) {
  const at = Date.parse((s && (s.ended_at || s.last_seen_at || s.started_at)) || '');
  if (!Number.isFinite(at)) return [];
  const h = (nowMs - at) / 3600e3;
  if (h <= 24) return ['24h', '7d', '30d'];
  if (h <= 24 * 7) return ['7d', '30d'];
  if (h <= 24 * 30) return ['30d'];
  return [];
}
