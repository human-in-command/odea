import { tp } from '../i18n/i18n-pure.ts';
import { formatDecimal, formatInteger, formatPercent } from '../core/formats-pure.ts';
import { localAccountStatus } from './subscription-models-pure.ts';
import { canonicalAccountName, filterOrphanAccounts, isExplicitOnlyAccount, isLocalAccount } from './account-quota-pure.ts';
import { isUnmeasuredConnected, providerHasMeter, subscriptionAvailable } from './subscription-availability-pure.ts';
export type SubscriptionAccount = import('./account-quota-pure.ts').SubscriptionAccount;
export type RibbonEntry = import('./account-quota-pure.ts').RibbonEntry;
export type UsageBucket = import('./account-quota-pure.ts').UsageBucket;
export type QuotaWindow = import('./plan-metering-core-pure.ts').QuotaWindow;
export type KeyValueStore = {getItem: (key: string) => string|null, setItem: (key: string, value: string) => void};

import {
  normalizeScope,
  parseIsoTime,
  quotaOrderValue,
  quotaRequestCount,
  windowLengthRank,
} from './plan-metering-core-pure.ts';

export const PLANS_FOLDED_KEY = 'odea.plans.folded';
export const PLANS_GROUP_FOLDED_KEY = 'odea.plans.groups.folded';
export const BILLING_TIER_ORDER = Object.freeze(['local', 'free', 'paid']);
const BILLING_TIER_KEY: Record<string, string> = {
  local: 'forfaits.tier_local',
  free: 'forfaits.tier_free',
  paid: 'forfaits.tier_paid',
};
const LOCAL_STATE_TIER: Record<string, string> = { ready: 'open', cold: 'warm', busy: 'warn', offline: 'stale' };
const LOCAL_STATE_RANK: Record<string, number> = { ready: 0, cold: 1, busy: 2, offline: 3 };

export function ribbonDisplayName(c: SubscriptionAccount, all: SubscriptionAccount[] = []): string {
  return canonicalAccountName(c, all);
}

/** Ribbon starts folded: only a saved '0' gives false. */
export function readPlansFolded(storage: KeyValueStore|null|undefined): boolean {
  if (!storage || typeof storage.getItem !== 'function') return true;
  try {
    return storage.getItem(PLANS_FOLDED_KEY) !== '0';
  } catch (e) {
    return true;
  }
}

export function writePlansFolded(storage: KeyValueStore|null|undefined, folded: boolean): boolean {
  if (!storage || typeof storage.setItem !== 'function') return false;
  try {
    storage.setItem(PLANS_FOLDED_KEY, folded ? '1' : '0');
    return true;
  } catch (e) {
    return false;
  }
}

export function readFoldedGroups(storage: KeyValueStore|null|undefined): Set<string> {
  const out = new Set<string>();
  if (!storage || typeof storage.getItem !== 'function') return out;
  try {
    const raw = storage.getItem(PLANS_GROUP_FOLDED_KEY);
    if (!raw) return out;
    const list = JSON.parse(raw);
    if (!Array.isArray(list)) return out;
    for (const item of list) {
      const k = String(item || '').trim().toLowerCase();
      if (BILLING_TIER_ORDER.includes(k)) out.add(k);
    }
  } catch (e) { /* ignore malformed storage */ }
  return out;
}

export function writeFoldedGroups(storage: KeyValueStore|null|undefined, groups: Iterable<string>|null|undefined): boolean {
  if (!storage || typeof storage.setItem !== 'function') return false;
  try {
    const clean = [...(groups || [])]
      .map((k) => String(k || '').trim().toLowerCase())
      .filter((k) => BILLING_TIER_ORDER.includes(k))
      .sort();
    storage.setItem(PLANS_GROUP_FOLDED_KEY, JSON.stringify([...new Set(clean)]));
    return true;
  } catch (e) {
    return false;
  }
}

export function compactTokens(n: number|string|null|undefined): string {
  const v = Number(n);
  if (!Number.isFinite(v) || v <= 0) return '0';
  if (v >= 1e9) return `${formatDecimal(v / 1e9, v >= 10e9 ? 1 : 2)} Md`;
  if (v >= 1e6) return `${formatDecimal(v / 1e6, v >= 100e6 ? 0 : 1)} M`;
  if (v >= 1e3) return `${formatDecimal(v / 1e3, v >= 100e3 ? 0 : 1)} k`;
  return formatInteger(Math.round(v));
}

export function retryCountdown(retryAt: string|null|undefined, nowMs: number = Date.now()): {active: boolean, remainingMs: number, minutes: number, duree: string, label: string}|null {
  const target = parseIsoTime(retryAt);
  if (target == null || target <= nowMs) return null;
  const remainingMs = target - nowMs;
  const mins = Math.max(1, Math.ceil(remainingMs / 60000));
  const duration = mins >= 60
    ? `${Math.floor(mins / 60)} h${mins % 60 ? ` ${mins % 60}` : ''}`
    : `${mins} min`;
  // Beyond a day the clock hour alone would mislead, so keep the duration.
  const pad = (n: number): string => String(n).padStart(2, '0');
  const at = new Date(target);
  const timeStr = `${pad(at.getHours())}:${pad(at.getMinutes())}`;
  return {
    active: true,
    remainingMs,
    minutes: mins,
    duree: duration,
    label: mins >= 60 && mins <= 24 * 60 ? tp('forfaits.retry_around', { heure: timeStr }) : tp('forfaits.retry_in', { duree: duration }),
  };
}

function sumUsageObj(accounts: SubscriptionAccount[], field: 'usage_24h'|'usage_7d'): UsageBucket|null {
  let found = false;
  let tokens = 0;
  let input = 0;
  let output = 0;
  let cacheRead = 0;
  let cacheWrite = 0;
  let requests = 0;
  let sessions = 0;
  let daily: number[]|null = null;
  for (const c of accounts) {
    const u = c && c[field];
    if (!u || typeof u !== 'object') continue;
    found = true;
    if (u.requests_measure === 'unreadable') return { unreadable: true };
    tokens += Number(u.tokens) || 0;
    input += Number(u.input) || 0;
    output += Number(u.output) || 0;
    cacheRead += Number(u.cache_read) || 0;
    cacheWrite += Number(u.cache_write) || 0;
    requests += Number(u.requests) || 0;
    sessions += Number(u.sessions) || 0;
    if (Array.isArray(u.daily) && u.daily.length) {
      if (!daily) daily = new Array(u.daily.length).fill(0);
      for (let i = 0; i < Math.min(daily.length, u.daily.length); i++) {
        daily[i] += Number(u.daily[i]) || 0;
      }
    }
  }
  if (!found) return null;
  return {
    tokens,
    input,
    output,
    cache_read: cacheRead,
    cache_write: cacheWrite,
    requests,
    sessions,
    ...(daily ? { daily } : {}),
  };
}

export function accountLiveUsage(csOrAccount: SubscriptionAccount|SubscriptionAccount[]|null|undefined, nowMs: number = Date.now()): {usage24h: UsageBucket|null, usage7d: UsageBucket|null, retry: ({active: boolean, remainingMs: number, minutes: number, duree: string, label: string, attempt: number, reason: string|null})|null} {
  const list: SubscriptionAccount[] = Array.isArray(csOrAccount) ? csOrAccount : (csOrAccount ? [csOrAccount] : []);
  const usage24h = sumUsageObj(list, 'usage_24h');
  const usage7d = sumUsageObj(list, 'usage_7d');
  let retry: ReturnType<typeof accountLiveUsage>['retry'] = null;
  for (const c of list) {
    if (!c || !c.retry_at) continue;
    const r = retryCountdown(c.retry_at, nowMs);
    if (r && (!retry || r.remainingMs < retry.remainingMs)) {
      retry = { ...r, attempt: Number(c.retry_attempt) || 0, reason: c.retry_reason || null };
    }
  }
  return { usage24h, usage7d, retry };
}

/** Secondary pools never inflate the group summary (#910). */
export function ribbonGroupSummary(items: RibbonEntry[]|null|undefined) {
  const list: RibbonEntry[] = Array.isArray(items) ? items : [];
  let measuredCount = 0;
  let pctSum = 0;
  let saturatedCount = 0;
  let warnCount = 0;
  let warmCount = 0;
  let unmeasuredActiveCount = 0;
  let unmeasuredRetryCount = 0;
  let tokens24h = 0;
  let requests24h = 0;
  let total = 0;
  let availableCount = 0;
  const excluded: Array<{name: string, reason: string|null}> = [];
  for (const item of list) {
    if (!item) continue;
    const verdict = subscriptionAvailable(item);
    if (verdict.excluded) {
      excluded.push({ name: item.name || item.provider || '', reason: verdict.reason });
      continue;
    }
    total += 1;
    if (verdict.available) availableCount += 1;
    if (item.usage24h) {
      tokens24h += Number(item.usage24h.tokens) || 0;
      requests24h += Number(item.usage24h.requests) || 0;
    }
    if (item.unmeasured) {
      if (item.manualOnly) continue;
      if (item.retry && item.retry.active) {
        unmeasuredRetryCount += 1;
      } else {
        unmeasuredActiveCount += 1;
      }
      continue;
    }
    if (item.local || item.longPct == null || !Number.isFinite(item.longPct)) continue;
    // Elapsed reset carries no signal: never let a stale 100% gauge drive the group red.
    if (item.longState === 'stale') continue;
    measuredCount += 1;
    const clamped = Math.max(0, Math.min(100, Number(item.longPct)));
    pctSum += clamped;
    if (item.longState === 'blocked') saturatedCount += 1;
    if (item.longState === 'blocked' || item.longState === 'warn') warnCount += 1;
    if (item.longState === 'blocked' || item.longState === 'warn' || item.longState === 'warm') warmCount += 1;
  }
  const avgPct = measuredCount > 0 ? Math.round(pctSum / measuredCount) : null;
  let tier = 'open';
  if (measuredCount === 0) {
    if (availableCount > 0 || tokens24h > 0 || requests24h > 0) tier = 'open';
    else if (unmeasuredRetryCount > 0) tier = 'warn';
    else tier = 'stale';
  } else if (saturatedCount === measuredCount) {
    tier = unmeasuredActiveCount > 0 ? 'warn' : 'blocked';
  } else if (saturatedCount > 0 || warnCount === measuredCount) {
    tier = 'warn';
  } else if (warmCount === measuredCount) {
    tier = 'warm';
  }
  return {
    total,
    availableCount,
    excluded,
    measuredCount,
    avgPct,
    saturatedCount,
    unmeasuredActiveCount,
    tier,
    tokens24h,
    requests24h,
  };
}

export function weeklyTokenTotal(tokens: number[]|null|undefined): number {
  if (!Array.isArray(tokens) || !tokens.length) return 0;
  let sum = 0;
  for (const v of tokens) {
    if (Number.isFinite(v) && v > 0) sum += v;
  }
  return sum;
}

function accountBillingTier(c: SubscriptionAccount|null|undefined): string {
  if (!c) return 'paid';
  const tier = String(c.billing_tier || '').trim().toLowerCase();
  if (isLocalAccount(c)) return 'local';
  if (tier === 'free') return 'free';
  if (tier === 'paid') return 'paid';
  return 'paid';
}

export function providerBillingTier(cs: SubscriptionAccount[]|null|undefined): string {
  if (!Array.isArray(cs) || !cs.length) return 'paid';
  const tiers = cs.map(accountBillingTier);
  if (tiers.includes('local')) return 'local';
  if (tiers.every((t) => t === 'free')) return 'free';
  return 'paid';
}

export function ribbonTierLabel(tier: string|null|undefined): string {
  const key = BILLING_TIER_KEY[String(tier || '').trim().toLowerCase()] || BILLING_TIER_KEY.paid;
  return tp(key);
}

export function isBackupProvider(cs: SubscriptionAccount[]|null|undefined): boolean {
  if (!Array.isArray(cs) || !cs.length) return false;
  return cs.some((c) => c && c.backup === true);
}

export function isManualOnlyProvider(cs: SubscriptionAccount[]|null|undefined, manualOnlyIds: Set<number|string>|null = null): boolean {
  if (!Array.isArray(cs) || !cs.length) return false;
  const ids = cs.map((c) => c && c.id).filter((id) => id != null);
  if (manualOnlyIds && typeof manualOnlyIds.has === 'function'
      && ids.some((id) => manualOnlyIds.has(id))) {
    return true;
  }
  return cs.some((c) => c && (c.manual_only === true || isExplicitOnlyAccount(c)));
}

export function isSuspendedProvider(cs: SubscriptionAccount[]|null|undefined): boolean {
  if (!Array.isArray(cs) || !cs.length) return false;
  return cs.every((c) => c && c.suspended === true);
}

export const ribbonAccounts = filterOrphanAccounts;

export function ribbonKeepsAccount(c: SubscriptionAccount|null|undefined): boolean {
  if (!c || c.suspended === true) return false;
  return (c.quotas || []).length > 0
    || (c.machines || []).length > 0
    || (c.installations || []).length > 0;
}

export function bareLocalEntry(cs: SubscriptionAccount[]|null|undefined, name: string, manualOnlyIds: Set<number|string>|null = null): RibbonEntry|null {
  if (!Array.isArray(cs) || !cs.length || isSuspendedProvider(cs)) return null;
  if (cs.some((c) => c && (c.quotas || []).length > 0)) return null;
  if (providerBillingTier(cs) !== 'local') return null;
  const statuses = cs.flatMap((c) => {
    const status = localAccountStatus(c);
    return status ? [status] : [];
  });
  if (!statuses.length) return null;
  const primary = statuses.reduce((best, s) =>
    ((LOCAL_STATE_RANK[s.state] ?? 9) < (LOCAL_STATE_RANK[best.state] ?? 9) ? s : best));
  const slotsUsed = statuses.reduce((sum, s) => sum + (s.slotsUsed || 0), 0);
  const slotsMax = statuses.reduce((sum, s) => sum + (s.slotsMax || 0), 0);
  const slotsCompact = slotsMax > 0 ? `${slotsUsed}/${slotsMax}` : '';
  const summary = slotsCompact ? `${primary.label} · ${slotsCompact}` : primary.label;
  const tip = slotsMax > 0
    ? `${name} — ${primary.label} (${tp('abonnements.local_slots', { used: slotsUsed, max: slotsMax })})`
    : `${name} — ${primary.label}`;
  return {
    provider: cs[0].provider,
    name,
    local: true,
    bare: true,
    billingTier: 'local',
    backup: isBackupProvider(cs),
    manualOnly: isManualOnlyProvider(cs, manualOnlyIds),
    state: LOCAL_STATE_TIER[primary.state] || 'stale',
    localState: primary.state,
    localLabel: primary.label,
    slotsUsed,
    slotsMax,
    slotsCompact,
    summary,
    tip,
    tokens7d: 0,
    cs,
  };
}

/** Refusal-only rows (source = out_of_credit) have no meter: never show a gauge (#910). */
export function bareUnmeasuredEntry(cs: SubscriptionAccount[]|null|undefined, name: string, manualOnlyIds?: Set<number|string>|null): RibbonEntry|null {
  if (!Array.isArray(cs) || !cs.length || isSuspendedProvider(cs)) return null;
  if (providerHasMeter(cs)) return null;
  const connected = isUnmeasuredConnected(cs);
  return {
    provider: cs[0].provider,
    name,
    unmeasured: true,
    ...(connected ? {} : { unconnected: true }),
    billingTier: providerBillingTier(cs),
    backup: isBackupProvider(cs),
    manualOnly: isManualOnlyProvider(cs, manualOnlyIds),
    tokens7d: 0,
    cs,
  };
}
