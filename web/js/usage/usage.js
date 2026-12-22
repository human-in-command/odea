// @ts-check
/*
 * Odea v2 — usage.js: the Consumption (`/usage`) screen entry point.
 * Mounts `#usage-top-slot` (points 1–4 rendered by `usage-top.js` from an unfiltered
 * 24h snapshot) above `#usage-explore-slot` (points 5–8 mounted by `usage-explore.js`).
 * Guards against hidden-view renders, aborts in-flight requests on route departure,
 * throttles `odea:change` refreshes, and preserves open `<select>` controls.
 * Native ES module, no build tool; lazy-loaded by `screens.js`.
 */

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */

import { $, afterAction, api, clear, h } from '../core/core.js';
import { createRereadGate } from '../core/change-pure.js';
import { isAbortError } from '../core/core-pure.js';
import { current } from '../shell/state.js';
import { t as tr } from '../i18n/i18n.js';
import { renderUsageTop } from './usage-top.js';
import { mountUsageExplore } from './usage-explore.js';
import { mountUsageModels } from './usage-models.js';
import {
  isUnfiltered24hFilter,
  planUsageOpenRequests,
  shouldBackgroundRefreshExplore,
  shouldUpdateUsageTop,
} from './usage-calls-pure.js';

export const USAGE_EXPLORE_SLOT_ID = 'usage-explore-slot';

/** @type {Reply<'GET /api/v3/ui/usage'> | null} */
let usage = null;
/** @type {HTMLElement | null} */
let titleEl = null;
/** @type {HTMLElement | null} */
let topSlotEl = null;
/** @type {HTMLElement | null} */
let exploreSlotEl = null;
/** @type {ReturnType<typeof mountUsageExplore> | null} */
let exploreCtrl = null;
/** @type {ReturnType<typeof mountUsageModels> | null} */
let modelsCtrl = null;
/** @type {AbortController | null} */
let topAbort = null;
let reqSeq = 0;
let contextStale = false;
let langStale = false;
let pendingPopState = false;

/** @returns {HTMLElement | null} */
function view() {
  return $('#view-consommation');
}

/**
 * True only when the Usage screen is mounted and actively displayed.
 * Prevents hidden-view background fetches and late renders after navigating away.
 * @returns {boolean}
 */
export function isUsageViewActive() {
  const el = view();
  if (!el) return false;
  if (current !== null) return current === 'consommation';
  return el.classList.contains('on');
}

/** Aborts all in-flight Usage top and exploration requests. */
export function abortUsageInFlight() {
  if (topAbort) {
    topAbort.abort();
    topAbort = null;
  }
  if (exploreCtrl) exploreCtrl.abortInFlight();
  if (modelsCtrl) modelsCtrl.abort();
}

/** @param {HTMLElement} el @returns {boolean} */
function hasOpenUsageInteraction(el) {
  if (exploreCtrl && exploreCtrl.isInteractionActive()) return true;
  if (typeof el.querySelector === 'function' && el.querySelector('.ue-range-pop, .ue-bars-track:hover')) return true;
  const active = typeof document !== 'undefined' ? document.activeElement : null;
  return Boolean(active && active.tagName === 'SELECT' && typeof el.contains === 'function' && el.contains(active));
}

/** @param {unknown} [opts] */
async function fetchUsageTop(opts) {
  if (!isUsageViewActive()) return;
  if (topAbort) topAbort.abort();
  const ac = new AbortController();
  topAbort = ac;
  const seq = ++reqSeq;
  const base = opts && typeof opts === 'object' ? /** @type {{ delayMs?: number }} */ (opts) : {};
  try {
    const u = /** @type {Reply<'GET /api/v3/ui/usage'>} */ (
      await api('GET', '/api/v3/ui/usage?window=24h', undefined, { ...base, signal: ac.signal })
    );
    if (topAbort === ac) topAbort = null;
    if (seq !== reqSeq || ac.signal.aborted || !isUsageViewActive()) return;
    usage = u;
    renderUsageTop(topSlotEl, usage);
  } catch (e) {
    if (topAbort === ac) topAbort = null;
    if (ac.signal.aborted || isAbortError(e) || !isUsageViewActive()) return;
    if (/** @type {{ status?: number } | null} */ (e)?.status === 401) return;
    if (!usage) renderUsageTop(topSlotEl, null);
  }
}

/** @param {HTMLElement} el */
function ensureMounted(el) {
  if (exploreSlotEl && el.contains(exploreSlotEl) && topSlotEl && el.contains(topSlotEl)) return;
  if (exploreCtrl) {
    exploreCtrl.destroy();
    exploreCtrl = null;
  }
  titleEl = h('h1', { text: tr('usage.title') });
  const topEl = h('div', { id: 'usage-top-slot', 'data-usage-slot': 'top', hidden: true });
  const exploreEl = h('div', { id: USAGE_EXPLORE_SLOT_ID, 'data-usage-slot': 'explore' });
  const modelsEl = h('div', { id: 'usage-models-slot', 'data-usage-slot': 'models', hidden: true });
  if (modelsCtrl) modelsCtrl.abort();
  modelsCtrl = mountUsageModels(modelsEl);
  topSlotEl = topEl;
  exploreSlotEl = exploreEl;
  clear(el).appendChild(
    h('div', { class: 'co-page' },
      h('div', { class: 'co-title' }, titleEl),
      topEl,
      exploreEl,
      modelsEl),
  );
  exploreCtrl = mountUsageExplore(exploreEl, {
    enableMinuteFetch: true,
    handleContextFilter: false,
    handlePopState: false,
    isActive: isUsageViewActive,
    hasTopData: () => usage !== null,
    onNeedTop: () => { void fetchUsageTop(); },
    onData: (res, filter, includeSubscriptions) => {
      if (!isUsageViewActive()) return;
      void modelsCtrl?.load(filter);
      if (shouldUpdateUsageTop(filter, includeSubscriptions)) {
        usage = res;
        renderUsageTop(topSlotEl, usage);
      }
    },
    onError: (_err, filter) => {
      if (!isUsageViewActive()) return;
      if (isUnfiltered24hFilter(filter) && !usage) {
        renderUsageTop(topSlotEl, null);
      }
    },
  });
}

/**
 * Loads the unfiltered top summary and refreshes the mounted exploration panel.
 * Explicit navigations (`full === true`) and stale context-filter returns always reload
 * even under active filters; background ticks (`full === false`) pause while interacting
 * with controls or while exploring a filtered selection.
 * @param {boolean} [full]
 * @param {unknown} [opts]
 */
export async function loadUsage(full, opts) {
  const el = view();
  if (!el || !isUsageViewActive()) return;
  const firstMount = !exploreSlotEl || !el.contains(exploreSlotEl);
  ensureMounted(el);

  const isPop = pendingPopState;
  pendingPopState = false;
  const forceReload = Boolean(full || contextStale);

  if (langStale) {
    langStale = false;
    if (titleEl) titleEl.textContent = tr('usage.title');
    if (topSlotEl) renderUsageTop(topSlotEl, usage);
    if (!firstMount && exploreCtrl) exploreCtrl.redrawForLang();
    modelsCtrl?.redraw();
  }

  if (!firstMount && full && exploreCtrl) {
    exploreCtrl.syncFromNavigation({ isPopState: isPop });
  }

  const currentFilter = exploreCtrl ? exploreCtrl.getFilter() : null;
  if (!firstMount && !forceReload) {
    if (!shouldBackgroundRefreshExplore(currentFilter, hasOpenUsageInteraction(el))) {
      return;
    }
  }

  contextStale = false;
  const plan = planUsageOpenRequests(currentFilter);

  /** @type {Promise<void>[]} */
  const tasks = [];
  if (!firstMount && exploreCtrl) {
    tasks.push(exploreCtrl.refresh(opts, { includeSubscriptions: plan.exploreIncludeSubscriptions }));
  }
  if (plan.fetchTopSeparately) {
    tasks.push(fetchUsageTop(opts));
  }
  if (tasks.length > 0) await Promise.all(tasks);
}

const rereadGate = createRereadGate({
  run: () => loadUsage(false),
});

afterAction('consommation', (/** @type {import('../core/change-pure.js').ChangeScope | null | undefined} */ scope) => {
  if (!isUsageViewActive()) return;
  void rereadGate.request(scope);
});

globalThis.addEventListener('odea:navigation', () => {
  pendingPopState = false;
  if (!isUsageViewActive()) abortUsageInFlight();
});

globalThis.addEventListener('popstate', () => {
  if (!isUsageViewActive()) {
    pendingPopState = false;
    abortUsageInFlight();
    return;
  }
  pendingPopState = true;
});

globalThis.addEventListener('odea:context-filter', () => {
  usage = null;
  if (exploreCtrl) exploreCtrl.resetOptionsCache();
  if (isUsageViewActive()) {
    contextStale = false;
    void loadUsage(true);
  } else {
    contextStale = true;
  }
});

globalThis.addEventListener('odea:lang', () => {
  if (!isUsageViewActive()) {
    langStale = true;
    return;
  }
  if (titleEl) titleEl.textContent = tr('usage.title');
  if (topSlotEl) renderUsageTop(topSlotEl, usage);
  modelsCtrl?.redraw();
  if (exploreCtrl) exploreCtrl.redrawForLang();
});
