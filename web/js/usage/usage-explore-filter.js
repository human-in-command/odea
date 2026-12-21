// @ts-check
/*
 * Odea v2 — usage-explore-filter.js:
 * Renders the Usage exploration filter bar and custom range popover.
 * Native ES module, no build tool; zero innerHTML.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel} Apiv3CognitiveLevel */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {Reply<'GET /api/v3/ui/usage'>} UiUsageResponse */
/** @typedef {import('./usage-explore-pure.js').ExploreFilterState} ExploreFilterState */

import { formatShortDayTime } from '../core/formats-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { h } from '../core/core.js';
import { toolDisplayName } from '../core/outils.js';
import {
  EXPLORE_LEVELS,
  EXPLORE_METRICS,
  EXPLORE_ORIGINS,
  EXPLORE_WINDOWS,
  MEASURE_META,
  exploreLevelLabel,
  extractExploreFilterOptions,
  formatSliceSpan,
  hasActiveExploreFilters,
  originLabel,
  toParisDateTimeInput,
} from './usage-explore-pure.js';

/**
 * @param {string} label
 * @param {string} ariaLabel
 * @param {Array<{ value: string, label: string }>} options
 * @param {string} currentValue
 * @param {(next: string) => void} onChange
 * @returns {HTMLElement}
 */
function buildSelectControl(label, ariaLabel, options, currentValue, onChange) {
  const select = /** @type {HTMLSelectElement} */ (h('select', {
    class: 'ue-select',
    'aria-label': ariaLabel,
    onchange: () => onChange(select.value),
  }, options.map((opt) => h('option', {
    value: opt.value,
    selected: opt.value === currentValue,
    text: opt.label,
  }))));
  return h('label', { class: 'ue-field' },
    h('span', { class: 'ue-field-lbl', text: label }),
    select);
}

/**
 * @param {ExploreFilterState} filter
 * @param {UiUsageResponse | null} data
 * @param {string} rangeError
 * @param {() => void} onToggleRange
 * @param {(fromRaw: string, toRaw: string) => void} onApplyRange
 * @returns {HTMLElement}
 */
function buildRangePopover(filter, data, rangeError, onToggleRange, onApplyRange) {
  const fInp = /** @type {HTMLInputElement} */ (h('input', {
    type: 'datetime-local',
    class: 'ue-range-inp',
    value: toParisDateTimeInput(filter.from || (data && data.filter && data.filter.from) || (data && data.since)),
    'aria-label': tr('usage_explore.range_from'),
  }));
  const tInp = /** @type {HTMLInputElement} */ (h('input', {
    type: 'datetime-local',
    class: 'ue-range-inp',
    value: toParisDateTimeInput(filter.to || (data && data.filter && data.filter.to) || (data && data.until)),
    'aria-label': tr('usage_explore.range_to'),
  }));
  return h('div', { class: 'ue-range-pop', role: 'dialog', 'aria-label': tr('usage_explore.win_custom') },
    h('label', { class: 'ue-range-field' }, h('span', { text: tr('usage_explore.range_from') }), fInp),
    h('label', { class: 'ue-range-field' }, h('span', { text: tr('usage_explore.range_to') }), tInp),
    rangeError ? h('p', { class: 'ue-range-err', text: rangeError }) : null,
    h('div', { class: 'ue-range-acts' },
      h('button', { type: 'button', class: 'btn small', onclick: onToggleRange, text: tr('filters.done') }),
      h('button', {
        type: 'button',
        class: 'btn small primary',
        onclick: () => onApplyRange(fInp.value, tInp.value),
        text: tr('usage_explore.range_apply'),
      })));
}

/**
 * Renders the single filter bar (Point 5) right above Rhythm, Compare, and Notable sessions.
 * @param {object} opts
 * @param {ExploreFilterState} opts.filter
 * @param {UiUsageResponse | null} opts.data
 * @param {boolean} opts.rangeOpen
 * @param {string} opts.rangeError
 * @param {(next: ExploreFilterState, opts?: { reload?: boolean }) => void} opts.onUpdate
 * @param {() => void} opts.onToggleRange
 * @param {(fromRaw: string, toRaw: string) => void} opts.onApplyRange
 * @param {() => void} opts.onClearSlice
 * @param {() => void} opts.onResetAll
 * @param {{ pop: HTMLElement | null, btn: HTMLElement | null }} [opts.rangeRefs]
 * @returns {HTMLElement}
 */
export function renderFilterBar({
  filter, data, rangeOpen, rangeError, onUpdate, onToggleRange, onApplyRange, onClearSlice, onResetAll, rangeRefs,
}) {
  const opts = extractExploreFilterOptions(data, filter);
  const sinceTxt = data && data.filter ? formatShortDayTime(new Date(data.filter.from)) : '—';
  const untilTxt = data && data.filter ? formatShortDayTime(new Date(data.filter.to)) : '—';
  const rangePopover = rangeOpen ? buildRangePopover(filter, data, rangeError, onToggleRange, onApplyRange) : null;
  const rangeBtn = h('button', {
    type: 'button',
    class: `ue-chip${filter.window === 'custom' || rangeOpen ? ' is-on' : ''}`,
    'aria-haspopup': 'dialog',
    'aria-expanded': rangeOpen ? 'true' : 'false',
    onclick: onToggleRange,
    text: filter.window === 'custom' ? `${sinceTxt} → ${untilTxt}` : tr('usage_explore.win_custom'),
  });
  if (rangeRefs) {
    rangeRefs.btn = rangeBtn;
    rangeRefs.pop = rangePopover;
  }

  const slicePill = filter.sliceFrom && filter.sliceTo ? h('button', {
    type: 'button',
    class: 'ue-slice-pill',
    dataset: { ueClearSlice: '1' },
    title: tr('usage_explore.slice_clear'),
    onclick: onClearSlice,
  }, h('span', { text: tp('usage_explore.slice_chip', formatSliceSpan(filter.sliceFrom, filter.sliceTo)) }),
  h('strong', { 'aria-hidden': 'true', text: '×' })) : null;

  const accountOpts = [
    { value: '', label: tr('usage_explore.account_all') },
    ...opts.accounts.map((a) => ({ value: String(a.id), label: a.label })),
  ];
  const projectOpts = [
    { value: '', label: tr('usage_explore.project_all') },
    ...opts.projects.map((p) => ({ value: p, label: p })),
  ];
  const toolOpts = [
    { value: '', label: tr('usage_explore.tool_all') },
    ...opts.tools.map((tl) => ({ value: tl, label: toolDisplayName(tl) || tl })),
  ];
  const levelOpts = [
    { value: '', label: tr('usage_explore.level_all') },
    ...EXPLORE_LEVELS.map((lv) => ({ value: lv, label: exploreLevelLabel(lv) })),
  ];

  return h('section', { class: 'panel ue-filter-bar', role: 'search', 'aria-label': tr('usage_explore.filters_aria') },
    h('div', { class: 'ue-fb-row' },
      h('div', { class: 'ue-fb-group' },
        h('span', { class: 'ue-field-lbl', text: tr('usage_explore.period_label') }),
        h('div', { class: 'ue-chips', role: 'group', 'aria-label': tr('usage_explore.period_label') },
          EXPLORE_WINDOWS.map((w) => h('button', {
            type: 'button',
            class: `ue-chip${filter.window === w ? ' is-on' : ''}`,
            'aria-pressed': filter.window === w ? 'true' : 'false',
            onclick: () => onUpdate({ ...filter, window: w, from: null, to: null, sliceFrom: null, sliceTo: null }),
            text: tr(`usage_explore.win_${w}`),
          }))),
        h('div', { class: 'ue-range-wrap' },
          rangeBtn,
          rangePopover)),
      h('div', { class: 'ue-fb-group' },
        h('span', { class: 'ue-field-lbl', text: tr('usage_explore.origin_label') }),
        h('div', { class: 'ue-chips', role: 'group', 'aria-label': tr('usage_explore.origin_label') },
          h('button', {
            type: 'button',
            class: `ue-chip${filter.billingTier == null ? ' is-on' : ''}`,
            'aria-pressed': filter.billingTier == null ? 'true' : 'false',
            onclick: () => onUpdate({ ...filter, billingTier: null }),
            text: tr('usage_explore.origin_all'),
          }),
          EXPLORE_ORIGINS.map((tier) => h('button', {
            type: 'button',
            class: `ue-chip${filter.billingTier === tier ? ' is-on' : ''}`,
            'aria-pressed': filter.billingTier === tier ? 'true' : 'false',
            onclick: () => onUpdate({ ...filter, billingTier: filter.billingTier === tier ? null : tier }),
            text: originLabel(tier),
          }))))),
    h('div', { class: 'ue-fb-row' },
      h('div', { class: 'ue-fb-selects' },
        buildSelectControl(tr('usage_explore.account_label'), tr('usage_explore.account_label'), accountOpts,
          filter.toolAccountId ? String(filter.toolAccountId) : '',
          (val) => onUpdate({ ...filter, toolAccountId: val ? Number(val) : null })),
        buildSelectControl(tr('usage_explore.project_label'), tr('usage_explore.project_label'), projectOpts,
          filter.project || '',
          (val) => onUpdate({ ...filter, project: val || null })),
        buildSelectControl(tr('usage_explore.tool_label'), tr('usage_explore.tool_label'), toolOpts,
          filter.tool || '',
          (val) => onUpdate({ ...filter, tool: val || null })),
        buildSelectControl(tr('usage_explore.level_label'), tr('usage_explore.level_label'), levelOpts,
          filter.level || '',
          (val) => onUpdate({ ...filter, level: val ? /** @type {Apiv3CognitiveLevel} */ (val) : null }))),
      h('div', { class: 'ue-fb-group' },
        h('span', { class: 'ue-field-lbl', text: tr('usage_explore.metric_label') }),
        h('div', { class: 'ue-chips', role: 'group', 'aria-label': tr('usage_explore.metric_label') },
          EXPLORE_METRICS.map((m) => h('button', {
            type: 'button',
            class: `ue-chip${filter.metric === m ? ' is-on' : ''}`,
            title: tr(MEASURE_META[m].tipKey),
            'aria-pressed': filter.metric === m ? 'true' : 'false',
            onclick: () => onUpdate({ ...filter, metric: m }),
            text: tr(MEASURE_META[m].labelKey),
          })))),
      (slicePill || hasActiveExploreFilters(filter)) ? h('div', { class: 'ue-fb-active' },
        slicePill,
        hasActiveExploreFilters(filter) ? h('button', {
          type: 'button',
          class: 'ue-reset-btn',
          onclick: onResetAll,
          text: tr('usage_explore.clear_filters'),
        }) : null) : null));
}
