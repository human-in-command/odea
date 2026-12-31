export type RibbonEntry = import('./account-quota-pure.ts').RibbonEntry;
export type UsageBucket = import('./account-quota-pure.ts').UsageBucket;
export type SubscriptionAccount = import('./account-quota-pure.ts').SubscriptionAccount;

import { headerCostText } from './key-consumption-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { compactTokens } from './plan-metering-ribbon-pure.ts';
import { normalizeScope, quotaDisplay, scopeLabel } from './plan-metering-core-pure.ts';
import { shortDueDate } from '../participants/model-selection-pure.ts';
import { formatInteger } from '../core/formats-pure.ts';
import { type localAccountStatus } from './subscription-models-pure.ts';
import {
  fullReset,
  providerHasMeter,
  subscriptionAvailable,
} from './subscription-availability-pure.ts';


function entryAccounts(item: RibbonEntry|null|undefined): SubscriptionAccount[] {
  return item && Array.isArray(item.cs) && item.cs.length ? item.cs : (item ? [item] : []);
}

export type AllowanceView = {quota_key?: string|null, state?: string|null, used_share?: number|null, renews_at?: string|null, retry_at?: string|null};
export type QuotaRow = {key: string, label: string, short: string, state: string, tone: string, stateText: string, valueText: string, foldedValue: string, gaugePct: number, tip: string|null};

const ALLOWANCE_SEVERITY: Record<string, number> = { paused: 0, exhausted: 1, nearly_full: 2, open: 3, unmeasured: 4 };
const ALLOWANCE_TONE: Record<string, string> = { paused: 'warn', exhausted: 'blocked', nearly_full: 'warm', open: 'open', unmeasured: 'stale' };
const ALLOWANCE_TEXT: Record<string, string> = {
  paused: 'forfaits.state_refusing',
  exhausted: 'forfaits.state_full',
  nearly_full: 'forfaits.state_nearly_full',
  open: 'forfaits.state_available',
  unmeasured: 'forfaits.cause_quota_unmeasured_short',
};

function compactWhen(iso: string|null|undefined, nowMs: number): string|null {
  const s = shortDueDate(iso, nowMs);
  return s ? s.replace(/\u00a0/g, '') : null;
}

function quotaValue(state: string, a: AllowanceView, nowMs: number): {base: string, wait: string|null} {
  const stateText = tp(ALLOWANCE_TEXT[state] || ALLOWANCE_TEXT.unmeasured);
  if (state === 'paused') return { base: stateText, wait: compactWhen(a.retry_at, nowMs) };
  if (state === 'exhausted') return { base: stateText, wait: compactWhen(a.renews_at, nowMs) };
  if (state === 'unmeasured' || a.used_share == null || !Number.isFinite(Number(a.used_share))) {
    return { base: stateText, wait: null };
  }
  const base = quotaDisplay((({ unit: 'percent' as const, utilization: Number(a.used_share) }) as import('./plan-metering-core-pure.ts').QuotaWindow), { style: 'tight' }).main;
  return { base, wait: null };
}

export function declaredQuotaRows(item: RibbonEntry|null|undefined, nowMs: number = Date.now()): QuotaRow[] {
  if (subscriptionAvailable(item).reason === 'tool_unconfirmed') return [];
  const worst: Map<string, AllowanceView> = new Map();
  for (const c of entryAccounts(item)) {
    const allowances = (((c as {allowances?: AllowanceView[]|null}).allowances || []) as AllowanceView[]);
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

export function volumeLine(usage: UsageBucket|null|undefined, { sessions = false }: {sessions?: boolean} = {}): string|null {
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

export type RibbonCardModel = {state: string, tone: string, stateText: string, whenIso: string|null, whenText: string|null, volume: string|null, metered: boolean, cost: string|null};

export function ribbonCardModel(item: RibbonEntry|null|undefined, nowMs: number = Date.now()): RibbonCardModel {
  const cs = entryAccounts(item);
  const verdict = subscriptionAvailable(item);
  let state = 'available';
  let tone = 'open';
  let stateText = tp('forfaits.state_available');
  let whenIso = null;
  let whenText = null;
  if (verdict.reason === 'suspended') {
    state = 'suspended'; tone = 'stale'; stateText = tp('forfaits.suspended_tag');
  } else if (verdict.reason === 'key_unusable') {
    state = 'key_unusable'; tone = 'stale'; stateText = tp('forfaits.key_unusable_tag');
  } else if (verdict.reason === 'unconnected') {
    state = 'unconnected'; tone = 'stale'; stateText = tp('forfaits.unconnected_tag');
  } else if (verdict.reason === 'tool_unconfirmed') {
    state = 'tool_unconfirmed'; tone = 'stale'; stateText = tp('forfaits.tool_unconfirmed_tag');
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
  const cost = headerCostText(cs);
  return { state, tone, stateText, whenIso, whenText, volume, metered, cost };
}
