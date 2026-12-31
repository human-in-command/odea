import { tn, tp } from '../i18n/i18n-pure.ts';
import { QUOTA_ABSENT_CODES } from '../plans/plan-metering.ts';
import { filterOrphanAccounts, isLocalAccount, QUOTA_RELIABILITY_KEYS } from '../plans/account-quota-pure.ts';
import type { SubscriptionAccount } from '../plans/account-quota-pure.ts';

export type AccountRow = SubscriptionAccount & { zdr?: string | null; supervised?: boolean | null };

export { isLocalAccount };

/**
 * Omit unbound non-suspended orphans when provider has a bound account so duplicate ghost cards do not appear while keeping DB history intact (#942).
 */
export function shownAccounts(accounts: AccountRow[]): AccountRow[] {
  const deduped = filterOrphanAccounts(accounts, { keepUnconnectedSiblings: true });
  if (new Set(deduped.map((c) => c.provider)).size <= 1) return deduped;
  const known = new Set(deduped.filter((c) => c.filling_known !== false).map((c) => c.provider));
  return deduped.filter((c) => known.has(c.provider) || isLocalAccount(c)
    || (c.machines || []).length > 0 || (c.installations || []).length > 0
    || (c.quotas || []).length > 0 || c.suspended === true || c.credential_custody === 'odea_managed');
}

export function quotaUnmeasured(c: AccountRow | null | undefined): boolean {
  const unread = c?.properties ? c.properties.remainder === 'not_readable' : c?.filling_known === false;
  return !!c && unread && (c.quotas || []).length === 0;
}

export function machineReadFailed(m: { error_code?: string | null; error?: string | null } | null | undefined): boolean {
  return !!m && !!(m.error_code || m.error) && !QUOTA_ABSENT_CODES.has(m.error_code || '');
}

export function accountMarkToggles(c: AccountRow | null | undefined) {
  const account = c?.label || c?.provider_label || c?.provider || '';
  const zdr = c?.zdr === 'yes' ? 'yes' : 'no';
  const supervised = c?.supervised === true;
  const state = tp(`machines.zdr_mark_${zdr}`);
  const cssClass = (on: boolean): string => (on ? 'cp-mark on' : 'cp-mark');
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
const RELIABILITY: Record<string, string> = QUOTA_RELIABILITY_KEYS;
export const reliability = (f: string): string => (RELIABILITY[f] ? tp(RELIABILITY[f]) : f);

const MACHINE_STATE: Record<string, string> = { detected: 'machines.inv_to_confirm', confirmed: 'machines.inv_confirmed', excluded: 'machines.inv_excluded' };
export const machineState = (e: string): string => (MACHINE_STATE[e] ? tp(MACHINE_STATE[e]) : e);

export function subscriptionsSubtitle({ comptes: accounts = 0, fournisseurs: providers = 0 } = {}) {
  if (!accounts) return tp('abonnements.none');
  return [tn('abonnements.accounts', accounts), tn('abonnements.providers', providers)].join(' · ');
}
