// @ts-check
/*
 * Odea v2 — plan-metering-ribbon-pure.js:
 * Pure header-ribbon logic: billing tier classification, fold persistence, bare provider
 * entries (local / suspended / unmeasured), daily request series, dual-track quota
 * partitioning (`partitionProviderQuotas`), longest-window selection, and importance ordering.
 *
 * Native ES module, DOM-free pure logic, no build tool.
 */

import { tp } from '../i18n/i18n-pure.js';
import { formatDecimal, formatInteger, formatPercent } from '../core/formats-pure.js';
import { localAccountStatus } from './subscription-models-pure.js';
import { canonicalAccountName, filterOrphanAccounts, isLocalAccount } from './account-quota-pure.js';
import { isUnmeasuredConnected, providerHasMeter, subscriptionAvailable } from './subscription-availability-pure.js';
/** @typedef {import('./account-quota-pure.js').SubscriptionAccount} SubscriptionAccount */
/** @typedef {import('./account-quota-pure.js').RibbonEntry} RibbonEntry */
/** @typedef {import('./account-quota-pure.js').UsageBucket} UsageBucket */
/** @typedef {import('../../../tests/front/types/api.js').QuotaWindow} QuotaWindow */
/**
 * The part of the Web Storage API these readers use (a `localStorage`-like object).
 * @typedef {{getItem: (key: string) => string|null, setItem: (key: string, value: string) => void}} KeyValueStore
 */

import {
  DEFAULT_DAILY_REQUEST_LIMIT,
  normalizeScope,
  parseIsoTime,
  quotaOrderValue,
  quotaRequestCount,
  scopeRank,
  windowLengthRank,
} from './plan-metering-core-pure.js';

export const PLANS_FOLDED_KEY = 'odea.plans.folded';
export const PLANS_GROUP_FOLDED_KEY = 'odea.plans.groups.folded';
export const BILLING_TIER_ORDER = Object.freeze(['local', 'free', 'paid']);
/** @type {Record<string, string>} */
const BILLING_TIER_KEY = {
  local: 'forfaits.tier_local',
  free: 'forfaits.tier_free',
  paid: 'forfaits.tier_paid',
};
/** @type {Record<string, string>} */
const LOCAL_STATE_TIER = { ready: 'open', cold: 'warm', busy: 'warn', offline: 'stale' };
/** @type {Record<string, number>} */
const LOCAL_STATE_RANK = { ready: 0, cold: 1, busy: 2, offline: 3 };

/**
 * Display name for the header ribbon.
 * @param {SubscriptionAccount} c
 * @param {SubscriptionAccount[]} [all]
 * @returns {string}
 */
export function ribbonDisplayName(c, all = []) {
  return canonicalAccountName(c, all);
}

/**
 * Reads the persisted collapsed state of the header quota ribbon from storage.
 * The ribbon starts folded: only a saved '0' (unfolded) gives false. Nothing saved, or
 * unreadable or missing storage, gives true.
 */
/**
 * @param {KeyValueStore|null|undefined} storage
 * @returns {boolean}
 */
export function readPlansFolded(storage) {
  if (!storage || typeof storage.getItem !== 'function') return true;
  try {
    return storage.getItem(PLANS_FOLDED_KEY) !== '0';
  } catch (e) {
    return true;
  }
}

/**
 * Persists the collapsed state of the header quota ribbon on the current device.
 * Returns true if written, false if storage is unavailable or refuses writes.
 */
/**
 * @param {KeyValueStore|null|undefined} storage
 * @param {boolean} folded
 * @returns {boolean}
 */
export function writePlansFolded(storage, folded) {
  if (!storage || typeof storage.setItem !== 'function') return false;
  try {
    storage.setItem(PLANS_FOLDED_KEY, folded ? '1' : '0');
    return true;
  } catch (e) {
    return false;
  }
}

/**
 * Reads the persisted set of horizontally collapsed ribbon tier groups (`'local'`, `'free'`,
 * `'paid'`) from storage. Returns an empty Set on missing or invalid storage.
 */
/**
 * @param {KeyValueStore|null|undefined} storage
 * @returns {Set<string>}
 */
export function readFoldedGroups(storage) {
  const out = new Set();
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

/** Persists the horizontally collapsed ribbon tier groups (`Set` or array). */
/**
 * @param {KeyValueStore|null|undefined} storage
 * @param {Iterable<string>|null|undefined} groups
 * @returns {boolean}
 */
export function writeFoldedGroups(storage, groups) {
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

/** Formats a token volume compactly for ribbon tiles and subscription cards (e.g. `308 M`). */
/**
 * @param {number|string|null|undefined} n
 * @returns {string}
 */
export function compactTokens(n) {
  const v = Number(n);
  if (!Number.isFinite(v) || v <= 0) return '0';
  if (v >= 1e9) return `${formatDecimal(v / 1e9, v >= 10e9 ? 1 : 2)} Md`;
  if (v >= 1e6) return `${formatDecimal(v / 1e6, v >= 100e6 ? 0 : 1)} M`;
  if (v >= 1e3) return `${formatDecimal(v / 1e3, v >= 100e3 ? 0 : 1)} k`;
  return formatInteger(Math.round(v));
}

/**
 * Formats an active post-failure backoff (`retry_at` in RFC3339) as a compact countdown
 * (`↻ dans 12 min` / `↻ in 12 min`), or null when absent or already elapsed. `duree` carries
 * the bare duration, for callers phrasing the backoff themselves (#910).
 */
/**
 * @param {string|null|undefined} retryAt
 * @param {number} [nowMs]
 * @returns {{active: boolean, remainingMs: number, minutes: number, duree: string, label: string}|null}
 */
export function retryCountdown(retryAt, nowMs = Date.now()) {
  const target = parseIsoTime(retryAt);
  if (target == null || target <= nowMs) return null;
  const remainingMs = target - nowMs;
  const mins = Math.max(1, Math.ceil(remainingMs / 60000));
  const duration = mins >= 60
    ? `${Math.floor(mins / 60)} h${mins % 60 ? ` ${mins % 60}` : ''}`
    : `${mins} min`;
  // A pause of hours (a usage limit) says when the account comes back; beyond a day
  // the hour alone would mislead, so the duration stays.
  /** @param {number} n @returns {string} */
  const pad = (n) => String(n).padStart(2, '0');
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

/**
 * @param {SubscriptionAccount[]} accounts
 * @param {'usage_24h'|'usage_7d'} field
 * @returns {UsageBucket|null}
 */
function sumUsageObj(accounts, field) {
  let found = false;
  let tokens = 0;
  let input = 0;
  let output = 0;
  let cacheRead = 0;
  let cacheWrite = 0;
  let requests = 0;
  let sessions = 0;
  /** @type {number[]|null} */
  let daily = null;
  for (const c of accounts) {
    const u = c && c[field];
    if (!u || typeof u !== 'object') continue;
    found = true;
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

/**
 * Extracts live 24h/7d usage telemetry and any active backoff cooldown from one account or
 * a provider's account list. Gracefully returns null fields when backend telemetry is absent.
 */
/**
 * @param {SubscriptionAccount|SubscriptionAccount[]|null|undefined} csOrAccount
 * @param {number} [nowMs]
 * @returns {{usage24h: UsageBucket|null, usage7d: UsageBucket|null, retry: ({active: boolean, remainingMs: number, minutes: number, duree: string, label: string, attempt: number, reason: string|null})|null}}
 */
export function accountLiveUsage(csOrAccount, nowMs = Date.now()) {
  /** @type {SubscriptionAccount[]} */
  const list = Array.isArray(csOrAccount) ? csOrAccount : (csOrAccount ? [csOrAccount] : []);
  const usage24h = sumUsageObj(list, 'usage_24h');
  const usage7d = sumUsageObj(list, 'usage_7d');
  /** @type {ReturnType<typeof accountLiveUsage>['retry']} */
  let retry = null;
  for (const c of list) {
    if (!c || !c.retry_at) continue;
    const r = retryCountdown(c.retry_at, nowMs);
    if (r && (!retry || r.remainingMs < retry.remainingMs)) {
      retry = { ...r, attempt: Number(c.retry_attempt) || 0, reason: c.retry_reason || null };
    }
  }
  return { usage24h, usage7d, retry };
}

/**
 * Computes the aggregated summary for a collapsible billing-tier group (`free` / `paid`
 * / `local`) in the header quota ribbon (#910): the "N of M available" sentence shared by
 * the three groups, the accounts out of both numbers (suspended, unconnected, offline) with
 * their reason, plus the measured fill statistics that drive the bar tone. Secondary pools
 * never inflate the group summary.
 */
/**
 * @param {RibbonEntry[]|null|undefined} items
 * @param {number} [nowMs]
 */
export function ribbonGroupSummary(items, nowMs = Date.now()) {
  /** @type {RibbonEntry[]} */
  const list = Array.isArray(items) ? items : [];
  let measuredCount = 0;
  let pctSum = 0;
  let saturatedCount = 0;
  let unmeasuredActiveCount = 0;
  let unmeasuredRetryCount = 0;
  let tokens24h = 0;
  let requests24h = 0;
  let total = 0;
  let availableCount = 0;
  /** @type {Array.<{name: string, reason: string|null}>} */
  const excluded = [];
  for (const item of list) {
    if (!item) continue;
    const verdict = subscriptionAvailable(item, nowMs);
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
    // A window whose reset already elapsed carries no current signal: never let a
    // stale 100% gauge count towards saturation or drive the group red.
    if (item.longState === 'stale') continue;
    measuredCount += 1;
    const clamped = Math.max(0, Math.min(100, Number(item.longPct)));
    pctSum += clamped;
    if (clamped >= 100 || item.longState === 'blocked') saturatedCount += 1;
  }
  const avgPct = measuredCount > 0 ? Math.round(pctSum / measuredCount) : null;
  // Read only once a measure exists (the branches below), so the zero is never compared.
  const avg = avgPct ?? 0;
  let tier = 'open';
  if (measuredCount === 0) {
    if (availableCount > 0 || tokens24h > 0 || requests24h > 0) tier = 'open';
    else if (unmeasuredRetryCount > 0) tier = 'warn';
    else tier = 'stale';
  } else if (saturatedCount === measuredCount) {
    tier = unmeasuredActiveCount > 0 ? 'warn' : 'blocked';
  } else if (avg >= 85 || saturatedCount > 0) {
    tier = 'warn';
  } else if (avg >= 70) {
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

/** Total tokens consumed over the 7-day series of a provider (0 when untracked). */
/**
 * @param {number[]|null|undefined} tokens
 * @returns {number}
 */
export function weeklyTokenTotal(tokens) {
  if (!Array.isArray(tokens) || !tokens.length) return 0;
  let sum = 0;
  for (const v of tokens) {
    if (Number.isFinite(v) && v > 0) sum += v;
  }
  return sum;
}

/**
 * @param {SubscriptionAccount|null|undefined} c
 * @returns {string}
 */
function accountBillingTier(c) {
  if (!c) return 'paid';
  const tier = String(c.billing_tier || '').trim().toLowerCase();
  if (isLocalAccount(c)) return 'local';
  if (tier === 'free') return 'free';
  if (tier === 'paid') return 'paid';
  return 'paid';
}

/**
 * Billing tier of a provider's accounts (`'local'`, `'free'`, or `'paid'`), matching
 * Odea's automatic choice hierarchy (`Local -> Free -> Paid`).
 */
/**
 * @param {SubscriptionAccount[]|null|undefined} cs
 * @returns {string}
 */
export function providerBillingTier(cs) {
  if (!Array.isArray(cs) || !cs.length) return 'paid';
  const tiers = cs.map(accountBillingTier);
  if (tiers.includes('local')) return 'local';
  if (tiers.every((t) => t === 'free')) return 'free';
  return 'paid';
}

/** Localized header-ribbon group tag for a billing tier (`Local`, `Gratuit`/`Free`, `Payant`/`Paid`). */
/**
 * @param {string|null|undefined} tier
 * @returns {string}
 */
export function ribbonTierLabel(tier) {
  const key = BILLING_TIER_KEY[String(tier || '').trim().toLowerCase()] || BILLING_TIER_KEY.paid;
  return tp(key);
}

/** Whether a provider's accounts are explicitly flagged as backup (`backup: true`). */
/**
 * @param {SubscriptionAccount[]|null|undefined} cs
 * @returns {boolean}
 */
export function isBackupProvider(cs) {
  if (!Array.isArray(cs) || !cs.length) return false;
  return cs.some((c) => c && c.backup === true);
}

/** Whether a provider's accounts are marked manual-only by the owner. */
/**
 * @param {SubscriptionAccount[]|null|undefined} cs
 * @param {Set<number|string>|null} [manualOnlyIds]
 * @returns {boolean}
 */
export function isManualOnlyProvider(cs, manualOnlyIds = null) {
  if (!Array.isArray(cs) || !cs.length) return false;
  const ids = cs.map((c) => c && c.id).filter((id) => id != null);
  if (manualOnlyIds && typeof manualOnlyIds.has === 'function'
      && ids.some((id) => manualOnlyIds.has(id))) {
    return true;
  }
  return cs.some((c) => c && c.manual_only === true);
}

/** Whether a provider is suspended by the owner. */
/**
 * @param {SubscriptionAccount[]|null|undefined} cs
 * @returns {boolean}
 */
export function isSuspendedProvider(cs) {
  if (!Array.isArray(cs) || !cs.length) return false;
  return cs.some((c) => c && c.suspended === true);
}

/** Drop unbound, non-suspended orphan accounts when a provider has a bound account. */
export const ribbonAccounts = filterOrphanAccounts;

/**
 * Whether an account belongs in the header ribbon: it has quota windows to show, its
 * provider is suspended, or a machine declares it.
 */
/**
 * @param {SubscriptionAccount|null|undefined} c
 * @returns {boolean}
 */
export function ribbonKeepsAccount(c) {
  if (!c) return false;
  return (c.quotas || []).length > 0
    || c.suspended === true
    || (c.machines || []).length > 0
    || (c.installations || []).length > 0;
}

/**
 * Ribbon entry for a local inference provider (no quota windows): live readiness state
 * (`ready` -> `open`, `cold` -> `warm`, `busy` -> `warn`, `offline` -> `stale`) and slot
 * occupancy (`X/Y`), placed in the `Local` billing tier rather than `unmeasured`.
 */
/**
 * @param {SubscriptionAccount[]|null|undefined} cs
 * @param {string} name
 * @param {Set<number|string>|null} [manualOnlyIds]
 * @returns {RibbonEntry|null}
 */
export function bareLocalEntry(cs, name, manualOnlyIds = null) {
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

/** The bare ribbon entry of a suspended provider with no quota window to show. */
/**
 * @param {SubscriptionAccount[]|null|undefined} cs
 * @param {string} name
 * @returns {RibbonEntry|null}
 */
export function bareSuspendedEntry(cs, name) {
  if (!Array.isArray(cs) || !cs.length || !isSuspendedProvider(cs)) return null;
  return { provider: cs[0].provider, name, suspended: true, bare: true, tokens7d: 0, cs };
}

/**
 * The bare ribbon entry of a provider no window measures: no quota rows at all, or rows
 * that all come from refusals (`source = out_of_credit`, #910) — a provider without a meter
 * never gets a gauge nor a window, only the sober entry with its backoff when one runs.
 */
/**
 * @param {SubscriptionAccount[]|null|undefined} cs
 * @param {string} name
 * @param {Set<number|string>|null} [manualOnlyIds]
 * @returns {RibbonEntry|null}
 */
export function bareUnmeasuredEntry(cs, name, manualOnlyIds) {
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
