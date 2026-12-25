// @ts-check

/** @typedef {import('./account-quota-pure.js').RibbonEntry} RibbonEntry */
/** @typedef {import('./account-quota-pure.js').UsageBucket} UsageBucket */
/** @typedef {import('./account-quota-pure.js').SubscriptionAccount} SubscriptionAccount */

import { tp } from '../i18n/i18n-pure.js';
import { compactTokens } from './plan-metering-ribbon-pure.js';
import { formatInteger } from '../core/formats-pure.js';
import { localAccountStatus } from './subscription-models-pure.js';
import {
  mainScopeFullReset,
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
  const verdict = subscriptionAvailable(item, nowMs);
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
  } else if (verdict.reason === 'retry') {
    state = 'refusing'; tone = 'warn'; stateText = tp('forfaits.state_refusing');
    const retry = item && item.retry && item.retry.active ? item.retry : null;
    whenText = retry ? retry.label ?? null : null;
  } else if (verdict.reason === 'full') {
    state = 'full'; tone = 'blocked'; stateText = tp('forfaits.state_full');
    whenIso = mainScopeFullReset(cs, nowMs);
  } else if (item && item.local) {
    tone = item.state || 'open';
    stateText = item.localLabel || tp('forfaits.state_available');
    if ((item.slotsMax ?? 0) > 0 && item.slotsCompact) stateText += ` · ${item.slotsCompact}`;
  }
  // Out-of-service accounts carry no volume line; missing figures never show as zero (#911).
  const volume = verdict.excluded ? null : volumeLine(item && item.usage24h);
  const metered = !verdict.excluded && !(item && item.local) && providerHasMeter(cs);
  return { state, tone, stateText, whenIso, whenText, volume, metered };
}
