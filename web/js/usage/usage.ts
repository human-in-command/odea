
export type Reply<R extends keyof import('../../../tests/front/types/api.generated.js').Routes> = import('../../../tests/front/types/api.generated.js').Reply<R>;

import { $, afterAction, api, clear, h } from '../core/core.js';
import { createRereadGate } from '../core/change-pure.js';
import { isAbortError } from '../core/core-pure.js';
import { current } from '../shell/state.js';
import { t as tr } from '../i18n/i18n.js';
import { renderUsageTop } from './usage-top.ts';
import { mountUsageExplore } from './usage-explore.ts';
import { mountUsageModels } from './usage-models.ts';
import {
  isUnfiltered24hFilter,
  planUsageOpenRequests,
  shouldBackgroundRefreshExplore,
  shouldUpdateUsageTop,
} from './usage-calls-pure.ts';

export const USAGE_EXPLORE_SLOT_ID = 'usage-explore-slot';

let usage: Reply<'GET /api/v3/ui/usage'> | null = null;
let titleEl: HTMLElement | null = null;
let topSlotEl: HTMLElement | null = null;
let exploreSlotEl: HTMLElement | null = null;
let exploreCtrl: ReturnType<typeof mountUsageExplore> | null = null;
let modelsCtrl: ReturnType<typeof mountUsageModels> | null = null;
let topAbort: AbortController | null = null;
let reqSeq = 0;
let contextStale = false;
let langStale = false;
let pendingPopState = false;

function view(): HTMLElement | null {
  return $('#view-consommation');
}

/** Guards against hidden-view background fetches and late renders after navigating away. */
export function isUsageViewActive(): boolean {
  const el = view();
  if (!el) return false;
  if (current !== null) return current === 'consommation';
  return el.classList.contains('on');
}

export function abortUsageInFlight() {
  if (topAbort) {
    topAbort.abort();
    topAbort = null;
  }
  if (exploreCtrl) exploreCtrl.abortInFlight();
  if (modelsCtrl) modelsCtrl.abort();
}

function hasOpenUsageInteraction(el: HTMLElement): boolean {
  if (exploreCtrl && exploreCtrl.isInteractionActive()) return true;
  if (typeof el.querySelector === 'function' && el.querySelector('.ue-range-pop, .ue-bars-track:hover')) return true;
  const active = typeof document !== 'undefined' ? document.activeElement : null;
  return Boolean(active && active.tagName === 'SELECT' && typeof el.contains === 'function' && el.contains(active));
}

async function fetchUsageTop(opts?: unknown) {
  if (!isUsageViewActive()) return;
  if (topAbort) topAbort.abort();
  const ac = new AbortController();
  topAbort = ac;
  const seq = ++reqSeq;
  const base = opts && typeof opts === 'object' ? (opts as { delayMs?: number }) : {};
  try {
    const u = (
      (await api('GET', '/api/v3/ui/usage?window=24h', undefined, { ...base, signal: ac.signal })) as Reply<'GET /api/v3/ui/usage'>
    );
    if (topAbort === ac) topAbort = null;
    if (seq !== reqSeq || ac.signal.aborted || !isUsageViewActive()) return;
    usage = u;
    renderUsageTop(topSlotEl, usage);
  } catch (e) {
    if (topAbort === ac) topAbort = null;
    if (ac.signal.aborted || isAbortError(e) || !isUsageViewActive()) return;
    if ((e as { status?: number } | null)?.status === 401) return;
    if (!usage) renderUsageTop(topSlotEl, null);
  }
}

function ensureMounted(el: HTMLElement) {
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

/** Explicit navigations/context changes force reload; background ticks pause while filtered/interacting. */
export async function loadUsage(full?: boolean, opts?: unknown) {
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

  const tasks: Promise<void>[] = [];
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

afterAction('consommation', (scope: import('../core/change-pure.js').ChangeScope | null | undefined) => {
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
