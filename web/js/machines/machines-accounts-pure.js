// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';
import { QUOTA_ABSENT_CODES } from '../plans/plan-metering.js';
import { filterOrphanAccounts, isLocalAccount, QUOTA_RELIABILITY_KEYS } from '../plans/account-quota-pure.js';

/**
 * @typedef {import('../plans/account-quota-pure.js').SubscriptionAccount & {zdr?: string | null, supervised?: boolean | null}} AccountRow
 */

export { isLocalAccount };

/**
 * Omit unbound non-suspended orphans when provider has a bound account so duplicate ghost cards do not appear while keeping DB history intact (#942).
 * @param {AccountRow[]} accounts @returns {AccountRow[]}
 */
export function shownAccounts(accounts) {
  const deduped = filterOrphanAccounts(accounts, { keepUnconnectedSiblings: true });
  if (new Set(deduped.map((c) => c.provider)).size <= 1) return deduped;
  const known = new Set(deduped.filter((c) => c.filling_known !== false).map((c) => c.provider));
  return deduped.filter((c) => known.has(c.provider) || isLocalAccount(c)
    || (c.machines || []).length > 0 || (c.installations || []).length > 0
    || (c.quotas || []).length > 0 || c.suspended === true);
}

/** @param {AccountRow | null | undefined} c @returns {boolean} */
export function quotaUnmeasured(c) {
  return !!c && c.filling_known === false && (c.quotas || []).length === 0;
}

/**
 * @param {{error_code?: string | null, error?: string | null} | null | undefined} m
 * @returns {boolean}
 */
export function machineReadFailed(m) {
  return !!m && !!(m.error_code || m.error) && !QUOTA_ABSENT_CODES.has(m.error_code || '');
}

/** @param {AccountRow | null | undefined} c */
export function accountMarkToggles(c) {
  const account = c?.label || c?.provider_label || c?.provider || '';
  const zdr = c?.zdr === 'yes' ? 'yes' : 'no';
  const supervised = c?.supervised === true;
  const state = tp(`machines.zdr_mark_${zdr}`);
  /** @param {boolean} on @returns {string} */
  const cssClass = (on) => (on ? 'cp-mark on' : 'cp-mark');
  return {
    zdrState: zdr,
    zdrTip: tp('machines.zdr_mark_tip', { etat: state }),
    zdr: ['yes', 'no'].map((value) => ({
      on: zdr === value,
      noopWhenOn: true,
      label: tp(`machines.${value}_word`),
      ariaLabel: tp('machines.zdr_mark_aria', { compte: account, valeur: tp(`machines.${value}_word`) }),
      cssClass: cssClass(zdr === value),
      body: { zdr: value },
    })),
    supervised: {
      on: supervised,
      label: `${supervised ? '✓' : '+'} ${tp('machines.supervised')}`,
      ariaLabel: tp('machines.supervised_aria', { compte: account }),
      tip: tp('machines.supervised_tip'),
      cssClass: cssClass(supervised),
      body: { supervised: !supervised },
    },
  };
}

// Tables carry keys translated at use (tp): interface language can change after module load.
/** @type {Record<string, string>} */
const RELIABILITY = QUOTA_RELIABILITY_KEYS;
/** @param {string} f @returns {string} */
export const reliability = (f) => (RELIABILITY[f] ? tp(RELIABILITY[f]) : f);

/** @type {Record<string, string>} */
const MACHINE_STATE = { detected: 'machines.inv_to_confirm', confirmed: 'machines.inv_confirmed', excluded: 'machines.inv_excluded' };
/** @param {string} e @returns {string} */
export const machineState = (e) => (MACHINE_STATE[e] ? tp(MACHINE_STATE[e]) : e);

export function subscriptionsSubtitle({ comptes: accounts = 0, fournisseurs: providers = 0 } = {}) {
  if (!accounts) return tp('abonnements.none');
  return [tn('abonnements.accounts', accounts), tn('abonnements.providers', providers)].join(' · ');
}
