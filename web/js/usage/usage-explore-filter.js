// @ts-check
/*
 * Odea v2 — usage-explore-filter.js:
 * Mounts and updates the Usage exploration filter bar in place so background refreshes
 * and filter selections never destroy or close an open `<select>` dropdown.
 * Native ES module, no build tool; zero innerHTML.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3BillingTier} Apiv3BillingTier */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel} Apiv3CognitiveLevel */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric} Apiv3UsageMetric */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageWindowName} Apiv3UsageWindowName */
/** @typedef {import('./usage-explore-pure.js').ExploreFilterState} ExploreFilterState */
/** @typedef {import('./usage-explore-view-pure.js').ExploreFilterOptionsCache} ExploreFilterOptionsCache */
/** @typedef {import('./usage-explore-view-pure.js').UiUsageResponse} UiUsageResponse */

import { formatShortDayTime } from '../core/formats-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { appendAll, clear, h } from '../core/core.js';
import { toolDisplayName } from '../core/outils.js';
import {
  EXPLORE_LEVELS,
  EXPLORE_METRICS,
  EXPLORE_ORIGINS,
  EXPLORE_WINDOWS,
  MEASURE_META,
  exploreLevelLabel,
  formatSliceSpan,
  hasActiveExploreFilters,
  originLabel,
  toParisDateTimeInput,
} from './usage-explore-pure.js';
import { resolveExploreFilterOptions } from './usage-explore-view-pure.js';

/**
 * @typedef {object} FilterBarState
 * @property {ExploreFilterState} filter
 * @property {UiUsageResponse | null} data
 * @property {ExploreFilterOptionsCache | null} optionsCache
 * @property {boolean} rangeOpen
 * @property {string} rangeError
 * @property {{ from: string, to: string }} rangeDraft
 * @property {{ pop: HTMLElement | null, btn: HTMLElement | null }} [rangeRefs]
 */

/**
 * @typedef {object} FilterBarCallbacks
 * @property {(next: ExploreFilterState, opts?: { reload?: boolean }) => void} onUpdate
 * @property {() => void} onToggleRange
 * @property {(fromRaw: string, toRaw: string) => void} onApplyRange
 * @property {(fromRaw: string, toRaw: string) => void} onRangeDraftChange
 * @property {() => void} onClearSlice
 * @property {() => void} onResetAll
 */

/** @typedef {{ sig: string, pending: { options: Array<{ value: string, label: string }>, value: string } | null }} SelectSyncMeta */

/** @param {Array<{ value: string, label: string }>} options @returns {string} */
function optionsSignature(options) {
  return options.map((o) => `${o.value}\u0000${o.label}`).join('\n');
}

/** @param {HTMLSelectElement} select @returns {boolean} */
function isSelectFocused(select) {
  return typeof document !== 'undefined' && document.activeElement === select;
}

/**
 * Updates a `<select>` element's `<option>` nodes in place only when options changed and
 * the control is not currently focused/open.
 * @param {HTMLSelectElement} select
 * @param {Array<{ value: string, label: string }>} options
 * @param {string} currentValue
 * @param {SelectSyncMeta} meta
 */
function syncSelectOptions(select, options, currentValue, meta) {
  const sig = optionsSignature(options);
  if (isSelectFocused(select)) {
    meta.pending = { options, value: currentValue };
    return;
  }
  meta.pending = null;
  if (sig !== meta.sig) {
    meta.sig = sig;
    appendAll(clear(select), options.map((opt) => h('option', {
      value: opt.value,
      selected: opt.value === currentValue,
      text: opt.label,
    })));
  }
  if (select.value !== currentValue) {
    select.value = currentValue;
  }
}

/**
 * @param {string} ariaLabel
 * @param {(val: string) => void} onChange
 * @param {() => void} onBlur
 * @returns {{ wrap: HTMLElement, labelEl: HTMLElement, select: HTMLSelectElement }}
 */
function createSelectField(ariaLabel, onChange, onBlur) {
  const labelEl = h('span', { class: 'ue-field-lbl', text: ariaLabel });
  const select = /** @type {HTMLSelectElement} */ (h('select', {
    class: 'ue-select',
    'aria-label': ariaLabel,
    onchange: () => onChange(select.value),
    onblur: onBlur,
  }));
  return { wrap: h('label', { class: 'ue-field' }, labelEl, select), labelEl, select };
}

/**
 * @param {FilterBarState} state
 * @param {FilterBarCallbacks} cb
 * @returns {{ pop: HTMLElement, errEl: HTMLElement }}
 */
function buildRangePopover(state, cb) {
  const { filter, data, rangeError, rangeDraft } = state;
  const fromInit = rangeDraft.from || toParisDateTimeInput(filter.from || (data && data.filter && data.filter.from) || (data && data.since));
  const toInit = rangeDraft.to || toParisDateTimeInput(filter.to || (data && data.filter && data.filter.to) || (data && data.until));
  const fInp = /** @type {HTMLInputElement} */ (h('input', {
    type: 'datetime-local',
    class: 'ue-range-inp',
    value: fromInit,
    'aria-label': tr('usage_explore.range_from'),
  }));
  const tInp = /** @type {HTMLInputElement} */ (h('input', {
    type: 'datetime-local',
    class: 'ue-range-inp',
    value: toInit,
    'aria-label': tr('usage_explore.range_to'),
  }));
  fInp.addEventListener('input', () => cb.onRangeDraftChange(fInp.value, tInp.value));
  tInp.addEventListener('input', () => cb.onRangeDraftChange(fInp.value, tInp.value));
  const errEl = h('p', { class: 'ue-range-err', hidden: !rangeError, text: rangeError });
  const pop = h('div', { class: 'ue-range-pop', role: 'dialog', 'aria-label': tr('usage_explore.win_custom') },
    h('label', { class: 'ue-range-field' }, h('span', { text: tr('usage_explore.range_from') }), fInp),
    h('label', { class: 'ue-range-field' }, h('span', { text: tr('usage_explore.range_to') }), tInp),
    errEl,
    h('div', { class: 'ue-range-acts' },
      h('button', { type: 'button', class: 'btn small', onclick: cb.onToggleRange, text: tr('filters.done') }),
      h('button', {
        type: 'button',
        class: 'btn small primary',
        onclick: () => cb.onApplyRange(fInp.value, tInp.value),
        text: tr('usage_explore.range_apply'),
      })));
  return { pop, errEl };
}

/** @param {ExploreFilterState} filter @param {UiUsageResponse | null} data @returns {string} */
function customRangeLabel(filter, data) {
  if (filter.window !== 'custom') return tr('usage_explore.win_custom');
  const fromIso = filter.from || (data && data.filter && data.filter.from) || (data && data.since) || null;
  const toIso = filter.to || (data && data.filter && data.filter.to) || (data && data.until) || null;
  const sinceTxt = fromIso ? formatShortDayTime(new Date(fromIso)) : '—';
  const untilTxt = toIso ? formatShortDayTime(new Date(toIso)) : '—';
  return `${sinceTxt} → ${untilTxt}`;
}

/**
 * Builds the four filter `<select>` fields and their deferred-sync metadata.
 * @param {() => ExploreFilterState | null} getFilter
 * @param {FilterBarCallbacks} cb
 */
function createSelectFields(getFilter, cb) {
  /** @type {Record<'account' | 'project' | 'tool' | 'level', SelectSyncMeta>} */
  const selectMeta = {
    account: { sig: '', pending: null },
    project: { sig: '', pending: null },
    tool: { sig: '', pending: null },
    level: { sig: '', pending: null },
  };
  /** @param {'account' | 'project' | 'tool' | 'level'} key @param {HTMLSelectElement} select */
  const flush = (key, select) => {
    const p = selectMeta[key].pending;
    if (p) syncSelectOptions(select, p.options, p.value, selectMeta[key]);
  };
  const accountField = createSelectField(
    tr('usage_explore.account_label'),
    (val) => { const cur = getFilter(); if (cur) cb.onUpdate({ ...cur, toolAccountId: val ? Number(val) : null }); },
    () => flush('account', accountField.select),
  );
  const projectField = createSelectField(
    tr('usage_explore.project_label'),
    (val) => { const cur = getFilter(); if (cur) cb.onUpdate({ ...cur, project: val || null }); },
    () => flush('project', projectField.select),
  );
  const toolField = createSelectField(
    tr('usage_explore.tool_label'),
    (val) => { const cur = getFilter(); if (cur) cb.onUpdate({ ...cur, tool: val || null }); },
    () => flush('tool', toolField.select),
  );
  const levelField = createSelectField(
    tr('usage_explore.level_label'),
    (val) => { const cur = getFilter(); if (cur) cb.onUpdate({ ...cur, level: val ? /** @type {Apiv3CognitiveLevel} */ (val) : null }); },
    () => flush('level', levelField.select),
  );
  return { accountField, projectField, toolField, levelField, selectMeta };
}

/**
 * Builds the persistent filter bar DOM nodes and select sync metadata.
 * @param {() => ExploreFilterState | null} getFilter
 * @param {FilterBarCallbacks} cb
 */
function createFilterBarDom(getFilter, cb) {
  const periodLbl = h('span', { class: 'ue-field-lbl', text: tr('usage_explore.period_label') });
  const periodGroup = h('div', { class: 'ue-chips', role: 'group', 'aria-label': tr('usage_explore.period_label') });
  /** @type {Map<Apiv3UsageWindowName, HTMLButtonElement>} */
  const periodBtns = new Map();
  for (const w of EXPLORE_WINDOWS) {
    const btn = /** @type {HTMLButtonElement} */ (h('button', {
      type: 'button',
      class: 'ue-chip',
      'aria-pressed': 'false',
      onclick: () => {
        const cur = getFilter();
        if (cur) cb.onUpdate({ ...cur, window: w, from: null, to: null, sliceFrom: null, sliceTo: null });
      },
      text: tr(`usage_explore.win_${w}`),
    }));
    periodBtns.set(w, btn);
    periodGroup.appendChild(btn);
  }

  const rangeBtn = /** @type {HTMLButtonElement} */ (h('button', {
    type: 'button',
    class: 'ue-chip',
    'aria-haspopup': 'dialog',
    'aria-expanded': 'false',
    onclick: cb.onToggleRange,
    text: tr('usage_explore.win_custom'),
  }));
  const rangeWrap = h('div', { class: 'ue-range-wrap' }, rangeBtn);

  const originLbl = h('span', { class: 'ue-field-lbl', text: tr('usage_explore.origin_label') });
  const originGroup = h('div', { class: 'ue-chips', role: 'group', 'aria-label': tr('usage_explore.origin_label') });
  const originAllBtn = /** @type {HTMLButtonElement} */ (h('button', {
    type: 'button',
    class: 'ue-chip',
    'aria-pressed': 'false',
    onclick: () => { const cur = getFilter(); if (cur) cb.onUpdate({ ...cur, billingTier: null }); },
    text: tr('usage_explore.origin_all'),
  }));
  originGroup.appendChild(originAllBtn);
  /** @type {Map<Apiv3BillingTier, HTMLButtonElement>} */
  const originBtns = new Map();
  for (const tier of EXPLORE_ORIGINS) {
    const btn = /** @type {HTMLButtonElement} */ (h('button', {
      type: 'button',
      class: 'ue-chip',
      'aria-pressed': 'false',
      onclick: () => {
        const cur = getFilter();
        if (cur) cb.onUpdate({ ...cur, billingTier: cur.billingTier === tier ? null : tier });
      },
      text: originLabel(tier),
    }));
    originBtns.set(tier, btn);
    originGroup.appendChild(btn);
  }

  const { accountField, projectField, toolField, levelField, selectMeta } = createSelectFields(getFilter, cb);

  const metricLbl = h('span', { class: 'ue-field-lbl', text: tr('usage_explore.metric_label') });
  const metricGroup = h('div', { class: 'ue-chips', role: 'group', 'aria-label': tr('usage_explore.metric_label') });
  /** @type {Map<Apiv3UsageMetric, HTMLButtonElement>} */
  const metricBtns = new Map();
  for (const m of EXPLORE_METRICS) {
    const btn = /** @type {HTMLButtonElement} */ (h('button', {
      type: 'button',
      class: 'ue-chip',
      title: tr(MEASURE_META[m].tipKey),
      'aria-pressed': 'false',
      onclick: () => { const cur = getFilter(); if (cur) cb.onUpdate({ ...cur, metric: m }); },
      text: tr(MEASURE_META[m].labelKey),
    }));
    metricBtns.set(m, btn);
    metricGroup.appendChild(btn);
  }

  const activeWrap = h('div', { class: 'ue-fb-active', hidden: true });
  const section = h('section', { class: 'panel ue-filter-bar', role: 'search', 'aria-label': tr('usage_explore.filters_aria') },
    h('div', { class: 'ue-fb-row' },
      h('div', { class: 'ue-fb-group' }, periodLbl, periodGroup, rangeWrap),
      h('div', { class: 'ue-fb-group' }, originLbl, originGroup)),
    h('div', { class: 'ue-fb-row' },
      h('div', { class: 'ue-fb-selects' }, accountField.wrap, projectField.wrap, toolField.wrap, levelField.wrap),
      h('div', { class: 'ue-fb-group' }, metricLbl, metricGroup),
      activeWrap));

  return {
    section, periodLbl, periodGroup, periodBtns, rangeBtn, rangeWrap,
    originLbl, originGroup, originAllBtn, originBtns,
    accountField, projectField, toolField, levelField, selectMeta,
    metricLbl, metricGroup, metricBtns, activeWrap,
    /** @type {{ pop: HTMLElement, errEl: HTMLElement } | null} */
    popView: null,
  };
}

/** @typedef {ReturnType<typeof createFilterBarDom>} FilterBarDom */

/** @param {FilterBarDom} dom @param {FilterBarState} state @param {FilterBarCallbacks} cb */
function syncFilterBarDom(dom, state, cb) {
  const { filter, data, optionsCache } = state;
  for (const [w, btn] of dom.periodBtns) {
    const on = filter.window === w;
    btn.classList.toggle('is-on', on);
    btn.setAttribute('aria-pressed', on ? 'true' : 'false');
  }
  const rangeOn = filter.window === 'custom' || state.rangeOpen;
  dom.rangeBtn.classList.toggle('is-on', rangeOn);
  dom.rangeBtn.setAttribute('aria-expanded', state.rangeOpen ? 'true' : 'false');
  dom.rangeBtn.textContent = customRangeLabel(filter, data);

  if (state.rangeOpen) {
    if (!dom.popView) {
      dom.popView = buildRangePopover(state, cb);
      dom.rangeWrap.appendChild(dom.popView.pop);
    } else {
      dom.popView.errEl.textContent = state.rangeError;
      dom.popView.errEl.hidden = !state.rangeError;
    }
  } else if (dom.popView) {
    if (dom.popView.pop.parentNode === dom.rangeWrap) dom.rangeWrap.removeChild(dom.popView.pop);
    dom.popView = null;
  }
  if (state.rangeRefs) {
    state.rangeRefs.btn = dom.rangeBtn;
    state.rangeRefs.pop = dom.popView ? dom.popView.pop : null;
  }

  const originAll = filter.billingTier == null;
  dom.originAllBtn.classList.toggle('is-on', originAll);
  dom.originAllBtn.setAttribute('aria-pressed', originAll ? 'true' : 'false');
  for (const [tier, btn] of dom.originBtns) {
    const on = filter.billingTier === tier;
    btn.classList.toggle('is-on', on);
    btn.setAttribute('aria-pressed', on ? 'true' : 'false');
  }
  for (const [m, btn] of dom.metricBtns) {
    const on = filter.metric === m;
    btn.classList.toggle('is-on', on);
    btn.setAttribute('aria-pressed', on ? 'true' : 'false');
  }

  const opts = resolveExploreFilterOptions(data, filter, optionsCache);
  syncSelectOptions(dom.accountField.select, [
    { value: '', label: tr('usage_explore.account_all') },
    ...opts.accounts.map((a) => ({ value: String(a.id), label: a.label })),
  ], filter.toolAccountId ? String(filter.toolAccountId) : '', dom.selectMeta.account);
  syncSelectOptions(dom.projectField.select, [
    { value: '', label: tr('usage_explore.project_all') },
    ...opts.projects.map((p) => ({ value: p, label: p })),
  ], filter.project || '', dom.selectMeta.project);
  syncSelectOptions(dom.toolField.select, [
    { value: '', label: tr('usage_explore.tool_all') },
    ...opts.tools.map((tl) => ({ value: tl, label: toolDisplayName(tl) || tl })),
  ], filter.tool || '', dom.selectMeta.tool);
  syncSelectOptions(dom.levelField.select, [
    { value: '', label: tr('usage_explore.level_all') },
    ...EXPLORE_LEVELS.map((lv) => ({ value: lv, label: exploreLevelLabel(lv) })),
  ], filter.level || '', dom.selectMeta.level);

  const hasSlice = Boolean(filter.sliceFrom && filter.sliceTo);
  const hasFilters = hasActiveExploreFilters(filter);
  dom.activeWrap.hidden = !hasSlice && !hasFilters;
  clear(dom.activeWrap);
  if (hasSlice && filter.sliceFrom && filter.sliceTo) {
    dom.activeWrap.appendChild(h('button', {
      type: 'button',
      class: 'ue-slice-pill',
      dataset: { ueClearSlice: '1' },
      title: tr('usage_explore.slice_clear'),
      onclick: cb.onClearSlice,
    },
    h('span', { text: tp('usage_explore.slice_chip', formatSliceSpan(filter.sliceFrom, filter.sliceTo)) }),
    h('strong', { 'aria-hidden': 'true', text: '×' })));
  }
  if (hasFilters) {
    dom.activeWrap.appendChild(h('button', {
      type: 'button',
      class: 'ue-reset-btn',
      onclick: cb.onResetAll,
      text: tr('usage_explore.clear_filters'),
    }));
  }
}

/** @param {FilterBarDom} dom @param {FilterBarState} state @param {FilterBarCallbacks} cb */
function refreshFilterBarLabels(dom, state, cb) {
  dom.section.setAttribute('aria-label', tr('usage_explore.filters_aria'));
  dom.periodLbl.textContent = tr('usage_explore.period_label');
  dom.periodGroup.setAttribute('aria-label', tr('usage_explore.period_label'));
  for (const [w, btn] of dom.periodBtns) btn.textContent = tr(`usage_explore.win_${w}`);
  dom.originLbl.textContent = tr('usage_explore.origin_label');
  dom.originGroup.setAttribute('aria-label', tr('usage_explore.origin_label'));
  dom.originAllBtn.textContent = tr('usage_explore.origin_all');
  for (const [tier, btn] of dom.originBtns) btn.textContent = originLabel(tier);
  dom.accountField.labelEl.textContent = tr('usage_explore.account_label');
  dom.accountField.select.setAttribute('aria-label', tr('usage_explore.account_label'));
  dom.projectField.labelEl.textContent = tr('usage_explore.project_label');
  dom.projectField.select.setAttribute('aria-label', tr('usage_explore.project_label'));
  dom.toolField.labelEl.textContent = tr('usage_explore.tool_label');
  dom.toolField.select.setAttribute('aria-label', tr('usage_explore.tool_label'));
  dom.levelField.labelEl.textContent = tr('usage_explore.level_label');
  dom.levelField.select.setAttribute('aria-label', tr('usage_explore.level_label'));
  dom.metricLbl.textContent = tr('usage_explore.metric_label');
  dom.metricGroup.setAttribute('aria-label', tr('usage_explore.metric_label'));
  for (const [m, btn] of dom.metricBtns) {
    btn.textContent = tr(MEASURE_META[m].labelKey);
    btn.setAttribute('title', tr(MEASURE_META[m].tipKey));
  }
  if (dom.popView) {
    if (dom.popView.pop.parentNode === dom.rangeWrap) dom.rangeWrap.removeChild(dom.popView.pop);
    dom.popView = null;
  }
  syncFilterBarDom(dom, state, cb);
}

/**
 * Mounts a persistent Usage filter bar into `hostEl` and returns `{ update, updateLabels, hasFocusedSelect }`.
 * Updating state modifies attributes/options in place without tearing down the bar DOM.
 * @param {HTMLElement} hostEl
 * @param {FilterBarCallbacks} cb
 */
export function mountFilterBar(hostEl, cb) {
  /** @type {ExploreFilterState | null} */
  let currentFilter = null;
  const dom = createFilterBarDom(() => currentFilter, cb);
  appendAll(clear(hostEl), [dom.section]);
  return {
    /** @param {FilterBarState} state */
    update(state) {
      currentFilter = state.filter;
      syncFilterBarDom(dom, state, cb);
    },
    /** @param {FilterBarState} state */
    updateLabels(state) {
      currentFilter = state.filter;
      refreshFilterBarLabels(dom, state, cb);
    },
    hasFocusedSelect: () => [
      dom.accountField.select,
      dom.projectField.select,
      dom.toolField.select,
      dom.levelField.select,
    ].some(isSelectFocused),
  };
}
