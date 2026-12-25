// @ts-check

import { isLocalAccount, isUnmeasuredConnected } from './account-quota-pure.js';
import { localAccountStatus } from './subscription-models-pure.js';
import {
  mainScope,
  measureLast,
  normalizeScope,
  parseIsoTime,
  quotaPercent,
} from './plan-metering-core-pure.js';

// Lives in account-quota-pure.js so the ribbon orphan filter avoids an import cycle (#942).
export { isUnmeasuredConnected };

/** @typedef {import('./account-quota-pure.js').SubscriptionAccount} SubscriptionAccount */
/** @typedef {import('./account-quota-pure.js').RibbonEntry} RibbonEntry */
/** @typedef {import('../../../tests/front/types/api.js').QuotaWindow} QuotaWindow */

/**
 * @typedef {object} AvailabilityVerdict
 * @property {boolean} available
 * @property {boolean} excluded
 * @property {string|null} reason
 * @property {number} [retryUntil]
 * @property {boolean} [noMeter]
 */

/**
 * @param {SubscriptionAccount[]|null|undefined} cs
 * @returns {boolean}
 */
export function providerHasMeter(cs) {
  return (Array.isArray(cs) ? cs : []).some((c) =>
    (c && Array.isArray(c.quotas) ? c.quotas : []).some((q) => q && q.source !== 'out_of_credit'));
}

/**
 * @param {SubscriptionAccount|null|undefined} c
 * @param {number} nowMs
 * @returns {number|null}
 */
function runningRetryAt(c, nowMs) {
  const t = parseIsoTime(c && c.retry_at);
  return t != null && t > nowMs ? t : null;
}

/**
 * @param {SubscriptionAccount|null|undefined} c
 * @returns {QuotaWindow[]}
 */
function mainScopeWindows(c) {
  if (!c) return [];
  const account = /** @type {import('../../../tests/front/types/api.js').QuotaAccount} */ (c);
  const rows = measureLast([account]);
  if (!rows.length) return [];
  const wanted = mainScope([account]);
  const primary = rows.filter((q) => normalizeScope(q.scope) === wanted);
  return primary.length ? primary : rows;
}

// A used share never decreases before reset, regardless of reading age.
/**
 * @param {QuotaWindow} q
 * @param {number} nowMs
 * @returns {boolean}
 */
function isFullRunningWindow(q, nowMs) {
  const pct = quotaPercent(q);
  if (pct == null || pct < 100) return false;
  const r = parseIsoTime(q.resets_at);
  return r != null && r > nowMs;
}

/**
 * @param {SubscriptionAccount} c
 * @param {number} nowMs
 * @returns {boolean}
 */
function mainScopeFull(c, nowMs) {
  return mainScopeWindows(c).some((q) => isFullRunningWindow(q, nowMs));
}

/**
 * @param {SubscriptionAccount|SubscriptionAccount[]|null|undefined} cs
 * @param {number} [nowMs]
 * @returns {string|null}
 */
export function mainScopeFullReset(cs, nowMs = Date.now()) {
  /** @type {{ms: number, iso: string|null|undefined}|null} */
  let earliest = null;
  for (const c of Array.isArray(cs) ? cs : (cs ? [cs] : [])) {
    for (const q of mainScopeWindows(c)) {
      if (!isFullRunningWindow(q, nowMs)) continue;
      const r = parseIsoTime(q.resets_at);
      if (r != null && (earliest == null || r < earliest.ms)) earliest = { ms: r, iso: q.resets_at };
    }
  }
  return earliest ? earliest.iso ?? null : null;
}

/**
 * @param {SubscriptionAccount|null|undefined} c
 * @param {number} nowMs
 * @returns {AvailabilityVerdict}
 */
function accountVerdict(c, nowMs) {
  if (!c) return { available: false, excluded: true, reason: 'absent' };
  if (c.suspended === true) return { available: false, excluded: true, reason: 'suspended' };
  if (isLocalAccount(c)) {
    const st = localAccountStatus(c);
    return st && st.state !== 'offline'
      ? { available: true, excluded: false, reason: null }
      : { available: false, excluded: true, reason: 'offline' };
  }
  const quotas = Array.isArray(c.quotas) ? c.quotas : [];
  const retryUntil = runningRetryAt(c, nowMs);
  if (!quotas.length || !providerHasMeter([c])) {
    if (!isUnmeasuredConnected([c])) return { available: false, excluded: true, reason: 'unconnected' };
    return retryUntil != null
      ? { available: false, excluded: false, reason: 'retry', retryUntil }
      : { available: true, excluded: false, reason: null, noMeter: true };
  }
  if (retryUntil != null) return { available: false, excluded: false, reason: 'retry', retryUntil };
  if (mainScopeFull(c, nowMs)) return { available: false, excluded: false, reason: 'full' };
  return { available: true, excluded: false, reason: null };
}

/**
 * @param {RibbonEntry|null|undefined} item
 * @param {number} [nowMs]
 * @returns {AvailabilityVerdict}
 */
export function subscriptionAvailable(item, nowMs = Date.now()) {
  /** @type {SubscriptionAccount[]} */
  const cs = item && Array.isArray(item.cs) && item.cs.length ? item.cs : (item ? [item] : []);
  if (!cs.length) return { available: false, excluded: true, reason: 'absent' };
  const verdicts = cs.map((c) => accountVerdict(c, nowMs));
  const availableOne = verdicts.find((v) => v.available);
  if (availableOne) {
    return { available: true, excluded: false, reason: null, noMeter: Boolean(availableOne.noMeter) };
  }
  // A suspended sibling never hides a full or paused one; verdict uses remaining accounts.
  if (verdicts.every((v) => v.excluded)) return verdicts.find((v) => v.excluded) ?? verdicts[0];
  return verdicts.find((v) => !v.excluded) ?? verdicts[0];
}
