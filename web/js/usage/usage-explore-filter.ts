
export type Apiv3BillingTier = import('../../../tests/front/types/api.generated.js').Apiv3BillingTier;
export type Apiv3CognitiveLevel = import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel;
export type Apiv3UsageMetric = import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric;
export type Apiv3UsageWindowName = import('../../../tests/front/types/api.generated.js').Apiv3UsageWindowName;
export type ExploreFilterState = import('./usage-explore-pure.ts').ExploreFilterState;
export type ExploreFilterOptionsCache = import('./usage-explore-view-pure.ts').ExploreFilterOptionsCache;
export type UiUsageResponse = import('./usage-explore-view-pure.ts').UiUsageResponse;

import { formatShortDayTime } from '../core/formats-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { appendAll, clear, h } from '../core/core.js';
import { toolDisplayName } from '../core/tools.js';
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
} from './usage-explore-pure.ts';
import { resolveExploreFilterOptions } from './usage-explore-view-pure.ts';

export type FilterBarState = {
  filter: ExploreFilterState;
  data: UiUsageResponse | null;
  optionsCache: ExploreFilterOptionsCache | null;
  rangeOpen: boolean;
  rangeError: string;
  rangeDraft: { from: string, to: string };
  rangeRefs?: { pop: HTMLElement | null, btn: HTMLElement | null };
};

export type FilterBarCallbacks = {
  onUpdate: (next: ExploreFilterState, opts?: { reload?: boolean }) => void;
  onToggleRange: () => void;
  onApplyRange: (fromRaw: string, toRaw: string) => void;
  onRangeDraftChange: (fromRaw: string, toRaw: string) => void;
  onClearSlice: () => void;
  onResetAll: () => void;
};

export type SelectSyncMeta = { sig: string, pending: { options: Array<{ value: string, label: string }>, value: string } | null };

function optionsSignature(options: Array<{ value: string, label: string }>): string {
  return options.map((o) => `${o.value}\u0000${o.label}`).join('\n');
}

function isSelectFocused(select: HTMLSelectElement): boolean {
  return typeof document !== 'undefined' && document.activeElement === select;
}

/** Skip rewriting <option> nodes while focused so an open dropdown stays open. */
function syncSelectOptions(select: HTMLSelectElement, options: Array<{ value: string, label: string }>, currentValue: string, meta: SelectSyncMeta) {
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

function createSelectField(ariaLabel: string, onChange: (val: string) => void, onBlur: () => void): { wrap: HTMLElement, labelEl: HTMLElement, select: HTMLSelectElement } {
  const labelEl = h('span', { class: 'ue-field-lbl', text: ariaLabel });
  const select = (h('select', {
    class: 'ue-select',
    'aria-label': ariaLabel,
    onchange: () => onChange(select.value),
    onblur: onBlur,
  }) as HTMLSelectElement);
  return { wrap: h('label', { class: 'ue-field' }, labelEl, select), labelEl, select };
}

function buildRangePopover(state: FilterBarState, cb: FilterBarCallbacks): { pop: HTMLElement, errEl: HTMLElement } {
  const { filter, data, rangeError, rangeDraft } = state;
  const fromInit = rangeDraft.from || toParisDateTimeInput(filter.from || (data && data.filter && data.filter.from) || (data && data.since));
  const toInit = rangeDraft.to || toParisDateTimeInput(filter.to || (data && data.filter && data.filter.to) || (data && data.until));
  const fInp = (h('input', {
    type: 'datetime-local',
    class: 'ue-range-inp',
    value: fromInit,
    'aria-label': tr('usage_explore.range_from'),
  }) as HTMLInputElement);
  const tInp = (h('input', {
    type: 'datetime-local',
    class: 'ue-range-inp',
    value: toInit,
    'aria-label': tr('usage_explore.range_to'),
  }) as HTMLInputElement);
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

function customRangeLabel(filter: ExploreFilterState, data: UiUsageResponse | null): string {
  if (filter.window !== 'custom') return tr('usage_explore.win_custom');
  const fromIso = filter.from || (data && data.filter && data.filter.from) || (data && data.since) || null;
  const toIso = filter.to || (data && data.filter && data.filter.to) || (data && data.until) || null;
  const sinceTxt = fromIso ? formatShortDayTime(new Date(fromIso)) : '—';
  const untilTxt = toIso ? formatShortDayTime(new Date(toIso)) : '—';
  return `${sinceTxt} → ${untilTxt}`;
}

function createSelectFields(getFilter: () => ExploreFilterState | null, cb: FilterBarCallbacks) {
  const selectMeta: Record<'account' | 'project' | 'tool' | 'level', SelectSyncMeta> = {
    account: { sig: '', pending: null },
    project: { sig: '', pending: null },
    tool: { sig: '', pending: null },
    level: { sig: '', pending: null },
  };
  const flush = (key: 'account' | 'project' | 'tool' | 'level', select: HTMLSelectElement) => {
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
    (val) => { const cur = getFilter(); if (cur) cb.onUpdate({ ...cur, level: val ? (val as Apiv3CognitiveLevel) : null }); },
    () => flush('level', levelField.select),
  );
  return { accountField, projectField, toolField, levelField, selectMeta };
}

function createFilterBarDom(getFilter: () => ExploreFilterState | null, cb: FilterBarCallbacks) {
  const periodLbl = h('span', { class: 'ue-field-lbl', text: tr('usage_explore.period_label') });
  const periodGroup = h('div', { class: 'ue-chips', role: 'group', 'aria-label': tr('usage_explore.period_label') });
  const periodBtns: Map<Apiv3UsageWindowName, HTMLButtonElement> = new Map();
  for (const w of EXPLORE_WINDOWS) {
    const btn = (h('button', {
      type: 'button',
      class: 'ue-chip',
      'aria-pressed': 'false',
      onclick: () => {
        const cur = getFilter();
        if (cur) cb.onUpdate({ ...cur, window: w, from: null, to: null, sliceFrom: null, sliceTo: null });
      },
      text: tr(`usage_explore.win_${w}`),
    }) as HTMLButtonElement);
    periodBtns.set(w, btn);
    periodGroup.appendChild(btn);
  }

  const rangeBtn = (h('button', {
    type: 'button',
    class: 'ue-chip',
    'aria-haspopup': 'dialog',
    'aria-expanded': 'false',
    onclick: cb.onToggleRange,
    text: tr('usage_explore.win_custom'),
  }) as HTMLButtonElement);
  const rangeWrap = h('div', { class: 'ue-range-wrap' }, rangeBtn);

  const originLbl = h('span', { class: 'ue-field-lbl', text: tr('usage_explore.origin_label') });
  const originGroup = h('div', { class: 'ue-chips', role: 'group', 'aria-label': tr('usage_explore.origin_label') });
  const originAllBtn = (h('button', {
    type: 'button',
    class: 'ue-chip',
    'aria-pressed': 'false',
    onclick: () => { const cur = getFilter(); if (cur) cb.onUpdate({ ...cur, billingTier: null }); },
    text: tr('usage_explore.origin_all'),
  }) as HTMLButtonElement);
  originGroup.appendChild(originAllBtn);
  const originBtns: Map<Apiv3BillingTier, HTMLButtonElement> = new Map();
  for (const tier of EXPLORE_ORIGINS) {
    const btn = (h('button', {
      type: 'button',
      class: 'ue-chip',
      'aria-pressed': 'false',
      onclick: () => {
        const cur = getFilter();
        if (cur) cb.onUpdate({ ...cur, billingTier: cur.billingTier === tier ? null : tier });
      },
      text: originLabel(tier),
    }) as HTMLButtonElement);
    originBtns.set(tier, btn);
    originGroup.appendChild(btn);
  }

  const { accountField, projectField, toolField, levelField, selectMeta } = createSelectFields(getFilter, cb);

  const metricLbl = h('span', { class: 'ue-field-lbl', text: tr('usage_explore.metric_label') });
  const metricGroup = h('div', { class: 'ue-chips', role: 'group', 'aria-label': tr('usage_explore.metric_label') });
  const metricBtns: Map<Apiv3UsageMetric, HTMLButtonElement> = new Map();
  for (const m of EXPLORE_METRICS) {
    const btn = (h('button', {
      type: 'button',
      class: 'ue-chip',
      title: tr(MEASURE_META[m].tipKey),
      'aria-pressed': 'false',
      onclick: () => { const cur = getFilter(); if (cur) cb.onUpdate({ ...cur, metric: m }); },
      text: tr(MEASURE_META[m].labelKey),
    }) as HTMLButtonElement);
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
    popView: null as ReturnType<typeof buildRangePopover> | null,
  };
}

export type FilterBarDom = ReturnType<typeof createFilterBarDom>;

function syncFilterBarDom(dom: FilterBarDom, state: FilterBarState, cb: FilterBarCallbacks) {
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

function refreshFilterBarLabels(dom: FilterBarDom, state: FilterBarState, cb: FilterBarCallbacks) {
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

/** Updates controls in place rather than rebuilding DOM so open dropdowns survive refreshes. */
export function mountFilterBar(hostEl: HTMLElement, cb: FilterBarCallbacks) {
  let currentFilter: ExploreFilterState | null = null;
  const dom = createFilterBarDom(() => currentFilter, cb);
  appendAll(clear(hostEl), [dom.section]);
  return {
    update(state: FilterBarState) {
      currentFilter = state.filter;
      syncFilterBarDom(dom, state, cb);
    },
    updateLabels(state: FilterBarState) {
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
