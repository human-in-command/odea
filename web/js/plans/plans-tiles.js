
import { h, when } from '../core/core.js';
import { normalizeScope, scopeLabel, quotaDisplay } from './plan-metering.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { chevronHorizSvg, compactDue, dueDate, entryKey, windowName } from './plans-shared.js';
import { ribbonCardModel } from './ribbon-card-pure.js';
import { accountAllowances, formatAllowanceSummary } from './subscription-allowances-pure.js';

/**
 * @typedef {import('./account-quota-pure.js').RibbonEntry & {
 *   name: string,
 *   qs?: import('../../../tests/front/types/api.js').QuotaWindow[],
 *   manualOnly?: boolean,
 *   backup?: boolean,
 *   unmeasured?: boolean,
 *   unconnected?: boolean,
 *   longWindow?: import('../../../tests/front/types/api.js').QuotaWindow|null,
 *   longState?: string,
 *   longPct?: number|null,
 *   secondaryCount?: number,
 * }} EntryView
 */

/**
 * @typedef {object} GroupSummary
 * @property {number} total
 * @property {number} availableCount
 * @property {string} [tier]
 * @property {Array.<{name: string, reason: string|null}>} [excluded]
 */

/**
 * @param {EntryView} item
 * @param {import('./ribbon-card-pure.js').RibbonCardModel} model
 * @returns {string}
 */
function cardTitle(item, model) {
  const lines = [(item.cs || []).map((c) => `${c.provider_label || c.provider} · ${c.label}`).join(' + ')];
  for (const q of item.qs || []) {
    const d = quotaDisplay(q, { style: 'full' });
    const val = d.detail ? `${d.main} (${d.detail})` : d.main;
    const sc = normalizeScope(q.scope);
    const label = sc ? `${scopeLabel(sc)} · ${windowName(q.window)}` : windowName(q.window);
    lines.push(`${label} : ${val}`
      + (q.resets_at ? ` — ${tp('forfaits.resets_at', { quand: when(q.resets_at) })} (${dueDate(q.resets_at)})` : ''));
  }
  lines.push(model.stateText);
  if (item.manualOnly) lines.push(tp('forfaits.manual_tip'));
  if (item.unmeasured) {
    lines.push(tp(item.unconnected === true ? 'forfaits.unconnected_tip' : 'forfaits.unmeasured_tip'));
  }
  if (model.volume) lines.push(model.volume);
  return lines.join('\n');
}

/**
 * @param {EntryView} item
 * @param {boolean} expanded
 * @param {(ev: Event) => void} onToggle
 * @param {boolean} folded
 */
export function renderCard(item, expanded, onToggle, folded) {
  const model = ribbonCardModel(item);
  const attrs = {
    class: `pl-${folded ? 'chip' : 'card'} is-${model.tone}${item.manualOnly ? ' is-manual' : item.backup ? ' is-backup' : ''}`,
    type: 'button',
    dataset: { provider: entryKey(item) },
    title: cardTitle(item, model),
    'aria-haspopup': 'dialog',
    'aria-expanded': expanded ? 'true' : 'false',
    onclick: onToggle,
  };
  const pct = model.metered && item.longWindow ? quotaDisplay(item.longWindow, { style: 'tight' }).main : null;
  const whenTxt = model.whenText
    || (model.whenIso ? `↻ ${compactDue(model.whenIso, Date.now())}` : null);

  if (folded) {
    return h('button', attrs,
      h('span', { class: `pl-dot is-${model.tone}`, 'aria-hidden': 'true' }),
      h('span', { class: 'pl-chip-name', text: item.name }),
      pct ? h('span', { class: 'pl-chip-pct', text: pct }) : null,
      model.state !== 'available'
        ? h('span', { class: `pl-chip-state is-${model.tone}`, text: model.stateText })
        : null);
  }

  return h('button', attrs,
    h('div', { class: 'pl-top' },
      h('span', { class: 'pl-name-wrap' },
        h('span', { class: `pl-dot is-${model.tone}`, 'aria-hidden': 'true' }),
        h('span', { class: 'pl-name', text: item.name }),
        (item.secondaryCount ?? 0) > 0
          ? h('span', {
            class: 'pl-sec-pill',
            title: tn('forfaits.secondary_badge_tip', item.secondaryCount ?? 0, { n: item.secondaryCount ?? 0 }),
            text: `+${item.secondaryCount}`,
          })
          : null),
      pct ? h('span', { class: 'pl-pct', text: pct }) : null),
    h('div', { class: 'pl-state' },
      h('span', { class: `pl-state-word is-${model.tone}`, text: model.stateText }),
      whenTxt ? h('span', { class: 'pl-when', text: whenTxt }) : null),
    model.volume ? h('div', { class: 'pl-volume', text: model.volume }) : null,
    (() => {
      const list = (item.cs || []).flatMap((c) => accountAllowances(c));
      if (list.length <= 1) return null;
      return h('div', { class: 'pl-allowances' },
        list.map((a) => {
          const s = formatAllowanceSummary(a);
          return h('span', { class: 'pl-allowance-pill', title: s.originLabel, text: `${s.payerLabel} · ${s.kindLabel}: ${s.valueText}` });
        }));
    })(),
    model.metered
      ? h('div', { class: 'pl-bars', 'aria-hidden': 'true' },
        h('span', { class: 'pl-gauge-bar pl-gauge-long' },
          h('span', { class: `pl-gauge-fill is-${item.longState}`,
            style: `width:${Math.max(0, Math.min(100, item.longPct ?? 0))}%` })))
      : null);
}

/** @type {Record<string, string>} */
const EXCLUSION_TIP_KEY = {
  suspended: 'forfaits.suspended_tag',
  unconnected: 'forfaits.unconnected_tag',
  offline: 'abonnements.local_offline',
};

/**
 * @param {GroupSummary|null|undefined} summary
 * @returns {string|null}
 */
function excludedTipText(summary) {
  const list = summary && Array.isArray(summary.excluded) ? summary.excluded : [];
  const named = list.filter((e) => e && e.reason && EXCLUSION_TIP_KEY[e.reason]);
  if (!named.length) return null;
  return named.map((e) => `${e.name} — ${tp(EXCLUSION_TIP_KEY[e.reason || ''])}`).join('\n');
}

/**
 * @param {{tier: string, label: string, summary: GroupSummary|null|undefined, collapsed: boolean, folded: boolean, onToggle: (ev: Event) => void}} opts
 */
export function renderGroupHead({ tier, label, summary, collapsed, folded, onToggle }) {
  const actionLabel = tp(collapsed ? 'forfaits.group_unfold' : 'forfaits.group_fold', { nom: label });
  const total = summary && summary.total > 0 ? summary.total : 0;
  const avail = summary && summary.availableCount > 0 ? summary.availableCount : 0;
  const tone = (summary && summary.tier) || 'stale';
  const barWidth = total > 0 ? Math.round((avail / total) * 100) : 0;
  /** @type {Record<string, string>} */
  const sentenceAttrs = { text: tn('forfaits.group_avail', avail, { total }) };
  const excludedTip = excludedTipText(summary);
  if (excludedTip) sentenceAttrs.title = excludedTip;

  if (folded) {
    return h('button', {
      class: `pl-group-head is-folded${collapsed ? ' is-collapsed' : ''}`,
      type: 'button',
      dataset: { tierToggle: tier },
      'aria-expanded': collapsed ? 'false' : 'true',
      'aria-label': actionLabel,
      title: actionLabel,
      onclick: onToggle,
    },
    h('span', { class: 'pl-group-lbl', text: label }),
    h('span', { class: `pl-group-mini-pct is-${tone}`, ...sentenceAttrs }),
    h('span', { class: 'pl-group-chev', 'aria-hidden': 'true' }, chevronHorizSvg(collapsed)));
  }

  return h('button', {
    class: `pl-group-head${collapsed ? ' is-collapsed' : ''}`,
    type: 'button',
    dataset: { tierToggle: tier },
    'aria-expanded': collapsed ? 'false' : 'true',
    'aria-label': actionLabel,
    title: actionLabel,
    onclick: onToggle,
  },
  h('span', { class: 'pl-group-top' },
    h('span', { class: 'pl-group-lbl', text: label }),
    h('span', { class: 'pl-group-chev', 'aria-hidden': 'true' }, chevronHorizSvg(collapsed))),
  h('span', { class: 'pl-group-bar', 'aria-hidden': 'true' },
    h('span', { class: `pl-group-fill is-${tone}`, style: `width:${barWidth}%` })),
  h('span', { class: 'pl-group-sub' }, h('span', sentenceAttrs)));
}
