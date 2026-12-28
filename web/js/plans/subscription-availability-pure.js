// @ts-check

import { isUnmeasuredConnected } from './account-quota-pure.js';
import { parseIsoTime } from './plan-metering-core-pure.js';

// Lives in account-quota-pure.js so the ribbon orphan filter avoids an import cycle (#942).
export { isUnmeasuredConnected };

/** @typedef {import('./account-quota-pure.js').SubscriptionAccount} SubscriptionAccount */
/** @typedef {import('./account-quota-pure.js').RibbonEntry} RibbonEntry */
/**
 * @typedef {object} AvailabilityVerdict
 * @property {boolean} available
 * @property {boolean} excluded
 * @property {string|null} reason `null` when ready, else the server's reason code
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
 * @param {SubscriptionAccount|SubscriptionAccount[]|null|undefined} cs
 * @returns {string|null}
 */
export function fullReset(cs) {
  /** @type {{ms: number, iso: string}|null} */
  let earliest = null;
  for (const c of Array.isArray(cs) ? cs : (cs ? [cs] : [])) {
    const a = c && c.availability;
    if (!a || a.reason !== 'full' || !a.resets_at) continue;
    const ms = parseIsoTime(a.resets_at);
    if (ms != null && (earliest == null || ms < earliest.ms)) earliest = { ms, iso: a.resets_at };
  }
  return earliest ? earliest.iso : null;
}

/**
 * @param {SubscriptionAccount|null|undefined} c
 * @returns {AvailabilityVerdict}
 */
function accountVerdict(c) {
  const a = c && c.availability;
  if (!a) return { available: false, excluded: true, reason: 'absent' };
  const plain = a.reason === 'ready' || a.reason === 'unmeasured';
  return {
    available: a.available,
    excluded: a.excluded,
    reason: plain ? null : a.reason,
    noMeter: a.reason === 'unmeasured',
  };
}

/**
 * @param {RibbonEntry|null|undefined} item
 * @returns {AvailabilityVerdict}
 */
export function subscriptionAvailable(item) {
  /** @type {SubscriptionAccount[]} */
  const cs = item && Array.isArray(item.cs) && item.cs.length ? item.cs : (item ? [item] : []);
  if (!cs.length) return { available: false, excluded: true, reason: 'absent' };
  const verdicts = cs.map(accountVerdict);
  const availableOne = verdicts.find((v) => v.available && v.reason == null)
    ?? verdicts.find((v) => v.available);
  if (availableOne) return availableOne;
  // A suspended sibling never hides a full or paused one; verdict uses remaining accounts.
  return verdicts.find((v) => !v.excluded) ?? verdicts[0];
}
