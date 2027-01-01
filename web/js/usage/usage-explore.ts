
export type Apiv3BillingTier = import('../../../tests/front/types/api.generated.js').Apiv3BillingTier;
export type Apiv3CognitiveLevel = import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel;
export type Apiv3UsageCompareRow = import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow;
export type Apiv3UsageGroupBy = import('../../../tests/front/types/api.generated.js').Apiv3UsageGroupBy;
export type ExploreFilterState = import('./usage-explore-pure.ts').ExploreFilterState;
export type UsageSessionMinutesPayload = import('./usage-explore-pure.ts').UsageSessionMinutesPayload;
export type ExploreFilterOptionsCache = import('./usage-explore-view-pure.ts').ExploreFilterOptionsCache;
export type UiUsageResponse = import('./usage-explore-view-pure.ts').UiUsageResponse;
export type SessionDetailCacheEntry = import('./usage-explore-sessions.ts').SessionDetailCacheEntry;

import { t as tr } from '../i18n/i18n.ts';
import { appendAll, clear, errorBox, h } from '../core/core.ts';
import { isAbortError } from '../core/core-pure.ts';
import { formatDayMonth } from '../core/formats-pure.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { bindDialog } from '../core/dialog.ts';
import { measureRenderedInteraction } from '../core/telemetry.ts';
import {
  countedSince,
  hasSessionDetail,
  buildExploreApiUrl,
  buildExploreMinutesUrl,
  buildExploreUrlPath,
  clearExploreSlice,
  defaultExploreFilter,
  nextFilterFromCompareRow,
  parseExploreUrlSearch,
} from './usage-explore-pure.ts';
import {
  EXPLORE_SESSIONS_PAGE_SIZE,
  createExploreFilterOptionsCache,
  exploreWindowCacheKey,
  mergeExploreFilterOptionsCache,
  nextSessionsVisibleLimit,
  recomputeCompareForMetric,
  resolveExploreNavigationFilter,
  validateParisDateTimeRange,
} from './usage-explore-view-pure.ts';
import { assignCompareColorSlots } from './usage-explore-chart-pure.ts';
import { isUnfiltered24hFilter, planExplorerGesture, planUsageOpenRequests } from './usage-calls-pure.ts';
import { mountFilterBar } from './usage-explore-filter.ts';
import { renderComparePanel, renderRhythmPanel, syncCompareGroupByPills } from './usage-explore-rhythm.ts';
import { renderSessionsPanel } from './usage-explore-sessions.ts';

export const USAGE_EXPLORE_SLOT_ID = 'usage-explore-slot';

export type MountExploreOptions = {
  fetchUsage?: (url: string, opts?: { delayMs?: number, signal?: AbortSignal }) => Promise<UiUsageResponse>;
  fetchMinutes?: (sessionId: number, filter: ExploreFilterState, opts?: { signal?: AbortSignal }) => Promise<UsageSessionMinutesPayload | null>;
  syncUrl?: (url: string) => void;
  initialSearch?: string;
  enableMinuteFetch?: boolean;
  handleContextFilter?: boolean;
  handlePopState?: boolean;
  isActive?: () => boolean;
  hasTopData: () => boolean;
  onNeedTop: () => void;
  onData?: (data: UiUsageResponse, filter: ExploreFilterState, includeSubscriptions: boolean) => void;
  onError?: (err: unknown, filter: ExploreFilterState) => void;
};

export type ExploreIO = ReturnType<typeof resolveExploreIO>;
export type FilterBarHandle = ReturnType<typeof mountFilterBar>;

export type ExploreState = {
  bodyHost: HTMLElement;
  gridSlot: HTMLElement;
  sessionsSlot: HTMLElement;
  options: MountExploreOptions;
  io: ExploreIO;
  filter: ExploreFilterState;
  data: UiUsageResponse | null;
  loadError: unknown;
  rangeOpen: boolean;
  rangeError: string;
  rangeDraft: { from: string, to: string };
  visibleSessionsLimit: number;
  reqSeq: number;
  destroyed: boolean;
  activeAbort: AbortController | null;
  optionsCache: ExploreFilterOptionsCache;
  expandedIds: Set<number>;
  detailsById: Map<number, SessionDetailCacheEntry>;
  minuteAborts: Map<number, AbortController>;
  rangeRefs: { pop: HTMLElement | null, btn: HTMLElement | null };
  filterBar: FilterBarHandle | null;
  rangeCtrl: import('../core/dialog.ts').DialogController | null;
};

function resolveExploreIO(options: MountExploreOptions) {
  const fetchUsage = options.fetchUsage || (async (url, reqOpts) => {
    const core = await import('../core/core.ts');
    return ((await core.api('GET', url, undefined, reqOpts)) as UiUsageResponse);
  });
  const minuteFetchSupported = Boolean(options.fetchMinutes || options.enableMinuteFetch);
  const fetchMinutes = options.fetchMinutes || (async (sessionId, curFilter, reqOpts) => {
    const core = await import('../core/core.ts');
    return (
      (await core.api('GET', buildExploreMinutesUrl(sessionId, curFilter), undefined, reqOpts)) as UsageSessionMinutesPayload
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

function setExploreBusy(st: ExploreState, busy: boolean) {
  st.bodyHost.setAttribute('aria-busy', busy ? 'true' : 'false');
  st.bodyHost.classList.toggle('is-loading', busy);
}

function filterBarStateOf(st: ExploreState) {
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

function syncExploreFilterBar(st: ExploreState) {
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

function syncBrowserUrl(st: ExploreState) {
  const path = typeof location !== 'undefined' ? location.pathname : '/usage';
  const hash = typeof location !== 'undefined' ? location.hash : '';
  st.io.syncUrl(buildExploreUrlPath(path, st.filter, hash));
}

function abortMinuteFetches(st: ExploreState) {
  for (const ac of st.minuteAborts.values()) ac.abort();
  st.minuteAborts.clear();
}

function abortExploreInFlight(st: ExploreState) {
  if (st.activeAbort) {
    st.activeAbort.abort();
    st.activeAbort = null;
  }
  abortMinuteFetches(st);
  if (!st.destroyed) setExploreBusy(st, false);
}

async function loadSessionMinutes(st: ExploreState, sessionId: number) {
  const prev = st.minuteAborts.get(sessionId);
  if (prev) prev.abort();
  const ac = new AbortController();
  st.minuteAborts.set(sessionId, ac);
  st.detailsById.set(sessionId, { status: 'loading', data: null });
  renderExploreSessions(st);
  try {
    const payload = await st.io.fetchMinutes(sessionId, st.filter, { signal: ac.signal });
    if (ac.signal.aborted || st.destroyed || !st.io.isActive()) return;
    const hasData = hasSessionDetail(payload);
    st.detailsById.set(sessionId, hasData ? { status: 'loaded', data: payload } : { status: 'unavailable', data: null });
  } catch (e) {
    if (ac.signal.aborted || isAbortError(e) || st.destroyed || !st.io.isActive()) return;
    st.detailsById.set(sessionId, { status: 'unavailable', data: null });
  } finally {
    if (st.minuteAborts.get(sessionId) === ac) st.minuteAborts.delete(sessionId);
  }
  renderExploreSessions(st);
}

function toggleExploreSession(st: ExploreState, sessionId: number) {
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

function renderExploreSessions(st: ExploreState) {
  if (st.destroyed || !st.io.isActive() || !st.data) return;
  const total = Array.isArray(st.data.sessions) ? st.data.sessions.length : 0;
  appendAll(clear(st.sessionsSlot), [renderSessionsPanel({
    sessions: st.data.sessions,
    omitted: st.data.sessions_omitted,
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

function renderExploreBody(st: ExploreState) {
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
  const unread = isUnfiltered24hFilter(st.filter) ? null : unreadSentence(st.data.unread);
  const counted = countedSince(st.filter.window, st.data.since, st.data.measured_since);
  appendAll(clear(st.gridSlot), [
    unread ? h('div', { class: 'error-line', role: 'status', text: unread }) : null,
    counted ? h('p', { class: 'ue-since', text: tr('usage_explore.counted_since', { date: formatDayMonth(counted) }) }) : null,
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

async function reloadExplore(st: ExploreState, reqOpts?: unknown, reloadOpts?: { includeSubscriptions?: boolean }) {
  if (st.destroyed || !st.io.isActive()) return;
  if (st.activeAbort) st.activeAbort.abort();
  const ac = new AbortController();
  st.activeAbort = ac;
  const seq = ++st.reqSeq;
  const activeFilter = st.filter;
  const includeSubscriptions = reloadOpts?.includeSubscriptions !== false;
  st.loadError = null;
  setExploreBusy(st, true);
  const base = reqOpts && typeof reqOpts === 'object' ? (reqOpts as { delayMs?: number }) : {};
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

function updateExploreFilter(st: ExploreState, next: ExploreFilterState, opts: { reload?: boolean } = {}) {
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
  // Update controls and mark busy in place before response so focus/scroll survive.
  syncExploreFilterBar(st);
  syncCompareGroupByPills(st.gridSlot, st.filter.groupBy);
  setExploreBusy(st, true);
  if (opts.reload !== false) {
    void reloadExplore(st, undefined, { includeSubscriptions: gesture.includeSubscriptions });
    if (gesture.fetchTopSeparately) st.options.onNeedTop();
  }
}

function syncExploreFromNavigation(st: ExploreState, navOpts: { isPopState?: boolean } = {}) {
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

function redrawExploreForLang(st: ExploreState) {
  if (st.destroyed || !st.io.isActive() || !st.filterBar) return;
  st.filterBar.updateLabels(filterBarStateOf(st));
  syncExploreFilterBar(st);
  renderExploreBody(st);
}

function mountExploreFilterControls(st: ExploreState, filterHost: HTMLElement) {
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

export function mountUsageExplore(rootEl: HTMLElement, options: MountExploreOptions) {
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

  const st: ExploreState = {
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
    refresh: (reqOpts?: unknown, reloadOpts?: { includeSubscriptions?: boolean }) => reloadExplore(st, reqOpts, reloadOpts),
    getFilter: () => ({ ...st.filter }),
    abortInFlight: () => abortExploreInFlight(st),
    syncFromNavigation: (navOpts?: { isPopState?: boolean }) => syncExploreFromNavigation(st, navOpts),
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
