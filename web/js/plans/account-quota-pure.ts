export type SubscriptionAccount = {
  id?: number|null;
  provider?: string;
  provider_label?: string|null;
  label?: string|null;
  type?: string;
  billing_tier?: string|null;
  billing_tier_override?: string|null;
  effective_billing_tier?: string|null;
  detected_billing_tier?: string|null;
  plan?: string|null;
  preferred_tool?: string|null;
  consumption?: import('./key-consumption-pure.ts').KeyConsumption|null;
  suspended?: boolean;
  manual_only?: boolean;
  credential_custody?: import('../../../tests/front/types/api.generated.js').Apiv3CredentialCustody|null;
  backup?: boolean;
  filling_known?: boolean;
  auto_pick?: boolean;
  retry_at?: string|null;
  retry_attempt?: number|null;
  active_sessions?: number|null;
  retry_reason?: string|null;
  primary_scope?: string|null;
  stable_identifier?: boolean;
  local_to?: string|null;
  attach_suggestion?: {target_id: number, matched_scope?: string, matched_window?: string}|null;
  attached?: Array<{machine: string, set_at: string, set_by: string}>;
  quota_readable?: import('../../../tests/front/types/api.generated.js').Apiv3QuotaReadable|null;
  usage_24h?: UsageBucket|null;
  usage_7d?: UsageBucket|null;
  idle_sessions?: number|null;
  local_bindings?: Array<{tool_account_id?: number|null, max_slots?: number|null, available_slots?: number|null, status?: string|null, available?: boolean, warm?: boolean}>;
  machines?: Array<Partial<import('../../../tests/front/types/api.generated.js').UiQuotaMachineItem> & {tools?: string[]|null}>;
  installations?: Array<{id?: number|null, tool?: string|null, tool_account_id?: number|null, accounts?: Array<{tool_account_id?: number|null, max_slots?: number|null, available_slots?: number|null, status?: string|null, available?: boolean, warm?: boolean}>}>;
  quotas?: Array<import('./plan-metering-core-pure.ts').QuotaWindow & {source?: string|null}>;
  availability?: {available: boolean, excluded: boolean, reason: string, retry_at?: string|null, resets_at?: string|null}|null;
  allowances?: Array<{quota_key: string, state: string, retry_at?: string|null, retry_attempt?: number, retry_reason?: string|null}>|null;
};

export type UsageBucket = {
  tokens?: number|null;
  input?: number|null;
  output?: number|null;
  cache_read?: number|null;
  cache_write?: number|null;
  requests?: number|null;
  sessions?: number|null;
  daily?: number[];
  requests_measure?: string;
  unreadable?: boolean;
};

export type RibbonEntry = SubscriptionAccount & {
  name: string,
  cs?: SubscriptionAccount[],
  local?: boolean,
  localLabel?: string,
  state?: string,
  slotsMax?: number,
  slotsCompact?: string,
  usage24h?: UsageBucket|null,
  retry?: {active?: boolean, label?: string, remainingMs?: number, duree?: string}|null,
  bare?: boolean,
  billingTier?: string,
  tokens7d?: number,
  bindingPct?: number|null,
  localState?: string,
  slotsUsed?: number,
  summary?: string,
  tip?: string,
  unmeasured?: boolean,
  unconnected?: boolean,
  manualOnly?: boolean,
  longPct?: number|null,
  longState?: string,
  longWindow?: import('./plan-metering-core-pure.ts').QuotaWindow|null,
};

import { providerName } from '../core/tools.ts';

export function stableSnapshot(value: unknown): string {
  const seen: WeakSet<object> = new WeakSet();
  function clean(v: unknown): unknown {
    if (v === null || v === undefined) return null;
    if (typeof v !== 'object') return v;
    if (seen.has(v)) return '[Circular]';
    seen.add(v);
    if (Array.isArray(v)) return v.map(clean);
    const out: Record<string, unknown> = {};
    const record = (v as Record<string, unknown>);
    for (const k of Object.keys(record).sort()) out[k] = clean(record[k]);
    return out;
  }
  return JSON.stringify(clean(value));
}

export function isLocalAccount(account: SubscriptionAccount|null|undefined): boolean {
  return !!account && (account.type === 'local' || account.billing_tier === 'local');
}

const BLOCKING_CONN_ERROR_CODES = new Set(['auth_failed', 'no_machine', 'unauthenticated', 'not_connected']);

/** Legacy fixtures omitting machines stay backward-compatible (true). */
export function isUnmeasuredConnected(csOrAccount: object|object[]|null|undefined): boolean {
  const list = Array.isArray(csOrAccount) ? csOrAccount : (csOrAccount ? [csOrAccount] : []);
  if (!list.length) return false;
  if (list.some((c) => c && c.credential_custody === 'odea_managed'
    && (c.machine_access || []).some((a: {state?: string}) => a.state === 'ready'))) return true;
  const hasMachinesField = list.some((c) => c && Array.isArray(c.machines));
  if (!hasMachinesField) return true;
  for (const c of list) {
    if (!c || !Array.isArray(c.machines)) continue;
    for (const m of c.machines) {
      if (!m || typeof m !== 'object') continue;
      const st = String(m.state || '').trim().toLowerCase();
      if (st === 'excluded' || st === 'absent' || st === 'removed') continue;
      const errCode = String(m.error_code || '').trim().toLowerCase();
      if (BLOCKING_CONN_ERROR_CODES.has(errCode)) continue;
      return true;
    }
  }
  return false;
}

function accountHasMeter(account: SubscriptionAccount|null|undefined): boolean {
  const rows: Array<import('./plan-metering-core-pure.ts').QuotaWindow & {source?: string|null}> = account && Array.isArray(account.quotas) ? account.quotas : [];
  return rows.some((q) => q && q.source !== 'out_of_credit');
}

export type OrphanFilterOptions = {
  keepUnconnectedSiblings?: boolean;
};

/** Drop unbound/unconnected ghosts when provider has a real account; Subscriptions keeps them (#942). */
export function filterOrphanAccounts(accounts: SubscriptionAccount[]|null|undefined, { keepUnconnectedSiblings = false }: OrphanFilterOptions = {}): SubscriptionAccount[] {
  const all = Array.isArray(accounts) ? accounts : [];
  const boundProviders = new Set(all.filter((c) => c && c.suspended !== true
    && ((c.machines || []).length > 0 || (c.installations || []).length > 0)).map((c) => c.provider));
  const bound = boundProviders.size
    ? all.filter((c) => !(c && boundProviders.has(c.provider) && c.suspended !== true && c.credential_custody !== 'odea_managed'
      && (c.machines || []).length === 0 && (c.installations || []).length === 0))
    : all;
  if (keepUnconnectedSiblings) return bound;
  const ghost = (c: SubscriptionAccount): boolean => !!c && c.suspended !== true && !isLocalAccount(c)
    && !isUnmeasuredConnected([c]) && !accountHasMeter(c);
  const living = (c: SubscriptionAccount): boolean => !!c && c.suspended !== true && (isUnmeasuredConnected([c]) || accountHasMeter(c));
  const connectedProviders = new Set(bound.filter(living).map((c) => c.provider));
  if (!connectedProviders.size) return bound;
  return bound.filter((c) => !(ghost(c) && connectedProviders.has(c.provider)));
}

function labelStartsWithProvider(label: string|null|undefined, providerLabel: string|null|undefined): boolean {
  if (!label || !providerLabel) return false;
  const lowLabel = label.toLowerCase();
  const lowProvider = providerLabel.toLowerCase();
  if (!lowLabel.startsWith(lowProvider)) return false;
  if (lowLabel.length === lowProvider.length) return true;
  return /^[\s(·\-/:–—]/.test(lowLabel.slice(lowProvider.length));
}

function labelledAccountName(account: SubscriptionAccount, duplicates: SubscriptionAccount[]): string {
  const provider = String(account.provider || '').toLowerCase();
  const knownProvider = providerName(provider);
  let name = isLocalAccount(account)
    ? account.label || account.provider_label || account.provider || ''
    : knownProvider !== provider ? knownProvider
      : account.provider_label || account.label || account.provider || '';
  name = String(name || '').trim();
  const label = String(account.label || '').trim();
  if (duplicates.length > 1 && label && !isLocalAccount(account)) {
    return labelStartsWithProvider(label, name) ? label : `${name} · ${label}`;
  }
  return name;
}

function accountMachineNames(account: SubscriptionAccount): string[] {
  const names = account.local_to ? [account.local_to] : (account.machines || []).map((m) => m && m.machine);
  return [...new Set(names.filter((n): n is string => !!n))].sort();
}

function homonymSuffix(account: SubscriptionAccount, twins: SubscriptionAccount[]): string {
  const group = [account, ...twins].map(accountMachineNames);
  const [own, ...others] = group.map((names) => {
    const distinct = names.filter((n) => !group.every((g) => g.includes(n)));
    return (distinct.length ? distinct : names).join(', ');
  });
  if (own && !others.includes(own)) return own;
  return account.id == null ? '' : `#${account.id}`;
}

export function canonicalAccountName(account: SubscriptionAccount|null|undefined, all: SubscriptionAccount[] = []): string {
  if (!account) return '';
  // Disambiguate even hidden siblings: Subscriptions shows duplicates the ribbon hides (#942).
  const visible = filterOrphanAccounts(all, { keepUnconnectedSiblings: true });
  const duplicates = visible.filter((c) => c && c.provider === account.provider);
  const name = labelledAccountName(account, duplicates);
  const twins = duplicates.filter((c) => c !== account && (c.id == null || c.id !== account.id)
    && labelledAccountName(c, duplicates) === name);
  const suffix = twins.length ? homonymSuffix(account, twins) : '';
  return suffix ? `${name} · ${suffix}` : name;
}

export function awaitsToolConfirmation(account: Pick<SubscriptionAccount, 'availability'>|null|undefined): boolean {
  return account?.availability?.reason === 'tool_unconfirmed';
}

const LEVELS = ['open', 'warm', 'warn', 'blocked'];

export function quotaLevelTier(level: string|null|undefined): string {
  return level === 'warn' || level === 'blocked' ? 'haut' : level === 'warm' ? 'moyen' : 'bas';
}

export function worstLevel(levels: Array<string|null|undefined>): string {
  return LEVELS[Math.max(0, ...levels.map((l) => LEVELS.indexOf(l || '')))];
}

export const QUOTA_WINDOW_KEYS = Object.freeze({
  '5h': 'machines.window_5h', day: 'machines.window_day', jour: 'machines.window_day',
  week: 'machines.week', semaine: 'machines.week', cycle: 'machines.month', month: 'machines.month',
  credit: 'machines.window_credit', credit_day: 'machines.window_credit_day',
  credit_week: 'machines.window_credit_week', credit_month: 'machines.window_credit_month',
});
export const QUOTA_RELIABILITY_KEYS = Object.freeze({
  official: 'machines.reliability_official', observed: 'machines.reliability_observed',
  assumed: 'machines.reliability_assumed',
});

/** Clamp fractional scroll and treat sub-pixel remainders as settled (no phantom edge overflow). */
export function ribbonOverflowState({ scrollLeft, scrollWidth, clientWidth }: {scrollLeft?: number, scrollWidth?: number, clientWidth?: number} = {}): {canScrollLeft: boolean, canScrollRight: boolean, overflows: boolean} {
  const num = (v: unknown): number => (Number.isFinite(Number(v)) && Number(v) > 0 ? Number(v) : 0);
  const maxScroll = Math.max(0, num(scrollWidth) - num(clientWidth));
  const rawLeft = Number(scrollLeft);
  const left = Number.isFinite(rawLeft) ? Math.min(Math.max(rawLeft, 0), maxScroll) : 0;
  const eps = 0.5;
  return {
    canScrollLeft: left > eps,
    canScrollRight: maxScroll - left > eps,
    overflows: maxScroll > eps,
  };
}

// Plan label is free text and never decides the tier.
function subscriptionTier(account: SubscriptionAccount|null|undefined): string {
  if (!account) return 'paid';
  if (isLocalAccount(account)) return 'local';
  const declared = [account.billing_tier_override, account.effective_billing_tier,
    account.billing_tier, account.detected_billing_tier]
    .map((v) => String(v || '').trim().toLowerCase()).find((v) => v === 'free' || v === 'paid');
  if (declared) return declared;
  return 'paid';
}

function subscriptionGroup(account: SubscriptionAccount|null|undefined): number {
  if (!account) return 2;
  if (account.suspended === true) return 5;
  if (account.manual_only === true) return 4;
  if (account.backup === true) return 3;
  const rank = (({ local: 0, free: 1, paid: 2 }) as Record<string, number>);
  return rank[subscriptionTier(account)] ?? 2;
}

export function orderSubscriptionAccounts(accounts: SubscriptionAccount[]|null|undefined): SubscriptionAccount[] {
  const all = Array.isArray(accounts) ? accounts : [];
  const byId = (a: SubscriptionAccount|null|undefined, b: SubscriptionAccount|null|undefined): number => {
    if (a?.id == null && b?.id == null) return 0;
    if (a?.id == null) return 1;
    if (b?.id == null) return -1;
    const [x, y]: [number|string, number|string] = [(a.id as number|string), (b.id as number|string)];
    if (typeof x === 'number' && typeof y === 'number') return x - y;
    return String(x).localeCompare(String(y));
  };
  return all
    .map((account, index) => ({ account, index }))
    .sort((p, q) => subscriptionGroup(p.account) - subscriptionGroup(q.account)
      || canonicalAccountName(p.account, all).localeCompare(canonicalAccountName(q.account, all))
      || byId(p.account, q.account)
      || p.index - q.index)
    .map(({ account }) => account);
}

function isUnmeasuredFree(account: SubscriptionAccount|null|undefined): boolean {
  return !!account && !isLocalAccount(account) && subscriptionTier(account) === 'free' && account.type !== 'api'
    && account.filling_known === false && (account.quotas || []).length === 0;
}

export function accountArbitrationMode(account: SubscriptionAccount|null|undefined): string {
  if (!account || account.suspended === true) return !account ? 'manual' : 'suspended';
  if (account.manual_only === true) return 'manual';
  if (isUnmeasuredFree(account) && account.auto_pick !== true) return 'manual';
  return 'auto';
}

/** Clear blockers first (resume, unmark manual, then opt in). */
export function arbitrationModeSteps(account: SubscriptionAccount|null|undefined, targetMode: string): Array<{kind: string, body: object}> {
  if (!account || !['auto', 'manual', 'suspended'].includes(targetMode)) return [];
  if (accountArbitrationMode(account) === targetMode) return [];
  const steps = [];
  if (targetMode === 'suspended') return [{ kind: 'suspended', body: { suspended: true } }];
  if (account.suspended === true) steps.push({ kind: 'suspended', body: { suspended: false } });
  if (targetMode === 'manual') {
    if (isUnmeasuredFree(account)) {
      if (account.auto_pick === true) steps.push({ kind: 'auto_pick', body: { auto_pick: false } });
    } else if (account.manual_only !== true) {
      steps.push({ kind: 'manual_only', body: { manual_only: true } });
    }
    return steps;
  }
  if (account.manual_only === true) steps.push({ kind: 'manual_only', body: { manual_only: false } });
  if (isUnmeasuredFree(account) && account.auto_pick !== true) {
    steps.push({ kind: 'auto_pick', body: { auto_pick: true } });
  }
  return steps;
}
