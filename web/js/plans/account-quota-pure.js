/* Shared, DOM-free account and quota rules for the front end. */

// @ts-check

/**
 * A subscription account row as the Subscriptions views serve it.
 * @typedef {object} SubscriptionAccount
 * @property {number|null} [id]
 * @property {string} [provider]
 * @property {string|null} [provider_label]
 * @property {string|null} [label]
 * @property {string} [type]
 * @property {string|null} [billing_tier]
 * @property {string|null} [billing_tier_override]
 * @property {string|null} [effective_billing_tier]
 * @property {string|null} [detected_billing_tier]
 * @property {string|null} [plan]
 * @property {string|null} [preferred_tool]
 * @property {boolean} [suspended]
 * @property {boolean} [manual_only]
 * @property {boolean} [backup]
 * @property {boolean} [filling_known]
 * @property {boolean} [auto_pick]
 * @property {string|null} [retry_at]
 * @property {number|null} [retry_attempt]
 * @property {number|null} [active_sessions]
 * @property {string|null} [retry_reason]
 * @property {string|null} [primary_scope]
 * @property {import('../../../tests/front/types/api.js').QuotaReadable|null} [quota_readable]
 * @property {UsageBucket|null} [usage_24h]
 * @property {UsageBucket|null} [usage_7d]
 * @property {number|null} [idle_sessions]
 * @property {Array.<{tool_account_id?: number|null, max_slots?: number|null, available_slots?: number|null, status?: string|null, available?: boolean, warm?: boolean}>} [local_bindings]
 * @property {Array.<import('../../../tests/front/types/api.js').QuotaMachine & {tools?: string[]|null}>} [machines]
 * @property {Array.<{id?: number|null, tool?: string|null, tool_account_id?: number|null, accounts?: Array<{tool_account_id?: number|null, max_slots?: number|null, available_slots?: number|null, status?: string|null, available?: boolean, warm?: boolean}>}>} [installations]
 * @property {Array.<import('../../../tests/front/types/api.js').QuotaWindow & {source?: string|null}>} [quotas]
 */

/**
 * A usage telemetry bucket (`usage_24h` / `usage_7d`), summed over accounts.
 * @typedef {object} UsageBucket
 * @property {number|null} [tokens]
 * @property {number|null} [input]
 * @property {number|null} [output]
 * @property {number|null} [cache_read]
 * @property {number|null} [cache_write]
 * @property {number|null} [requests]
 * @property {number|null} [sessions]
 * @property {number[]} [daily]
 */

/**
 * A ribbon entry: one account, or a group of accounts under `cs`, with the local readiness
 * fields of a local entry.
 * @typedef {SubscriptionAccount & {
 *   name: string,
 *   cs?: SubscriptionAccount[],
 *   local?: boolean,
 *   localLabel?: string,
 *   state?: string,
 *   slotsMax?: number,
 *   slotsCompact?: string,
 *   usage24h?: UsageBucket|null,
 *   retry?: {active?: boolean, label?: string, remainingMs?: number, duree?: string}|null,
 *   bare?: boolean,
 *   billingTier?: string,
 *   tokens7d?: number,
 *   bindingPct?: number|null,
 *   localState?: string,
 *   slotsUsed?: number,
 *   summary?: string,
 *   tip?: string,
 *   unmeasured?: boolean,
 *   unconnected?: boolean,
 *   manualOnly?: boolean,
 *   longPct?: number|null,
 *   longState?: string,
 *   longWindow?: import('../../../tests/front/types/api.js').QuotaWindow|null,
 * }} RibbonEntry
 */

import { providerName } from '../core/tools.js';

export const QUOTA_LEVEL_THRESHOLDS = Object.freeze({ orange: 70, darkOrange: 85 });

/**
 * Deterministic JSON fingerprint tolerant of null/undefined — used to skip redraws when
 * the snapshot of (data, UI flags, language) has not changed.
 */
/** @param {unknown} value @returns {string} */
export function stableSnapshot(value) {
  /** @type {WeakSet<object>} */
  const seen = new WeakSet();
  /** @param {unknown} v @returns {unknown} */
  function clean(v) {
    if (v === null || v === undefined) return null;
    if (typeof v !== 'object') return v;
    if (seen.has(v)) return '[Circular]';
    seen.add(v);
    if (Array.isArray(v)) return v.map(clean);
    /** @type {Record<string, unknown>} */
    const out = {};
    // A JSON-like object: the keys are read as a record, whatever their values.
    const record = /** @type {Record<string, unknown>} */ (v);
    for (const k of Object.keys(record).sort()) out[k] = clean(record[k]);
    return out;
  }
  return JSON.stringify(clean(value));
}

/** @param {SubscriptionAccount|null|undefined} account @returns {boolean} */
export function isLocalAccount(account) {
  return !!account && (account.type === 'local' || account.billing_tier === 'local');
}

const BLOCKING_CONN_ERROR_CODES = new Set(['auth_failed', 'no_machine', 'unauthenticated', 'not_connected']);

/**
 * Whether an unmeasured provider has at least one active, non-excluded machine without a
 * blocking auth/connection error. Synthetic unauthenticated accounts (`machines: []`) or
 * accounts whose machines are all excluded / auth-failed return `false`. Legacy fixtures
 * that omit the `machines` array altogether stay backward-compatible (`true`).
 * @param {object|object[]|null|undefined} csOrAccount
 * @returns {boolean}
 */
export function isUnmeasuredConnected(csOrAccount) {
  const list = Array.isArray(csOrAccount) ? csOrAccount : (csOrAccount ? [csOrAccount] : []);
  if (!list.length) return false;
  const hasMachinesField = list.some((c) => c && Array.isArray(c.machines));
  if (!hasMachinesField) return true;
  for (const c of list) {
    if (!c || !Array.isArray(c.machines)) continue;
    for (const m of c.machines) {
      if (!m || typeof m !== 'object') continue;
      const st = String(m.state || '').trim().toLowerCase();
      if (st === 'excluded' || st === 'absent') continue;
      const errCode = String(m.error_code || '').trim().toLowerCase();
      if (BLOCKING_CONN_ERROR_CODES.has(errCode)) continue;
      return true;
    }
  }
  return false;
}

/**
 * Whether a quota row of this account comes from a real meter (not a refusal).
 * @param {SubscriptionAccount|null|undefined} account
 * @returns {boolean}
 */
function accountHasMeter(account) {
  /** @type {Array.<import('../../../tests/front/types/api.js').QuotaWindow & {source?: string|null}>} */
  const rows = account && Array.isArray(account.quotas) ? account.quotas : [];
  return rows.some((q) => q && q.source !== 'out_of_credit');
}

/**
 * Options of {@link filterOrphanAccounts}.
 * @typedef {object} OrphanFilterOptions
 * @property {boolean} [keepUnconnectedSiblings] keep an account nothing connects, beside a
 *   connected account of its provider (the Subscriptions screen, where its owner acts on it).
 */

/**
 * Drops the rows that would show a provider twice in the ribbon:
 * - an unbound, non-suspended orphan when the same provider has a bound account;
 * - an unconnected account (no machine runs it: a machine declared the tool without a key)
 *   when the same provider has a connected one, so a working subscription never sits beside
 *   a ghost. An account carrying a real reading, a local one, a suspended one and the only
 *   account of a provider always stay (#942).
 * @param {SubscriptionAccount[]|null|undefined} accounts
 * @param {OrphanFilterOptions} [options]
 * @returns {SubscriptionAccount[]}
 */
export function filterOrphanAccounts(accounts, { keepUnconnectedSiblings = false } = {}) {
  const all = Array.isArray(accounts) ? accounts : [];
  const boundProviders = new Set(all.filter((c) => c && c.suspended !== true
    && ((c.machines || []).length > 0 || (c.installations || []).length > 0)).map((c) => c.provider));
  const bound = boundProviders.size
    ? all.filter((c) => !(c && boundProviders.has(c.provider) && c.suspended !== true
      && (c.machines || []).length === 0 && (c.installations || []).length === 0))
    : all;
  if (keepUnconnectedSiblings) return bound;
  // A ghost: nothing runs it (no machine, or a machine that could not authenticate) and
  // nothing ever measured it. A suspended row is the owner's mark, not a ghost.
  /** @param {SubscriptionAccount} c @returns {boolean} */
  const ghost = (c) => !!c && c.suspended !== true && !isLocalAccount(c)
    && !isUnmeasuredConnected([c]) && !accountHasMeter(c);
  /** @param {SubscriptionAccount} c @returns {boolean} */
  const living = (c) => !!c && c.suspended !== true && (isUnmeasuredConnected([c]) || accountHasMeter(c));
  const connectedProviders = new Set(bound.filter(living).map((c) => c.provider));
  if (!connectedProviders.size) return bound;
  return bound.filter((c) => !(ghost(c) && connectedProviders.has(c.provider)));
}

/** @param {string|null|undefined} label @param {string|null|undefined} providerLabel @returns {boolean} */
function labelStartsWithProvider(label, providerLabel) {
  if (!label || !providerLabel) return false;
  const lowLabel = label.toLowerCase();
  const lowProvider = providerLabel.toLowerCase();
  if (!lowLabel.startsWith(lowProvider)) return false;
  if (lowLabel.length === lowProvider.length) return true;
  return /^[\s(·\-/:–—]/.test(lowLabel.slice(lowProvider.length));
}

/**
 * @param {SubscriptionAccount|null|undefined} account
 * @param {SubscriptionAccount[]} [all]
 * @returns {string}
 */
export function canonicalAccountName(account, all = []) {
  if (!account) return '';
  const provider = String(account.provider || '').toLowerCase();
  const knownProvider = providerName(provider);
  let name = isLocalAccount(account)
    ? account.label || account.provider_label || account.provider || ''
    : knownProvider !== provider ? knownProvider
      : account.provider_label || account.label || account.provider || '';
  name = String(name || '').trim();
  // The name tells an account from its siblings whether they show or not: the
  // Subscriptions screen keeps an unmeasured duplicate the ribbon hides (#942).
  const visible = filterOrphanAccounts(all, { keepUnconnectedSiblings: true });
  const duplicates = visible.filter((c) => c && c.provider === account.provider);
  const label = String(account.label || '').trim();
  if (duplicates.length > 1 && label && !isLocalAccount(account)) {
    return labelStartsWithProvider(label, name) ? label : `${name} · ${label}`;
  }
  return name;
}

/** @param {number|string|null|undefined} value @returns {string} */
export function quotaLevelTier(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) return 'bas';
  return n >= QUOTA_LEVEL_THRESHOLDS.darkOrange ? 'haut'
    : n >= QUOTA_LEVEL_THRESHOLDS.orange ? 'moyen' : 'bas';
}

/** @param {number|string|null|undefined} value @returns {string} */
export function quotaGaugeClass(value) {
  return quotaLevelTier(value);
}

export const QUOTA_WINDOW_KEYS = Object.freeze({
  '5h': 'machines.window_5h', day: 'machines.window_day', jour: 'machines.window_day',
  week: 'machines.week', semaine: 'machines.week', cycle: 'machines.month', month: 'machines.month',
});
export const QUOTA_RELIABILITY_KEYS = Object.freeze({
  official: 'machines.reliability_official', observed: 'machines.reliability_observed',
  assumed: 'machines.reliability_assumed',
});

/**
 * Whether a horizontally scrollable strip overflows, and towards which side it can still
 * scroll. Fractional scroll positions (touch, smooth scrolling) are clamped to the reachable
 * range; sub-pixel remainders count as settled, so a strip resting at an edge reports no
 * phantom overflow. Non-finite measures read as an empty strip.
 */
/**
 * @param {{scrollLeft?: number, scrollWidth?: number, clientWidth?: number}} [measures]
 * @returns {{canScrollLeft: boolean, canScrollRight: boolean, overflows: boolean}}
 */
export function ribbonOverflowState({ scrollLeft, scrollWidth, clientWidth } = {}) {
  /** @param {unknown} v @returns {number} */
  const num = (v) => (Number.isFinite(Number(v)) && Number(v) > 0 ? Number(v) : 0);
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

// The effective billing tier of one account: the owner's override wins, then the server's
// effective tier, then its declared tier, then the detected one. The server always sends one
// of them (`NormalizeBillingTier`); the plan label is free text and never decides the tier.
/** @param {SubscriptionAccount|null|undefined} account @returns {string} */
function subscriptionTier(account) {
  if (!account) return 'paid';
  if (isLocalAccount(account)) return 'local';
  const declared = [account.billing_tier_override, account.effective_billing_tier,
    account.billing_tier, account.detected_billing_tier]
    .map((v) => String(v || '').trim().toLowerCase()).find((v) => v === 'free' || v === 'paid');
  if (declared) return declared;
  return 'paid';
}

/**
 * The group an account sits in, aligned on the header ribbon: local, then free, then paid,
 * then backup, then manual-only, suspended last. Suspension wins over every other mark, and
 * manual-only over backup, as in `orderProvidersByImportance`.
 */
/** @param {SubscriptionAccount|null|undefined} account @returns {number} */
function subscriptionGroup(account) {
  if (!account) return 2;
  if (account.suspended === true) return 5;
  if (account.manual_only === true) return 4;
  if (account.backup === true) return 3;
  const rank = /** @type {Record<string, number>} */ ({ local: 0, free: 1, paid: 2 });
  return rank[subscriptionTier(account)] ?? 2;
}

/**
 * Orders subscription accounts like the header ribbon (local -> free -> paid -> backup ->
 * manual-only -> suspended last), then by canonical name, then by id. The sort is stable and
 * the input is left untouched, so the Subscriptions summary table and its cards always read
 * in the ribbon order.
 */
/**
 * @param {SubscriptionAccount[]|null|undefined} accounts
 * @returns {SubscriptionAccount[]}
 */
export function orderSubscriptionAccounts(accounts) {
  const all = Array.isArray(accounts) ? accounts : [];
  /** @param {SubscriptionAccount|null|undefined} a @param {SubscriptionAccount|null|undefined} b @returns {number} */
  const byId = (a, b) => {
    if (a?.id == null && b?.id == null) return 0;
    if (a?.id == null) return 1;
    if (b?.id == null) return -1;
    /** @type {[number|string, number|string]} */
    const [x, y] = [/** @type {number|string} */ (a.id), /** @type {number|string} */ (b.id)];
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

/** Whether nothing measures this account and its tier is free: automatic choice then needs the explicit opt-in. */
/** @param {SubscriptionAccount|null|undefined} account @returns {boolean} */
function isUnmeasuredFree(account) {
  return !!account && !isLocalAccount(account) && subscriptionTier(account) === 'free'
    && account.filling_known === false && (account.quotas || []).length === 0;
}

/**
 * The single arbitration mode of an account: `suspended` when the owner suspended it,
 * `manual` when automatic arbitration never picks it (manual-only, or a free account nothing
 * measures without the automatic-selection opt-in), `auto` otherwise.
 */
/** @param {SubscriptionAccount|null|undefined} account @returns {string} */
export function accountArbitrationMode(account) {
  if (!account || account.suspended === true) return !account ? 'manual' : 'suspended';
  if (account.manual_only === true) return 'manual';
  if (isUnmeasuredFree(account) && account.auto_pick !== true) return 'manual';
  return 'auto';
}

/**
 * The ordered steps that move an account to `targetMode` (`auto`, `manual` or `suspended`),
 * each `{ kind: 'suspended' | 'manual_only' | 'auto_pick', body }` carrying the exact body
 * its endpoint expects — no URL here, the caller maps each kind to its route. Blockers clear
 * first (resume, unmark manual, then opt in), and an account already in the target mode needs
 * no step. An unknown target asks for nothing.
 */
/**
 * @param {SubscriptionAccount|null|undefined} account
 * @param {string} targetMode
 * @returns {Array.<{kind: string, body: object}>}
 */
export function arbitrationModeSteps(account, targetMode) {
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
  // targetMode === 'auto': release every mark that keeps the account out of arbitration.
  if (account.manual_only === true) steps.push({ kind: 'manual_only', body: { manual_only: false } });
  if (isUnmeasuredFree(account) && account.auto_pick !== true) {
    steps.push({ kind: 'auto_pick', body: { auto_pick: true } });
  }
  return steps;
}
