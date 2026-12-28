// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { quotaLevelTier } from './account-quota-pure.js';
import { quotaPercent, scopeLabel } from './plan-metering-core-pure.js';

/** @typedef {import('../../../tests/front/types/api.js').QuotaWindow} QuotaWindow */

/**
 * @typedef {object} QuotaWindowLike
 * @property {string} [scope]
 * @property {string} [window]
 * @property {string} [unit]
 * @property {number|null} [utilization]
 * @property {string|null} [resets_at]
 * @property {string} [quota_key]
 * @property {string} [sublimit]
 * @property {string|null} [level]
 * @property {boolean} [outdated]
 */

/**
 * @typedef {object} AllowanceLike
 * @property {string} quota_key
 * @property {string} state
 * @property {number|null} [used_share]
 * @property {string|null} [level]
 * @property {string|null} [renews_at]
 * @property {string|null} [retry_at]
 * @property {number} [retry_attempt]
 * @property {string|null} [retry_reason]
 */

/**
 * @typedef {object} QuotaHolder
 * @property {QuotaWindowLike[]|null} [quotas]
 * @property {AllowanceLike[]|null} [allowances]
 */

/**
 * @typedef {object} LevelSlotLike
 * @property {number} account_id
 * @property {string} quota_key
 * @property {number} rank
 * @property {string|null} tool
 * @property {string|null} model
 * @property {string|null} effort
 * @property {string} source
 */

/**
 * @typedef {object} QuotaRow
 * @property {string} key
 * @property {string} name
 * @property {string} state
 * @property {string} stateLabel
 * @property {number|null} pct
 * @property {string} tier
 * @property {string|null} resetsAt
 * @property {string|null} retryAt
 * @property {string|null} explanation
 */

const STATE_KEY = {
  open: 'abonnements.quota_state_open',
  nearly_full: 'abonnements.quota_state_nearly_full',
  exhausted: 'abonnements.quota_state_exhausted',
  paused: 'abonnements.quota_state_paused',
  unmeasured: 'abonnements.quota_state_unmeasured',
};

/**
 * @param {QuotaWindowLike|null|undefined} w
 * @returns {string}
 */
export function quotaKeyOfWindow(w) {
  return String(w?.quota_key ?? '');
}

/**
 * @param {QuotaHolder|null|undefined} c
 * @returns {string[]}
 */
export function quotaKeysOf(c) {
  /** @type {string[]} */
  const keys = [];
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

/**
 * @param {QuotaHolder|null|undefined} c
 * @returns {boolean}
 */
export function isMultiQuota(c) {
  return quotaKeysOf(c).length > 1;
}

/**
 * @param {string} key
 * @returns {string}
 */
export function quotaName(key) {
  return scopeLabel(key);
}

/**
 * @param {QuotaHolder|null|undefined} c
 * @param {string} key
 * @returns {QuotaWindowLike[]}
 */
export function windowsOfQuota(c, key) {
  const all = c?.quotas ?? [];
  if (!isMultiQuota(c)) return all.slice();
  return all.filter((w) => quotaKeyOfWindow(w) === key);
}

/**
 * @param {QuotaHolder|null|undefined} c
 * @param {string} key
 * @returns {AllowanceLike|null}
 */
export function allowanceOf(c, key) {
  return (c?.allowances ?? []).find((a) => a && a.quota_key === key) ?? null;
}

/**
 * @param {QuotaHolder|null|undefined} c
 * @param {number} [nowMs]
 * @returns {QuotaRow[]}
 */
export function quotaRowsOf(c, nowMs = Date.now()) {
  return quotaKeysOf(c).map((key) => {
    const allowance = allowanceOf(c, key);
    const primary = windowsOfQuota(c, key)[0] ?? null;
    const state = allowance?.state ?? (primary ? 'open' : 'unmeasured');
    const pct = allowance
      ? allowance.used_share ?? null
      : (primary && primary.unit !== 'amount' ? quotaPercent(/** @type {QuotaWindow} */ (/** @type {unknown} */ (primary))) : null);
    const resetsAt = allowance ? allowance.renews_at ?? null : primary?.resets_at ?? null;
    const past = !!(resetsAt && Date.parse(resetsAt) <= nowMs);
    const tier = past || pct == null || primary?.outdated ? 'inconnue'
      : quotaLevelTier(allowance ? allowance.level : primary?.level);
    return {
      key,
      name: quotaName(key),
      state,
      stateLabel: tp(STATE_KEY[/** @type {keyof typeof STATE_KEY} */ (state)] ?? STATE_KEY.open),
      pct,
      tier,
      resetsAt,
      retryAt: allowance?.retry_at ?? null,
      explanation: state === 'unmeasured' ? tp('forfaits.unmeasured_tip') : null,
    };
  });
}

/**
 * @param {LevelSlotLike[]|null|undefined} slots
 * @param {number} accountId
 * @param {string} key
 * @param {number} rank
 * @returns {LevelSlotLike|null}
 */
export function levelSlotOf(slots, accountId, key, rank) {
  return (slots ?? []).find((s) => s && s.account_id === accountId && s.quota_key === key && s.rank === rank) ?? null;
}
