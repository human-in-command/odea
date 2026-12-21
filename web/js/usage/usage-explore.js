// @ts-check
/*
 * Odea v2 — usage-explore.js:
 * Interactive exploration half of the Usage screen (#1381, points 5–8 of #1336):
 * single filter bar (Period, Origin Paid/Free/Local, Account, Project, Tool, Level,
 * Measure + active Slice pill persisted in the URL), Rhythm chart, Compare breakdown,
 * and Notable sessions. Designed to mount directly into `#usage-explore-slot`.
 * Native ES module, no build tool; zero innerHTML.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3BillingTier} Apiv3BillingTier */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel} Apiv3CognitiveLevel */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow} Apiv3UsageCompareRow */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageGroupBy} Apiv3UsageGroupBy */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric} Apiv3UsageMetric */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {Reply<'GET /api/v3/ui/usage'>} UiUsageResponse */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageWindowName} Apiv3UsageWindowName */
/** @typedef {import('./usage-explore-pure.js').ExploreFilterState} ExploreFilterState */
/** @typedef {import('./usage-explore-pure.js').UsageSessionMinutesPayload} UsageSessionMinutesPayload */
/** @typedef {import('./usage-explore-sessions.js').SessionDetailCacheEntry} SessionDetailCacheEntry */

import { formatShortDayTime } from '../core/formats-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { appendAll, clear, errorBox, h } from '../core/core.js';
import { bindDialog } from '../core/dialog.js';
import { toolDisplayName } from '../core/outils.js';
import {
  EXPLORE_LEVELS,
  EXPLORE_METRICS,
  EXPLORE_ORIGINS,
  EXPLORE_WINDOWS,
  MEASURE_META,
  buildExploreApiUrl,
  buildExploreMinutesUrl,
  buildExploreUrlPath,
  clearExploreSlice,
  defaultExploreFilter,
  exploreLevelLabel,
  extractExploreFilterOptions,
  formatSliceSpan,
  hasActiveExploreFilters,
  originLabel,
  parseExploreUrlSearch,
  toParisDateTimeInput,
} from './usage-explore-pure.js';
import { assignCompareColorSlots } from './usage-explore-chart-pure.js';
import { renderComparePanel, renderRhythmPanel } from './usage-explore-rhythm.js';
import { renderSessionsPanel } from './usage-explore-sessions.js';

export const USAGE_EXPLORE_SLOT_ID = 'usage-explore-slot';

/**
 * @typedef {object} MountExploreOptions
 * @property {(url: string, opts?: unknown) => Promise<UiUsageResponse>} [fetchUsage]
 * @property {(sessionId: number, filter: ExploreFilterState) => Promise<UsageSessionMinutesPayload | null>} [fetchMinutes]
 * @property {(url: string) => void} [syncUrl]
 * @property {string} [initialSearch]
 * @property {boolean} [enableMinuteFetch]
 */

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
function renderFilterBar({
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

/**
 * Mounts the Usage exploration controller into `rootEl` (e.g. `#usage-explore-slot`).
 * Returns `{ refresh, destroy, getFilter }`.
 * @param {HTMLElement} rootEl
 * @param {MountExploreOptions} [options]
 */
/**
 * @param {MountExploreOptions} options
 * @returns {{
 *   fetchUsage: (url: string, opts?: unknown) => Promise<UiUsageResponse>,
 *   fetchMinutes: (sessionId: number, filter: ExploreFilterState) => Promise<UsageSessionMinutesPayload | null>,
 *   minuteFetchSupported: boolean,
 *   syncUrl: (url: string) => void
 * }}
 */
function resolveExploreIO(options) {
  const fetchUsage = options.fetchUsage || (async (url, reqOpts) => {
    const core = await import('../core/core.js');
    return /** @type {UiUsageResponse} */ (await core.api('GET', url, undefined, reqOpts));
  });
  const minuteFetchSupported = Boolean(options.fetchMinutes || options.enableMinuteFetch);
  const fetchMinutes = options.fetchMinutes || (async (sessionId, curFilter) => {
    const core = await import('../core/core.js');
    return /** @type {UsageSessionMinutesPayload} */ (
      await core.api('GET', buildExploreMinutesUrl(sessionId, curFilter))
    );
  });
  const syncUrl = options.syncUrl || ((url) => {
    if (typeof history !== 'undefined' && typeof location !== 'undefined') {
      const currentUrl = `${location.pathname}${location.search}${location.hash}`;
      if (currentUrl !== url) history.replaceState(null, '', url);
    }
  });
  return { fetchUsage, fetchMinutes, minuteFetchSupported, syncUrl };
}

/** @param {ExploreFilterState} filter @param {Apiv3UsageCompareRow} row @param {Apiv3UsageGroupBy} groupBy @returns {ExploreFilterState} */
function nextFilterFromCompareRow(filter, row, groupBy) {
  if (groupBy === 'billing_tier' && (row.key === 'paid' || row.key === 'free' || row.key === 'local')) {
    return { ...filter, billingTier: filter.billingTier === row.key ? null : /** @type {Apiv3BillingTier} */ (row.key) };
  }
  if (groupBy === 'level') {
    return { ...filter, level: filter.level === row.key ? null : /** @type {Apiv3CognitiveLevel} */ (row.key) };
  }
  if (groupBy === 'tool') return { ...filter, tool: filter.tool === row.key ? null : row.key };
  if (groupBy === 'project') return { ...filter, project: filter.project === row.key ? null : row.key };
  if (groupBy === 'account' && row.tool_account_id != null) {
    return { ...filter, toolAccountId: filter.toolAccountId === row.tool_account_id ? null : row.tool_account_id };
  }
  return { ...filter };
}

/**
 * Renders the Rhythm, Compare, and Notable sessions panels into `bodyHost`.
 * @param {object} ctx
 * @param {HTMLElement} ctx.bodyHost
 * @param {UiUsageResponse | null} ctx.data
 * @param {unknown} ctx.loadError
 * @param {ExploreFilterState} ctx.filter
 * @param {Set<number>} ctx.expandedIds
 * @param {Map<number, SessionDetailCacheEntry>} ctx.detailsById
 * @param {boolean} ctx.minuteFetchSupported
 * @param {(next: ExploreFilterState) => void} ctx.onUpdate
 * @param {(row: Apiv3UsageCompareRow, groupBy: Apiv3UsageGroupBy) => void} ctx.onToggleCompareRow
 * @param {(sessionId: number) => void} ctx.onToggleExpand
 */
function renderExploreBody({
  bodyHost, data, loadError, filter, expandedIds, detailsById,
  minuteFetchSupported, onUpdate, onToggleCompareRow, onToggleExpand,
}) {
  if (loadError && !data) {
    appendAll(clear(bodyHost), [errorBox(loadError)]);
    return;
  }
  if (!data) {
    appendAll(clear(bodyHost), [h('p', { class: 'ue-empty', text: tr('usage_explore.loading') })]);
    return;
  }
  const slots = assignCompareColorSlots(data.compare && data.compare.rows);
  appendAll(clear(bodyHost), [
    h('div', { class: 'ue-explore-grid' },
      renderRhythmPanel({
        rhythm: data.rhythm,
        compare: data.compare,
        metric: filter.metric,
        onSelectSlice: (sliceFrom, sliceTo) => onUpdate({ ...filter, sliceFrom, sliceTo }),
        onClearSlice: () => onUpdate(clearExploreSlice(filter)),
      }),
      renderComparePanel({
        compare: data.compare,
        filter,
        slots,
        onGroupBy: (groupBy) => onUpdate({ ...filter, groupBy }),
        onToggleCompareRow,
      })),
    renderSessionsPanel({
      sessions: data.sessions,
      metric: filter.metric,
      expandedIds,
      detailsById,
      minuteFetchSupported,
      onToggleExpand,
    }),
  ]);
}

/**
 * @param {() => void} onPopState
 * @param {() => void} onLang
 * @param {() => void} onContext
 * @returns {() => void}
 */
function bindExploreWindowEvents(onPopState, onLang, onContext) {
  if (typeof globalThis.addEventListener !== 'function') return () => {};
  globalThis.addEventListener('popstate', onPopState);
  globalThis.addEventListener('odea:lang', onLang);
  globalThis.addEventListener('odea:context-filter', onContext);
  return () => {
    if (typeof globalThis.removeEventListener !== 'function') return;
    globalThis.removeEventListener('popstate', onPopState);
    globalThis.removeEventListener('odea:lang', onLang);
    globalThis.removeEventListener('odea:context-filter', onContext);
  };
}

/**
 * Validates and applies a custom datetime range or reports an inline error.
 * @param {string} fromRaw
 * @param {string} toRaw
 * @param {ExploreFilterState} filter
 * @param {() => void} onInvalid
 * @param {(next: ExploreFilterState) => void} onValid
 */
function applyExploreRange(fromRaw, toRaw, filter, onInvalid, onValid) {
  const fMs = Date.parse(fromRaw);
  const tMs = Date.parse(toRaw);
  if (!Number.isFinite(fMs) || !Number.isFinite(tMs) || fMs >= tMs) {
    onInvalid();
    return;
  }
  onValid({
    ...filter,
    window: 'custom',
    from: new Date(fMs).toISOString(),
    to: new Date(tMs).toISOString(),
    sliceFrom: null,
    sliceTo: null,
  });
}

/**
 * Creates the shared dialog controller for the custom range popover.
 * @param {{ pop: HTMLElement | null, btn: HTMLElement | null }} rangeRefs
 * @param {() => void} onDismiss
 * @returns {import('../core/dialog.js').DialogController}
 */
function createRangeDialogCtrl(rangeRefs, onDismiss) {
  return bindDialog({
    manageHidden: false,
    bindTriggerClick: false,
    outsideIgnore: '.ue-range-wrap',
    initialFocus: '.ue-range-inp',
    onClose: ({ restoreFocus }) => {
      onDismiss();
      if (restoreFocus && rangeRefs.btn && rangeRefs.btn.isConnected) {
        rangeRefs.btn.focus({ preventScroll: true });
      }
    },
  });
}

/**
 * Loads session minute details into `detailsById` if not cancelled.
 * @param {object} ctx
 * @param {number} ctx.sessionId
 * @param {ExploreFilterState} ctx.filter
 * @param {(sessionId: number, filter: ExploreFilterState) => Promise<UsageSessionMinutesPayload | null>} ctx.fetchMinutes
 * @param {Map<number, SessionDetailCacheEntry>} ctx.detailsById
 * @param {() => boolean} ctx.isDestroyed
 * @param {() => void} ctx.draw
 */
async function fetchSessionMinutesEntry({ sessionId, filter, fetchMinutes, detailsById, isDestroyed, draw }) {
  detailsById.set(sessionId, { status: 'loading', data: null });
  draw();
  try {
    const payload = await fetchMinutes(sessionId, filter);
    if (isDestroyed()) return;
    const hasData = Boolean(payload && ((payload.minutes && payload.minutes.length > 0) || (payload.lineage && payload.lineage.length > 0)));
    detailsById.set(sessionId, hasData ? { status: 'loaded', data: payload } : { status: 'unavailable', data: null });
  } catch (e) {
    if (isDestroyed()) return;
    detailsById.set(sessionId, { status: 'unavailable', data: null });
  }
  draw();
}

/**
 * Syncs the custom range popover with the shared dialog controller.
 * @param {import('../core/dialog.js').DialogController | null} rangeCtrl
 * @param {boolean} rangeOpen
 * @param {{ pop: HTMLElement | null, btn: HTMLElement | null }} rangeRefs
 */
function syncRangeDialog(rangeCtrl, rangeOpen, rangeRefs) {
  if (!rangeCtrl) return;
  if (rangeOpen && rangeRefs.pop) {
    if (rangeCtrl.isOpen()) {
      rangeCtrl.setPanel(rangeRefs.pop);
      rangeCtrl.setTrigger(rangeRefs.btn);
    } else {
      rangeCtrl.open({ panel: rangeRefs.pop, trigger: rangeRefs.btn });
    }
  } else if (rangeCtrl.isOpen()) {
    rangeCtrl.close({ restoreFocus: false });
  }
}

/**
 * Mounts the Usage exploration controller into `rootEl` (e.g. `#usage-explore-slot`).
 * Returns `{ refresh, destroy, getFilter }`.
 * @param {HTMLElement} rootEl
 * @param {MountExploreOptions} [options]
 */
export function mountUsageExplore(rootEl, options = {}) {
  const { fetchUsage, fetchMinutes, minuteFetchSupported, syncUrl } = resolveExploreIO(options);
  const initialSearch = options.initialSearch != null
    ? options.initialSearch
    : (typeof location !== 'undefined' ? location.search : '');

  let filter = parseExploreUrlSearch(initialSearch);
  /** @type {UiUsageResponse | null} */
  let data = null;
  /** @type {unknown} */
  let loadError = null;
  let rangeOpen = false;
  let rangeError = '';
  let reqSeq = 0;
  let destroyed = false;
  /** @type {Set<number>} */
  const expandedIds = new Set();
  /** @type {Map<number, SessionDetailCacheEntry>} */
  const detailsById = new Map();
  /** @type {{ pop: HTMLElement | null, btn: HTMLElement | null }} */
  const rangeRefs = { pop: null, btn: null };
  /** @type {import('../core/dialog.js').DialogController | null} */
  let rangeCtrl = null;
  rangeCtrl = createRangeDialogCtrl(rangeRefs, () => {
    if (!rangeOpen) return;
    rangeOpen = false;
    rangeError = '';
    draw();
  });

  const filterHost = h('div', { class: 'ue-filter-host' });
  const bodyHost = h('div', { class: 'ue-body-host' });
  clear(rootEl).appendChild(h('div', { class: 'ue-root' }, filterHost, bodyHost));

  /** @param {ExploreFilterState} next @param {{ reload?: boolean }} [opts] */
  function updateFilter(next, opts = {}) {
    filter = next;
    rangeOpen = false;
    rangeError = '';
    detailsById.clear();
    const path = typeof location !== 'undefined' ? location.pathname : '/usage';
    const hash = typeof location !== 'undefined' ? location.hash : '';
    syncUrl(buildExploreUrlPath(path, filter, hash));
    draw();
    if (opts.reload !== false) void reload();
  }

  /** @param {number} sessionId */
  function toggleSession(sessionId) {
    if (expandedIds.has(sessionId)) { expandedIds.delete(sessionId); draw(); return; }
    expandedIds.add(sessionId);
    const existing = detailsById.get(sessionId);
    if (minuteFetchSupported && (!existing || existing.status === 'idle')) {
      void fetchSessionMinutesEntry({ sessionId, filter, fetchMinutes, detailsById, isDestroyed: () => destroyed, draw });
    }
    draw();
  }

  function draw() {
    if (destroyed) return;
    appendAll(clear(filterHost), [renderFilterBar({
      filter, data, rangeOpen, rangeError, rangeRefs,
      onUpdate: (next) => updateFilter(next),
      onToggleRange: () => {
        if (rangeOpen && rangeCtrl) { rangeCtrl.close({ restoreFocus: true }); return; }
        rangeOpen = true; rangeError = ''; draw();
      },
      onApplyRange: (fromRaw, toRaw) => applyExploreRange(
        fromRaw,
        toRaw,
        filter,
        () => { rangeError = tr('usage_explore.range_invalid'); draw(); },
        (next) => updateFilter(next),
      ),
      onClearSlice: () => updateFilter(clearExploreSlice(filter)),
      onResetAll: () => updateFilter({ ...defaultExploreFilter(), metric: filter.metric, groupBy: filter.groupBy }),
    })]);
    syncRangeDialog(rangeCtrl, rangeOpen, rangeRefs);
    renderExploreBody({
      bodyHost, data, loadError, filter, expandedIds, detailsById, minuteFetchSupported,
      onUpdate: (next) => updateFilter(next),
      onToggleCompareRow: (row, groupBy) => updateFilter(nextFilterFromCompareRow(filter, row, groupBy)),
      onToggleExpand: toggleSession,
    });
  }

  /** @param {unknown} [reqOpts] */
  async function reload(reqOpts) {
    const seq = ++reqSeq;
    loadError = null;
    try {
      const res = await fetchUsage(buildExploreApiUrl(filter), reqOpts);
      if (destroyed || seq !== reqSeq) return;
      data = res;
    } catch (e) {
      if (destroyed || seq !== reqSeq) return;
      loadError = e;
    }
    draw();
  }

  const unbind = bindExploreWindowEvents(
    () => { if (typeof location !== 'undefined') { filter = parseExploreUrlSearch(location.search); detailsById.clear(); void reload(); } },
    () => draw(),
    () => { void reload(); },
  );
  draw();
  void reload();

  return {
    refresh: reload,
    getFilter: () => ({ ...filter }),
    destroy() { destroyed = true; if (rangeCtrl) rangeCtrl.destroy(); unbind(); },
  };
}
