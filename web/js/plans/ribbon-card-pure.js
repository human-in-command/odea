// @ts-check

/** @typedef {import('./account-quota-pure.js').RibbonEntry} RibbonEntry */
/** @typedef {import('./account-quota-pure.js').UsageBucket} UsageBucket */
/** @typedef {import('./account-quota-pure.js').SubscriptionAccount} SubscriptionAccount */

import { tp } from '../i18n/i18n-pure.js';
import { compactTokens } from './plan-metering-ribbon-pure.js';
import { normalizeScope, quotaDisplay, scopeLabel } from './plan-metering-core-pure.js';
import { shortDueDate } from '../participants/model-selection-pure.js';
import { formatInteger } from '../core/formats-pure.js';
import { localAccountStatus } from './subscription-models-pure.js';
import {
  fullReset,
  providerHasMeter,
  subscriptionAvailable,
} from './subscription-availability-pure.js';


/**
 * @param {RibbonEntry|null|undefined} item
 * @returns {SubscriptionAccount[]}
 */
function entryAccounts(item) {
  return item && Array.isArray(item.cs) && item.cs.length ? item.cs : (item ? [item] : []);
}

/**
 * @typedef {{quota_key?: string|null, state?: string|null, used_share?: number|null, renews_at?: string|null, retry_at?: string|null}} AllowanceView
 * @typedef {{key: string, label: string, short: string, state: string, tone: string, stateText: string, valueText: string, foldedValue: string, gaugePct: number, tip: string|null}} QuotaRow
 */

/** @type {Record<string, number>} */
const ALLOWANCE_SEVERITY = { paused: 0, exhausted: 1, nearly_full: 2, open: 3, unmeasured: 4 };
/** @type {Record<string, string>} */
const ALLOWANCE_TONE = { paused: 'warn', exhausted: 'blocked', nearly_full: 'warm', open: 'open', unmeasured: 'stale' };
/** @type {Record<string, string>} */
const ALLOWANCE_TEXT = {
  paused: 'forfaits.state_refusing',
  exhausted: 'forfaits.state_full',
  nearly_full: 'forfaits.state_nearly_full',
  open: 'forfaits.state_available',
  unmeasured: 'forfaits.cause_quota_unmeasured_short',
};

/**
 * @param {string|null|undefined} iso
 * @param {number} nowMs
 * @returns {string|null}
 */
function compactWhen(iso, nowMs) {
  const s = shortDueDate(iso, nowMs);
  return s ? s.replace(/\u00a0/g, '') : null;
}

/**
 * @param {string} state
 * @param {AllowanceView} a
 * @param {number} nowMs
 * @returns {{base: string, wait: string|null}}
 */
function quotaValue(state, a, nowMs) {
  const stateText = tp(ALLOWANCE_TEXT[state] || ALLOWANCE_TEXT.unmeasured);
  if (state === 'paused') return { base: stateText, wait: compactWhen(a.retry_at, nowMs) };
  if (state === 'exhausted') return { base: stateText, wait: compactWhen(a.renews_at, nowMs) };
  if (state === 'unmeasured' || a.used_share == null || !Number.isFinite(Number(a.used_share))) {
    return { base: stateText, wait: null };
  }
  const base = quotaDisplay(/** @type {import('../../../tests/front/types/api.js').QuotaWindow} */ ({ unit: 'percent', utilization: Number(a.used_share) }), { style: 'tight' }).main;
  return { base, wait: null };
}

/**
 * @param {RibbonEntry|null|undefined} item
 * @param {number} [nowMs]
 * @returns {QuotaRow[]}
 */
export function declaredQuotaRows(item, nowMs = Date.now()) {
  /** @type {Map<string, AllowanceView>} */
  const worst = new Map();
  for (const c of entryAccounts(item)) {
    const allowances = /** @type {AllowanceView[]} */ (/** @type {{allowances?: AllowanceView[]|null}} */ (c).allowances || []);
    for (const a of allowances) {
      const key = normalizeScope(a && a.quota_key);
      if (!key) continue;
      const cur = worst.get(key);
      const rank = ALLOWANCE_SEVERITY[String(a.state || '')] ?? ALLOWANCE_SEVERITY.unmeasured;
      const curRank = cur ? (ALLOWANCE_SEVERITY[String(cur.state || '')] ?? ALLOWANCE_SEVERITY.unmeasured) : Infinity;
      if (rank < curRank) worst.set(key, a);
    }
  }
  if (worst.size < 2) return [];
  return [...worst.entries()].map(([key, a]) => {
    const state = String(a.state || 'unmeasured');
    const share = a.used_share == null ? null : Number(a.used_share);
    let gaugePct = 0;
    if (state === 'exhausted' || state === 'paused') gaugePct = share != null && Number.isFinite(share) ? share : 100;
    else if (share != null && Number.isFinite(share)) gaugePct = share;
    gaugePct = Math.max(0, Math.min(100, gaugePct));
    const label = scopeLabel(key);
    const value = quotaValue(state, a, nowMs);
    return {
      key,
      label,
      short: label.length <= 8 ? label : (scopeLabel(key, { short: true }) || label),
      state,
      tone: ALLOWANCE_TONE[state] || 'stale',
      stateText: tp(ALLOWANCE_TEXT[state] || ALLOWANCE_TEXT.unmeasured),
      valueText: value.wait ? `${value.base} ↻ ${value.wait}` : value.base,
      foldedValue: value.base,
      gaugePct,
      tip: state === 'unmeasured' ? tp('forfaits.unmeasured_tip') : null,
    };
  });
}

/**
 * @param {UsageBucket|null|undefined} usage
 * @param {{sessions?: boolean}} [opts]
 * @returns {string|null}
 */
export function volumeLine(usage, { sessions = false } = {}) {
  if (!usage || typeof usage !== 'object') return null;
  if (usage.unreadable) return tp('unread.value');
  const tokens = Number(usage.tokens) || 0;
  const requests = Number(usage.requests) || 0;
  const sess = Number(usage.sessions) || 0;
  const parts = [];
  if (tokens > 0) parts.push(compactTokens(tokens));
  if (requests > 0) parts.push(`${formatInteger(requests)} ${tp('forfaits.unit_req')}`);
  if (sessions && sess > 0) parts.push(`${formatInteger(sess)} ${tp('forfaits.unit_sess')}`);
  return parts.length ? parts.join(' · ') : tp('forfaits.no_activity');
}

/**
 * @typedef {{state: string, tone: string, stateText: string, whenIso: string|null, whenText: string|null, volume: string|null, metered: boolean}} RibbonCardModel
 */

/**
 * @param {RibbonEntry|null|undefined} item
 * @param {number} [nowMs]
 * @returns {RibbonCardModel}
 */
export function ribbonCardModel(item, nowMs = Date.now()) {
  const cs = entryAccounts(item);
  const verdict = subscriptionAvailable(item);
  let state = 'available';
  let tone = 'open';
  let stateText = tp('forfaits.state_available');
  let whenIso = null;
  let whenText = null;
  if (verdict.reason === 'suspended') {
    state = 'suspended'; tone = 'stale'; stateText = tp('forfaits.suspended_tag');
  } else if (verdict.reason === 'unconnected') {
    state = 'unconnected'; tone = 'stale'; stateText = tp('forfaits.unconnected_tag');
  } else if (verdict.reason === 'offline') {
    state = 'offline'; tone = 'stale'; stateText = tp('abonnements.local_offline');
  } else if (verdict.reason === 'paused') {
    state = 'refusing'; tone = 'warn'; stateText = tp('forfaits.state_refusing');
    const retry = item && item.retry && item.retry.active ? item.retry : null;
    whenText = retry ? retry.label ?? null : null;
  } else if (verdict.reason === 'full') {
    state = 'full'; tone = 'blocked'; stateText = tp('forfaits.state_full');
    whenIso = fullReset(cs);
  } else if (verdict.reason === 'nearly_full') {
    state = 'nearly_full'; tone = 'warm'; stateText = tp('forfaits.state_nearly_full');
  } else if (item && item.local) {
    if (verdict.reason === 'busy') state = 'busy';
    tone = item.state || 'open';
    stateText = item.localLabel || tp('forfaits.state_available');
    if ((item.slotsMax ?? 0) > 0 && item.slotsCompact) stateText += ` · ${item.slotsCompact}`;
  }
  // Out-of-service accounts carry no volume line; missing figures never show as zero (#911).
  const volume = verdict.excluded ? null : volumeLine(item && item.usage24h);
  const metered = !verdict.excluded && !(item && item.local) && providerHasMeter(cs);
  return { state, tone, stateText, whenIso, whenText, volume, metered };
}
