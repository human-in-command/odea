// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { formatDecimal, formatInteger, formatPercent } from '../core/formats-pure.js';

/**
 * @typedef {object} SubscriptionAllowance
 * @property {number|null} [id]
 * @property {'plan'|'credit'|'slots'|string} kind
 * @property {'free'|'paid'|string} payer
 * @property {'read'|'computed'|'declared'|string} measure_origin
 * @property {boolean} measure_known
 * @property {number|null} [used_share]
 * @property {'percent'|'requests'|'tokens'|string|null} [used_unit]
 * @property {string|null} [renews_at]
 * @property {number|null} [remaining_amount]
 * @property {string|null} [currency]
 * @property {string|null} [expires_at]
 * @property {number|null} [available_slots]
 * @property {number|null} [max_slots]
 * @property {string|null} [measured_at]
 */

/**
 * @typedef {object} AllowanceSummary
 * @property {string} kind
 * @property {string} payer
 * @property {string} kindLabel
 * @property {string} payerLabel
 * @property {string} originLabel
 * @property {boolean} measureKnown
 * @property {string} valueText
 * @property {number|null} pct
 * @property {string|null} dateIso
 * @property {string|null} dateKind
 */

/** @type {Record<string, string>} */
const KIND_KEYS = {
  plan: 'allowances.kind_plan',
  credit: 'allowances.kind_credit',
  slots: 'allowances.kind_slots',
};

/** @type {Record<string, string>} */
const PAYER_KEYS = {
  free: 'allowances.payer_free',
  paid: 'allowances.payer_paid',
};

/** @type {Record<string, string>} */
const ORIGIN_KEYS = {
  read: 'allowances.origin_read',
  computed: 'allowances.origin_computed',
  declared: 'allowances.origin_declared',
};

/** @param {string|null|undefined} kind @returns {string} */
export function allowanceKindLabel(kind) {
  const k = String(kind || '').trim().toLowerCase();
  return KIND_KEYS[k] ? tp(KIND_KEYS[k]) : k;
}

/** @param {string|null|undefined} payer @returns {string} */
export function allowancePayerLabel(payer) {
  const p = String(payer || '').trim().toLowerCase();
  return PAYER_KEYS[p] ? tp(PAYER_KEYS[p]) : p;
}

/** @param {string|null|undefined} origin @returns {string} */
export function allowanceOriginLabel(origin) {
  const o = String(origin || '').trim().toLowerCase();
  return ORIGIN_KEYS[o] ? tp(ORIGIN_KEYS[o]) : o;
}

/**
 * @param {SubscriptionAllowance|null|undefined} allowance
 * @returns {AllowanceSummary}
 */
export function formatAllowanceSummary(allowance) {
  const a = allowance || { kind: 'plan', payer: 'paid', measure_origin: 'read', measure_known: false };
  const kind = String(a.kind || 'plan').trim().toLowerCase();
  const payer = String(a.payer || 'paid').trim().toLowerCase();
  const kindLabel = allowanceKindLabel(kind);
  const payerLabel = allowancePayerLabel(payer);
  const originLabel = allowanceOriginLabel(a.measure_origin);
  const measureKnown = a.measure_known === true;

  if (!measureKnown) {
    return {
      kind,
      payer,
      kindLabel,
      payerLabel,
      originLabel,
      measureKnown: false,
      valueText: tp('allowances.measure_unknown'),
      pct: null,
      dateIso: a.renews_at || a.expires_at || null,
      dateKind: a.renews_at ? 'renews' : (a.expires_at ? 'expires' : null),
    };
  }

  if (kind === 'credit') {
    const amt = a.remaining_amount != null ? formatDecimal(a.remaining_amount, 2) : tp('allowances.measure_unknown');
    const cur = a.currency ? ` ${a.currency}` : '';
    return {
      kind,
      payer,
      kindLabel,
      payerLabel,
      originLabel,
      measureKnown: true,
      valueText: `${amt}${cur}`,
      pct: null,
      dateIso: a.expires_at || null,
      dateKind: a.expires_at ? 'expires' : null,
    };
  }

  if (kind === 'slots') {
    const avail = a.available_slots;
    const max = a.max_slots;
    const valueText = (avail != null && max != null)
      ? tp('allowances.slots_free_of', { avail: formatInteger(avail), max: formatInteger(max) })
      : (avail != null ? tp('allowances.slots_free_only', { avail: formatInteger(avail) }) : tp('allowances.measure_unknown'));
    const pct = (avail != null && max != null && max > 0)
      ? Math.max(0, Math.min(100, Math.round(((max - avail) / max) * 100)))
      : null;
    return {
      kind,
      payer,
      kindLabel,
      payerLabel,
      originLabel,
      measureKnown: true,
      valueText,
      pct,
      dateIso: null,
      dateKind: null,
    };
  }

  const unit = String(a.used_unit || 'percent').trim().toLowerCase();
  const share = a.used_share;
  let valueText = tp('allowances.measure_unknown');
  let pct = null;
  if (share != null && Number.isFinite(Number(share))) {
    if (unit === 'requests') {
      valueText = tp('allowances.used_requests', { n: formatInteger(share) });
    } else if (unit === 'tokens') {
      valueText = tp('allowances.used_tokens', { n: formatInteger(share) });
    } else {
      pct = Math.max(0, Math.min(100, Number(share)));
      valueText = formatPercent(pct);
    }
  }
  return {
    kind,
    payer,
    kindLabel,
    payerLabel,
    originLabel,
    measureKnown: true,
    valueText,
    pct,
    dateIso: a.renews_at || null,
    dateKind: a.renews_at ? 'renews' : null,
  };
}

/**
 * @param {{allowances?: SubscriptionAllowance[]}|null|undefined} account
 * @returns {SubscriptionAllowance[]}
 */
export function accountAllowances(account) {
  return account && Array.isArray(account.allowances) ? account.allowances : [];
}

/**
 * @param {{allowances?: SubscriptionAllowance[]}|null|undefined} account
 * @returns {boolean}
 */
export function hasMultipleAllowances(account) {
  return accountAllowances(account).length > 1;
}
