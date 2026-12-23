// @ts-check
/*
 * Odea v2 — usage-explore.js:
 * Interactive exploration half of the Usage screen (#1381, points 5–8 of #1336):
 * single filter bar, Rhythm chart, Compare breakdown, and paginated Notable sessions.
 * Supports instant client-side metric switching, non-destructive option menus,
 * AbortController cancellation, and hidden-view guards.
 * Native ES module, no build tool; zero innerHTML.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3BillingTier} Apiv3BillingTier */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel} Apiv3CognitiveLevel */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow} Apiv3UsageCompareRow */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageGroupBy} Apiv3UsageGroupBy */
/** @typedef {import('./usage-explore-pure.js').ExploreFilterState} ExploreFilterState */
/** @typedef {import('./usage-explore-pure.js').UsageSessionMinutesPayload} UsageSessionMinutesPayload */
/** @typedef {import('./usage-explore-view-pure.js').ExploreFilterOptionsCache} ExploreFilterOptionsCache */
/** @typedef {import('./usage-explore-view-pure.js').UiUsageResponse} UiUsageResponse */
/** @typedef {import('./usage-explore-sessions.js').SessionDetailCacheEntry} SessionDetailCacheEntry */

import { t as tr } from '../i18n/i18n.js';
import { appendAll, clear, errorBox, h } from '../core/core.js';
import { isAbortError } from '../core/core-pure.js';
import { unreadSentence } from '../core/unread-pure.js';
import { bindDialog } from '../core/dialog.js';
import { measureRenderedInteraction } from '../core/telemetry.js';
import {
  buildExploreApiUrl,
  buildExploreMinutesUrl,
  buildExploreUrlPath,
  clearExploreSlice,
  defaultExploreFilter,
  parseExploreUrlSearch,
} from './usage-explore-pure.js';
import {
  EXPLORE_SESSIONS_PAGE_SIZE,
  createExploreFilterOptionsCache,
  exploreWindowCacheKey,
  mergeExploreFilterOptionsCache,
  nextSessionsVisibleLimit,
  recomputeCompareForMetric,
  resolveExploreNavigationFilter,
  validateParisDateTimeRange,
} from './usage-explore-view-pure.js';
import { assignCompareColorSlots } from './usage-explore-chart-pure.js';
import { isUnfiltered24hFilter, planExplorerGesture, planUsageOpenRequests } from './usage-calls-pure.js';
import { mountFilterBar } from './usage-explore-filter.js';
import { renderComparePanel, renderRhythmPanel, syncCompareGroupByPills } from './usage-explore-rhythm.js';
import { renderSessionsPanel } from './usage-explore-sessions.js';

export const USAGE_EXPLORE_SLOT_ID = 'usage-explore-slot';

/**
 * @typedef {object} MountExploreOptions
 * @property {(url: string, opts?: { delayMs?: number, signal?: AbortSignal }) => Promise<UiUsageResponse>} [fetchUsage]
 * @property {(sessionId: number, filter: ExploreFilterState, opts?: { signal?: AbortSignal }) => Promise<UsageSessionMinutesPayload | null>} [fetchMinutes]
 * @property {(url: string) => void} [syncUrl]
 * @property {string} [initialSearch]
 * @property {boolean} [enableMinuteFetch]
 * @property {boolean} [handleContextFilter]
 * @property {boolean} [handlePopState]
 * @property {() => boolean} [isActive]
 * @property {() => boolean} hasTopData
 * @property {() => void} onNeedTop
 * @property {(data: UiUsageResponse, filter: ExploreFilterState, includeSubscriptions: boolean) => void} [onData]
 * @property {(err: unknown, filter: ExploreFilterState) => void} [onError]
 */

/** @typedef {ReturnType<typeof resolveExploreIO>} ExploreIO */
/** @typedef {ReturnType<typeof mountFilterBar>} FilterBarHandle */

/**
 * @typedef {object} ExploreState
 * @property {HTMLElement} bodyHost
 * @property {HTMLElement} gridSlot
 * @property {HTMLElement} sessionsSlot
 * @property {MountExploreOptions} options
 * @property {ExploreIO} io
 * @property {ExploreFilterState} filter
 * @property {UiUsageResponse | null} data
 * @property {unknown} loadError
 * @property {boolean} rangeOpen
 * @property {string} rangeError
 * @property {{ from: string, to: string }} rangeDraft
 * @property {number} visibleSessionsLimit
 * @property {number} reqSeq
 * @property {boolean} destroyed
 * @property {AbortController | null} activeAbort
 * @property {ExploreFilterOptionsCache} optionsCache
 * @property {Set<number>} expandedIds
 * @property {Map<number, SessionDetailCacheEntry>} detailsById
 * @property {Map<number, AbortController>} minuteAborts
 * @property {{ pop: HTMLElement | null, btn: HTMLElement | null }} rangeRefs
 * @property {FilterBarHandle | null} filterBar
 * @property {import('../core/dialog.js').DialogController | null} rangeCtrl
 */

/** @param {MountExploreOptions} options */
function resolveExploreIO(options) {
  const fetchUsage = options.fetchUsage || (async (url, reqOpts) => {
    const core = await import('../core/core.js');
    return /** @type {UiUsageResponse} */ (await core.api('GET', url, undefined, reqOpts));
  });
  const minuteFetchSupported = Boolean(options.fetchMinutes || options.enableMinuteFetch);
  const fetchMinutes = options.fetchMinutes || (async (sessionId, curFilter, reqOpts) => {
    const core = await import('../core/core.js');
    return /** @type {UsageSessionMinutesPayload} */ (
      await core.api('GET', buildExploreMinutesUrl(sessionId, curFilter), undefined, reqOpts)
    );
  });
  const syncUrl = options.syncUrl || ((url) => {
    if (typeof history !== 'undefined' && typeof location !== 'undefined') {
      const currentUrl = `${location.pathname}${location.search}${location.hash}`;
      if (currentUrl !== url) history.replaceState(null, '', url);
    }
  });
  return { fetchUsage, fetchMinutes, minuteFetchSupported, syncUrl, isActive: options.isActive || (() => true) };
}

/** @param {ExploreFilterState} filter @param {Apiv3UsageCompareRow} row @param {Apiv3UsageGroupBy} groupBy @returns {ExploreFilterState} */
function nextFilterFromCompareRow(filter, row, groupBy) {
  if (groupBy === 'billing_tier' && (row.key === 'paid' || row.key === 'free' || row.key === 'local')) {
    return { ...filter, billingTier: filter.billingTier === row.key ? null : /** @type {Apiv3BillingTier} */ (row.key) };
  }
  if (groupBy === 'level') return { ...filter, level: filter.level === row.key ? null : /** @type {Apiv3CognitiveLevel} */ (row.key) };
  if (groupBy === 'tool') return { ...filter, tool: filter.tool === row.key ? null : row.key };
  if (groupBy === 'project') return { ...filter, project: filter.project === row.key ? null : row.key };
  if (groupBy === 'account' && row.tool_account_id != null) {
    return { ...filter, toolAccountId: filter.toolAccountId === row.tool_account_id ? null : row.tool_account_id };
  }
  return { ...filter };
}

/** @param {ExploreState} st @param {boolean} busy */
function setExploreBusy(st, busy) {
  st.bodyHost.setAttribute('aria-busy', busy ? 'true' : 'false');
  st.bodyHost.classList.toggle('is-loading', busy);
}

/** @param {ExploreState} st */
function filterBarStateOf(st) {
  return {
    filter: st.filter,
    data: st.data,
    optionsCache: st.optionsCache,
    rangeOpen: st.rangeOpen,
    rangeError: st.rangeError,
    rangeDraft: st.rangeDraft,
    rangeRefs: st.rangeRefs,
  };
}

/** @param {ExploreState} st */
function syncExploreFilterBar(st) {
  if (st.destroyed || !st.io.isActive() || !st.filterBar) return;
  st.filterBar.update(filterBarStateOf(st));
  if (!st.rangeCtrl) return;
  if (st.rangeOpen && st.rangeRefs.pop) {
    if (st.rangeCtrl.isOpen()) {
      st.rangeCtrl.setPanel(st.rangeRefs.pop);
      st.rangeCtrl.setTrigger(st.rangeRefs.btn);
    } else {
      st.rangeCtrl.open({ panel: st.rangeRefs.pop, trigger: st.rangeRefs.btn });
    }
  } else if (st.rangeCtrl.isOpen()) {
    st.rangeCtrl.close({ restoreFocus: false });
  }
}

/** @param {ExploreState} st */
function syncBrowserUrl(st) {
  const path = typeof location !== 'undefined' ? location.pathname : '/usage';
  const hash = typeof location !== 'undefined' ? location.hash : '';
  st.io.syncUrl(buildExploreUrlPath(path, st.filter, hash));
}

/** @param {ExploreState} st */
function abortMinuteFetches(st) {
  for (const ac of st.minuteAborts.values()) ac.abort();
  st.minuteAborts.clear();
}

/** @param {ExploreState} st */
function abortExploreInFlight(st) {
  if (st.activeAbort) {
    st.activeAbort.abort();
    st.activeAbort = null;
  }
  abortMinuteFetches(st);
  if (!st.destroyed) setExploreBusy(st, false);
}

/** @param {ExploreState} st @param {number} sessionId */
async function loadSessionMinutes(st, sessionId) {
  const prev = st.minuteAborts.get(sessionId);
  if (prev) prev.abort();
  const ac = new AbortController();
  st.minuteAborts.set(sessionId, ac);
  st.detailsById.set(sessionId, { status: 'loading', data: null });
  renderExploreSessions(st);
  try {
    const payload = await st.io.fetchMinutes(sessionId, st.filter, { signal: ac.signal });
    if (ac.signal.aborted || st.destroyed || !st.io.isActive()) return;
    const hasData = Boolean(payload && ((payload.minutes && payload.minutes.length > 0) || (payload.lineage && payload.lineage.length > 0)));
    st.detailsById.set(sessionId, hasData ? { status: 'loaded', data: payload } : { status: 'unavailable', data: null });
  } catch (e) {
    if (ac.signal.aborted || isAbortError(e) || st.destroyed || !st.io.isActive()) return;
    st.detailsById.set(sessionId, { status: 'unavailable', data: null });
  } finally {
    if (st.minuteAborts.get(sessionId) === ac) st.minuteAborts.delete(sessionId);
  }
  renderExploreSessions(st);
}

/** @param {ExploreState} st @param {number} sessionId */
function toggleExploreSession(st, sessionId) {
  if (st.expandedIds.has(sessionId)) {
    st.expandedIds.delete(sessionId);
    renderExploreSessions(st);
    return;
  }
  st.expandedIds.add(sessionId);
  const existing = st.detailsById.get(sessionId);
  if (st.io.minuteFetchSupported && (!existing || existing.status === 'idle')) {
    void loadSessionMinutes(st, sessionId);
  } else {
    renderExploreSessions(st);
  }
}

/** @param {ExploreState} st */
function renderExploreSessions(st) {
  if (st.destroyed || !st.io.isActive() || !st.data) return;
  const total = Array.isArray(st.data.sessions) ? st.data.sessions.length : 0;
  appendAll(clear(st.sessionsSlot), [renderSessionsPanel({
    sessions: st.data.sessions,
    metric: st.filter.metric,
    expandedIds: st.expandedIds,
    detailsById: st.detailsById,
    minuteFetchSupported: st.io.minuteFetchSupported,
    visibleLimit: st.visibleSessionsLimit,
    onShowMore: () => {
      st.visibleSessionsLimit = nextSessionsVisibleLimit(st.visibleSessionsLimit, total, EXPLORE_SESSIONS_PAGE_SIZE);
      measureRenderedInteraction('consommation', 'usage:paginate', () => renderExploreSessions(st));
    },
    onToggleExpand: (id) => toggleExploreSession(st, id),
  })]);
}

/** @param {ExploreState} st */
function renderExploreBody(st) {
  if (st.destroyed || !st.io.isActive()) return;
  if (st.loadError && !st.data) {
    clear(st.sessionsSlot);
    appendAll(clear(st.gridSlot), [errorBox(st.loadError)]);
    return;
  }
  if (!st.data) {
    clear(st.sessionsSlot);
    appendAll(clear(st.gridSlot), [h('p', { class: 'ue-empty', text: tr('usage_explore.loading') })]);
    return;
  }
  const computedCompare = recomputeCompareForMetric(st.data.compare, st.filter.metric);
  const slots = assignCompareColorSlots(computedCompare && computedCompare.rows);
  // The top of the screen says it for the unfiltered view only.
  const unread = isUnfiltered24hFilter(st.filter) ? null : unreadSentence(st.data.unread);
  appendAll(clear(st.gridSlot), [
    unread ? h('div', { class: 'error-line', role: 'status', text: unread }) : null,
    h('div', { class: 'ue-explore-grid' },
      renderRhythmPanel({
        rhythm: st.data.rhythm,
        compare: computedCompare,
        metric: st.filter.metric,
        onSelectSlice: (sliceFrom, sliceTo) => updateExploreFilter(st, { ...st.filter, sliceFrom, sliceTo }),
        onClearSlice: () => updateExploreFilter(st, clearExploreSlice(st.filter)),
      }),
      renderComparePanel({
        compare: computedCompare,
        filter: st.filter,
        slots,
        onGroupBy: (groupBy) => updateExploreFilter(st, { ...st.filter, groupBy }),
        onToggleCompareRow: (row, groupBy) => updateExploreFilter(st, nextFilterFromCompareRow(st.filter, row, groupBy)),
      })),
  ]);
  renderExploreSessions(st);
}

/** @param {ExploreState} st @param {unknown} [reqOpts] @param {{ includeSubscriptions?: boolean }} [reloadOpts] */
async function reloadExplore(st, reqOpts, reloadOpts) {
  if (st.destroyed || !st.io.isActive()) return;
  if (st.activeAbort) st.activeAbort.abort();
  const ac = new AbortController();
  st.activeAbort = ac;
  const seq = ++st.reqSeq;
  const activeFilter = st.filter;
  const includeSubscriptions = reloadOpts?.includeSubscriptions !== false;
  st.loadError = null;
  setExploreBusy(st, true);
  const base = reqOpts && typeof reqOpts === 'object' ? /** @type {{ delayMs?: number }} */ (reqOpts) : {};
  try {
    const res = await st.io.fetchUsage(
      buildExploreApiUrl(activeFilter, reloadOpts),
      { ...base, signal: ac.signal },
    );
    if (st.destroyed || seq !== st.reqSeq || ac.signal.aborted || !st.io.isActive()) return;
    if (st.activeAbort === ac) st.activeAbort = null;
    st.data = res;
    st.optionsCache = mergeExploreFilterOptionsCache(st.optionsCache, res, activeFilter);
    setExploreBusy(st, false);
    if (st.options.onData) st.options.onData(res, activeFilter, includeSubscriptions);
    measureRenderedInteraction('consommation', 'usage:render', () => {
      syncExploreFilterBar(st);
      renderExploreBody(st);
    });
  } catch (e) {
    if (st.activeAbort === ac) st.activeAbort = null;
    if (st.destroyed || seq !== st.reqSeq || ac.signal.aborted || isAbortError(e) || !st.io.isActive()) {
      if (!st.destroyed && seq === st.reqSeq) setExploreBusy(st, false);
      return;
    }
    st.loadError = e;
    setExploreBusy(st, false);
    if (st.options.onError) st.options.onError(e, activeFilter);
    syncExploreFilterBar(st);
    renderExploreBody(st);
  }
}

/** @param {ExploreState} st @param {ExploreFilterState} next @param {{ reload?: boolean }} [opts] */
function updateExploreFilter(st, next, opts = {}) {
  const gesture = planExplorerGesture(st.filter, next, st.options.hasTopData());
  st.rangeOpen = false;
  st.rangeError = '';
  st.rangeDraft = { from: '', to: '' };
  if (!gesture.shouldFetch && !gesture.metricOnly) {
    syncExploreFilterBar(st);
    return;
  }
  st.filter = next;
  syncBrowserUrl(st);
  if (gesture.metricOnly) {
    syncExploreFilterBar(st);
    if (st.data) measureRenderedInteraction('consommation', 'usage:metric', () => renderExploreBody(st));
    return;
  }
  st.detailsById.clear();
  abortMinuteFetches(st);
  st.visibleSessionsLimit = EXPLORE_SESSIONS_PAGE_SIZE;
  // Zero synchronous full body redraw before response: update controls, highlight groupBy
  // immediately, and mark the body busy while the request runs.
  syncExploreFilterBar(st);
  syncCompareGroupByPills(st.gridSlot, st.filter.groupBy);
  setExploreBusy(st, true);
  if (opts.reload !== false) {
    void reloadExplore(st, undefined, { includeSubscriptions: gesture.includeSubscriptions });
    if (gesture.fetchTopSeparately) st.options.onNeedTop();
  }
}

/** @param {ExploreState} st @param {{ isPopState?: boolean }} [navOpts] */
function syncExploreFromNavigation(st, navOpts = {}) {
  if (typeof location === 'undefined') return;
  const resolved = resolveExploreNavigationFilter({
    currentFilter: st.filter,
    locationSearch: location.search,
    isPopState: Boolean(navOpts.isPopState),
  });
  const prevKey = exploreWindowCacheKey(st.filter);
  st.filter = resolved.filter;
  if (exploreWindowCacheKey(st.filter) !== prevKey) st.visibleSessionsLimit = EXPLORE_SESSIONS_PAGE_SIZE;
  st.detailsById.clear();
  abortMinuteFetches(st);
  if (resolved.syncUrlNeeded) syncBrowserUrl(st);
  syncExploreFilterBar(st);
  syncCompareGroupByPills(st.gridSlot, st.filter.groupBy);
}

/** @param {ExploreState} st */
function redrawExploreForLang(st) {
  if (st.destroyed || !st.io.isActive() || !st.filterBar) return;
  st.filterBar.updateLabels(filterBarStateOf(st));
  syncExploreFilterBar(st);
  renderExploreBody(st);
}

/** @param {ExploreState} st @param {HTMLElement} filterHost */
function mountExploreFilterControls(st, filterHost) {
  st.filterBar = mountFilterBar(filterHost, {
    onUpdate: (next) => updateExploreFilter(st, next),
    onToggleRange: () => {
      if (st.rangeOpen && st.rangeCtrl) { st.rangeCtrl.close({ restoreFocus: true }); return; }
      st.rangeOpen = true;
      st.rangeError = '';
      st.rangeDraft = { from: '', to: '' };
      syncExploreFilterBar(st);
    },
    onRangeDraftChange: (fromRaw, toRaw) => { st.rangeDraft = { from: fromRaw, to: toRaw }; },
    onApplyRange: (fromRaw, toRaw) => {
      st.rangeDraft = { from: fromRaw, to: toRaw };
      const parsed = validateParisDateTimeRange(fromRaw, toRaw);
      if (!parsed.ok) {
        st.rangeError = tr('usage_explore.range_invalid');
        syncExploreFilterBar(st);
        return;
      }
      updateExploreFilter(st, {
        ...st.filter,
        window: 'custom',
        from: parsed.from,
        to: parsed.to,
        sliceFrom: null,
        sliceTo: null,
      });
    },
    onClearSlice: () => updateExploreFilter(st, clearExploreSlice(st.filter)),
    onResetAll: () => updateExploreFilter(st, { ...defaultExploreFilter(), metric: st.filter.metric, groupBy: st.filter.groupBy }),
  });
  st.rangeCtrl = bindDialog({
    manageHidden: false,
    bindTriggerClick: false,
    outsideIgnore: '.ue-range-wrap',
    initialFocus: '.ue-range-inp',
    onClose: ({ restoreFocus }) => {
      if (!st.rangeOpen) return;
      st.rangeOpen = false;
      st.rangeError = '';
      st.rangeDraft = { from: '', to: '' };
      syncExploreFilterBar(st);
      if (restoreFocus && st.rangeRefs.btn && st.rangeRefs.btn.isConnected) {
        st.rangeRefs.btn.focus({ preventScroll: true });
      }
    },
  });
}

/**
 * Mounts the Usage exploration controller into `rootEl` (e.g. `#usage-explore-slot`).
 * @param {HTMLElement} rootEl
 * @param {MountExploreOptions} options
 */
export function mountUsageExplore(rootEl, options) {
  const io = resolveExploreIO(options);
  const initialSearch = options.initialSearch != null
    ? options.initialSearch
    : (typeof location !== 'undefined' ? location.search : '');
  const initialFilter = parseExploreUrlSearch(initialSearch);
  const filterHost = h('div', { class: 'ue-filter-host' });
  const gridSlot = h('div', { class: 'ue-grid-slot' });
  const sessionsSlot = h('div', { class: 'ue-sessions-slot' });
  const bodyHost = h('div', { class: 'ue-body-host' }, gridSlot, sessionsSlot);
  clear(rootEl).appendChild(h('div', { class: 'ue-root' }, filterHost, bodyHost));

  /** @type {ExploreState} */
  const st = {
    bodyHost, gridSlot, sessionsSlot, options, io,
    filter: initialFilter,
    data: null,
    loadError: null,
    rangeOpen: false,
    rangeError: '',
    rangeDraft: { from: '', to: '' },
    visibleSessionsLimit: EXPLORE_SESSIONS_PAGE_SIZE,
    reqSeq: 0,
    destroyed: false,
    activeAbort: null,
    optionsCache: createExploreFilterOptionsCache(exploreWindowCacheKey(initialFilter)),
    expandedIds: new Set(),
    detailsById: new Map(),
    minuteAborts: new Map(),
    rangeRefs: { pop: null, btn: null },
    filterBar: null,
    rangeCtrl: null,
  };
  mountExploreFilterControls(st, filterHost);

  const onPopState = () => {
    if (st.destroyed || !st.io.isActive()) return;
    syncExploreFromNavigation(st, { isPopState: true });
    void reloadExplore(st, undefined, { includeSubscriptions: planUsageOpenRequests(st.filter).exploreIncludeSubscriptions });
  };
  const onLang = () => redrawExploreForLang(st);
  const onContext = () => {
    st.optionsCache = createExploreFilterOptionsCache(exploreWindowCacheKey(st.filter));
    if (st.io.isActive()) void reloadExplore(st);
  };
  if (typeof globalThis.addEventListener === 'function') {
    if (options.handlePopState !== false) globalThis.addEventListener('popstate', onPopState);
    globalThis.addEventListener('odea:lang', onLang);
    if (options.handleContextFilter !== false) globalThis.addEventListener('odea:context-filter', onContext);
  }

  syncExploreFilterBar(st);
  renderExploreBody(st);
  void reloadExplore(st, undefined, { includeSubscriptions: planUsageOpenRequests(initialFilter).exploreIncludeSubscriptions });

  return {
    /** @param {unknown} [reqOpts] @param {{ includeSubscriptions?: boolean }} [reloadOpts] */
    refresh: (reqOpts, reloadOpts) => reloadExplore(st, reqOpts, reloadOpts),
    getFilter: () => ({ ...st.filter }),
    abortInFlight: () => abortExploreInFlight(st),
    /** @param {{ isPopState?: boolean }} [navOpts] */
    syncFromNavigation: (navOpts) => syncExploreFromNavigation(st, navOpts),
    resetOptionsCache: () => { st.optionsCache = createExploreFilterOptionsCache(exploreWindowCacheKey(st.filter)); },
    isInteractionActive: () => Boolean(
      st.rangeOpen
      || (st.filterBar && st.filterBar.hasFocusedSelect())
      || (typeof st.bodyHost.querySelector === 'function' && st.bodyHost.querySelector('.ue-bars-track:hover')),
    ),
    redrawForLang: () => redrawExploreForLang(st),
    destroy() {
      st.destroyed = true;
      abortExploreInFlight(st);
      if (st.rangeCtrl) st.rangeCtrl.destroy();
      if (typeof globalThis.removeEventListener === 'function') {
        if (options.handlePopState !== false) globalThis.removeEventListener('popstate', onPopState);
        globalThis.removeEventListener('odea:lang', onLang);
        if (options.handleContextFilter !== false) globalThis.removeEventListener('odea:context-filter', onContext);
      }
    },
  };
}
