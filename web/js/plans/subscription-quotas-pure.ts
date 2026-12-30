import { tp } from '../i18n/i18n-pure.ts';
import { awaitsToolConfirmation, quotaLevelTier } from './account-quota-pure.ts';
import { quotaPercent, scopeLabel } from './plan-metering-core-pure.ts';

export type QuotaWindow = import('./plan-metering-core-pure.ts').QuotaWindow;

export type QuotaWindowLike = {
  scope?: string;
  window?: string;
  unit?: string;
  utilization?: number|null;
  resets_at?: string|null;
  quota_key?: string;
  sublimit?: string;
  level?: string|null;
  outdated?: boolean;
};

export type AllowanceLike = {
  quota_key: string;
  state: string;
  used_share?: number|null;
  level?: string|null;
  renews_at?: string|null;
  retry_at?: string|null;
  retry_attempt?: number;
  retry_reason?: string|null;
};

export type QuotaHolder = {
  quotas?: QuotaWindowLike[]|null;
  allowances?: AllowanceLike[]|null;
  availability?: import('./account-quota-pure.ts').SubscriptionAccount['availability'];
};

export type LevelSlotLike = {
  account_id: number;
  quota_key: string;
  rank: number;
  tool: string|null;
  model: string|null;
  effort: string|null;
  source: string;
};

export type QuotaRow = {
  key: string;
  name: string;
  state: string;
  stateLabel: string;
  pct: number|null;
  tier: string;
  resetsAt: string|null;
  retryAt: string|null;
  explanation: string|null;
};

const STATE_KEY = {
  open: 'abonnements.quota_state_open',
  nearly_full: 'abonnements.quota_state_nearly_full',
  exhausted: 'abonnements.quota_state_exhausted',
  paused: 'abonnements.quota_state_paused',
  unmeasured: 'abonnements.quota_state_unmeasured',
};

export function quotaKeyOfWindow(w: QuotaWindowLike|null|undefined): string {
  return String(w?.quota_key ?? '');
}

export function quotaKeysOf(c: QuotaHolder|null|undefined): string[] {
  const keys: string[] = [];
  for (const a of c?.allowances ?? []) {
    if (a && !keys.includes(a.quota_key)) keys.push(a.quota_key);
  }
  if (!keys.length) {
    for (const w of c?.quotas ?? []) {
      const k = quotaKeyOfWindow(w);
      if (!keys.includes(k)) keys.push(k);
    }
  }
  const named = keys.filter((k) => k !== '');
  return named.length ? named : [''];
}

export function isMultiQuota(c: QuotaHolder|null|undefined): boolean {
  return quotaKeysOf(c).length > 1;
}

export function quotaName(key: string): string {
  return scopeLabel(key);
}

export function windowsOfQuota(c: QuotaHolder|null|undefined, key: string): QuotaWindowLike[] {
  const all = c?.quotas ?? [];
  if (!isMultiQuota(c)) return all.slice();
  return all.filter((w) => quotaKeyOfWindow(w) === key);
}

export function allowanceOf(c: QuotaHolder|null|undefined, key: string): AllowanceLike|null {
  return (c?.allowances ?? []).find((a) => a && a.quota_key === key) ?? null;
}

export function quotaRowsOf(c: QuotaHolder|null|undefined, nowMs: number = Date.now()): QuotaRow[] {
  return quotaKeysOf(c).map((key) => {
    const allowance = allowanceOf(c, key);
    const primary = windowsOfQuota(c, key)[0] ?? null;
    const state = allowance?.state ?? (primary ? 'open' : 'unmeasured');
    const pct = allowance
      ? allowance.used_share ?? null
      : (primary && primary.unit !== 'amount' ? quotaPercent((((primary as unknown)) as QuotaWindow)) : null);
    const resetsAt = allowance ? allowance.renews_at ?? null : primary?.resets_at ?? null;
    const past = !!(resetsAt && Date.parse(resetsAt) <= nowMs);
    const tier = past || pct == null || primary?.outdated || awaitsToolConfirmation(c) ? 'inconnue'
      : quotaLevelTier(allowance ? allowance.level : primary?.level);
    return {
      key,
      name: quotaName(key),
      state,
      stateLabel: tp(STATE_KEY[(state as keyof typeof STATE_KEY)] ?? STATE_KEY.open),
      pct,
      tier,
      resetsAt,
      retryAt: allowance?.retry_at ?? null,
      explanation: state === 'unmeasured' ? tp('forfaits.unmeasured_tip') : null,
    };
  });
}

export function levelSlotOf(slots: LevelSlotLike[]|null|undefined, accountId: number, key: string, rank: number): LevelSlotLike|null {
  return (slots ?? []).find((s) => s && s.account_id === accountId && s.quota_key === key && s.rank === rank) ?? null;
}
