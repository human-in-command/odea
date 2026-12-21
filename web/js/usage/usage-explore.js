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
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {Reply<'GET /api/v3/ui/usage'>} UiUsageResponse */
/** @typedef {import('./usage-explore-pure.js').ExploreFilterState} ExploreFilterState */
/** @typedef {import('./usage-explore-pure.js').UsageSessionMinutesPayload} UsageSessionMinutesPayload */
/** @typedef {import('./usage-explore-sessions.js').SessionDetailCacheEntry} SessionDetailCacheEntry */

import { t as tr } from '../i18n/i18n.js';
import { appendAll, clear, errorBox, h } from '../core/core.js';
import { bindDialog } from '../core/dialog.js';
import {
  buildExploreApiUrl,
  buildExploreMinutesUrl,
  buildExploreUrlPath,
  clearExploreSlice,
  defaultExploreFilter,
  parseExploreUrlSearch,
} from './usage-explore-pure.js';
import { assignCompareColorSlots } from './usage-explore-chart-pure.js';
import { planExplorerGesture, planUsageOpenRequests } from './usage-calls-pure.js';
import { renderFilterBar } from './usage-explore-filter.js';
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
 * @property {boolean} [handleContextFilter]
 * @property {() => boolean} [hasTopData]
 * @property {() => void} [onNeedTop]
 * @property {(data: UiUsageResponse, filter: ExploreFilterState, includeSubscriptions: boolean) => void} [onData]
 * @property {(err: unknown, filter: ExploreFilterState) => void} [onError]
 */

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
 * @param {boolean} handleContextFilter
 * @returns {() => void}
 */
function bindExploreWindowEvents(onPopState, onLang, onContext, handleContextFilter) {
  if (typeof globalThis.addEventListener !== 'function') return () => {};
  globalThis.addEventListener('popstate', onPopState);
  globalThis.addEventListener('odea:lang', onLang);
  if (handleContextFilter) globalThis.addEventListener('odea:context-filter', onContext);
  return () => {
    if (typeof globalThis.removeEventListener !== 'function') return;
    globalThis.removeEventListener('popstate', onPopState);
    globalThis.removeEventListener('odea:lang', onLang);
    if (handleContextFilter) globalThis.removeEventListener('odea:context-filter', onContext);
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
 * Wires the exploration DOM hosts and returns `{ draw, updateFilter, toggleSession, reload }`.
 * @param {object} ctx
 * @param {HTMLElement} ctx.filterHost
 * @param {HTMLElement} ctx.bodyHost
 * @param {MountExploreOptions} ctx.options
 * @param {ReturnType<typeof resolveExploreIO>} ctx.io
 * @param {ExploreFilterState} ctx.initialFilter
 */
function createExploreController({ filterHost, bodyHost, options, io, initialFilter }) {
  let filter = initialFilter;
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
  const rangeCtrl = createRangeDialogCtrl(rangeRefs, () => {
    if (!rangeOpen) return;
    rangeOpen = false;
    rangeError = '';
    draw();
  });

  /** @param {ExploreFilterState} next @param {{ reload?: boolean }} [opts] */
  function updateFilter(next, opts = {}) {
    const hasTop = options.hasTopData ? options.hasTopData() : true;
    const gesture = planExplorerGesture(filter, next, hasTop);
    rangeOpen = false;
    rangeError = '';
    if (!gesture.shouldFetch) {
      draw();
      return;
    }
    filter = next;
    detailsById.clear();
    const path = typeof location !== 'undefined' ? location.pathname : '/usage';
    const hash = typeof location !== 'undefined' ? location.hash : '';
    io.syncUrl(buildExploreUrlPath(path, filter, hash));
    draw();
    if (opts.reload !== false) {
      void reload(undefined, { includeSubscriptions: gesture.includeSubscriptions });
      if (gesture.fetchTopSeparately && options.onNeedTop) options.onNeedTop();
    }
  }

  /** @param {number} sessionId */
  function toggleSession(sessionId) {
    if (expandedIds.has(sessionId)) { expandedIds.delete(sessionId); draw(); return; }
    expandedIds.add(sessionId);
    const existing = detailsById.get(sessionId);
    if (io.minuteFetchSupported && (!existing || existing.status === 'idle')) {
      void fetchSessionMinutesEntry({
        sessionId, filter, fetchMinutes: io.fetchMinutes, detailsById, isDestroyed: () => destroyed, draw,
      });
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
        fromRaw, toRaw, filter,
        () => { rangeError = tr('usage_explore.range_invalid'); draw(); },
        (next) => updateFilter(next),
      ),
      onClearSlice: () => updateFilter(clearExploreSlice(filter)),
      onResetAll: () => updateFilter({ ...defaultExploreFilter(), metric: filter.metric, groupBy: filter.groupBy }),
    })]);
    syncRangeDialog(rangeCtrl, rangeOpen, rangeRefs);
    renderExploreBody({
      bodyHost, data, loadError, filter, expandedIds, detailsById,
      minuteFetchSupported: io.minuteFetchSupported,
      onUpdate: (next) => updateFilter(next),
      onToggleCompareRow: (row, groupBy) => updateFilter(nextFilterFromCompareRow(filter, row, groupBy)),
      onToggleExpand: toggleSession,
    });
  }

  /** @param {unknown} [reqOpts] @param {{ includeSubscriptions?: boolean }} [reloadOpts] */
  async function reload(reqOpts, reloadOpts) {
    const seq = ++reqSeq;
    const activeFilter = filter;
    const includeSubscriptions = reloadOpts?.includeSubscriptions !== false;
    loadError = null;
    try {
      const res = await io.fetchUsage(buildExploreApiUrl(activeFilter, reloadOpts), reqOpts);
      if (destroyed || seq !== reqSeq) return;
      data = res;
      if (options.onData) options.onData(res, activeFilter, includeSubscriptions);
    } catch (e) {
      if (destroyed || seq !== reqSeq) return;
      loadError = e;
      if (options.onError) options.onError(e, activeFilter);
    }
    draw();
  }

  return {
    draw,
    reload,
    getFilter: () => ({ ...filter }),
    syncFromUrl: () => {
      if (typeof location === 'undefined') return;
      filter = parseExploreUrlSearch(location.search);
      detailsById.clear();
      void reload(undefined, { includeSubscriptions: planUsageOpenRequests(filter).exploreIncludeSubscriptions });
    },
    destroy: () => { destroyed = true; rangeCtrl.destroy(); },
  };
}

/**
 * Mounts the Usage exploration controller into `rootEl` (e.g. `#usage-explore-slot`).
 * Returns `{ refresh, destroy, getFilter }`.
 * @param {HTMLElement} rootEl
 * @param {MountExploreOptions} [options]
 */
export function mountUsageExplore(rootEl, options = {}) {
  const io = resolveExploreIO(options);
  const initialSearch = options.initialSearch != null
    ? options.initialSearch
    : (typeof location !== 'undefined' ? location.search : '');
  const initialFilter = parseExploreUrlSearch(initialSearch);
  const filterHost = h('div', { class: 'ue-filter-host' });
  const bodyHost = h('div', { class: 'ue-body-host' });
  clear(rootEl).appendChild(h('div', { class: 'ue-root' }, filterHost, bodyHost));

  const ctrl = createExploreController({ filterHost, bodyHost, options, io, initialFilter });
  const unbind = bindExploreWindowEvents(
    ctrl.syncFromUrl,
    ctrl.draw,
    () => { void ctrl.reload(); },
    options.handleContextFilter !== false,
  );
  ctrl.draw();
  const initPlan = planUsageOpenRequests(initialFilter);
  void ctrl.reload(undefined, { includeSubscriptions: initPlan.exploreIncludeSubscriptions });

  return {
    refresh: ctrl.reload,
    getFilter: ctrl.getFilter,
    destroy() { ctrl.destroy(); unbind(); },
  };
}
