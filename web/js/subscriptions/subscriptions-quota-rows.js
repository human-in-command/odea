// @ts-check

import { h } from '../core/core.js';
import { formatPercent } from '../core/formats-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { dueDate } from '../plans/plans-shared.js';
import { quotaRowsOf } from '../plans/subscription-quotas-pure.js';

export { isMultiQuota } from '../plans/subscription-quotas-pure.js';

/**
 * @typedef {Parameters<typeof quotaRowsOf>[0]} QuotaHolderArg
 */

/**
 * @param {QuotaHolderArg} c
 * @param {number} [nowMs]
 * @returns {HTMLElement[]}
 */
export function quotaGaugeBlocks(c, nowMs = Date.now()) {
  return quotaRowsOf(c, nowMs).map((row) => {
    const due = row.resetsAt ? dueDate(row.resetsAt) : null;
    const retry = row.state === 'paused' && row.retryAt ? dueDate(row.retryAt) : null;
    const tail = retry ? tp('abonnements.quota_paused_until', { quand: retry }) : due;
    const label = [row.name, row.stateLabel, tail].filter(Boolean).join(' · ');
    const pct = row.pct;
    return h('div', { class: `sp-card-gauge sp-quota-row is-${row.tier}`, 'data-quota': row.key || null },
      h('div', { class: 'sp-cg-top' },
        h('span', { class: 'sp-cg-lbl', text: label }),
        h('b', { class: 'sp-cg-val', text: pct == null ? '—' : formatPercent(pct, 0) })),
      pct == null ? null : h('div', { class: 'sp-cg-bar', 'aria-hidden': 'true' },
        h('i', { style: `width:${Math.max(0, Math.min(100, pct))}%` })),
      row.explanation ? h('div', { class: 'cp-unmeasured sp-card-unm', text: row.explanation }) : null);
  });
}
