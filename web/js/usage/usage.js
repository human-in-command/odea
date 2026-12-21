// @ts-check
/*
 * Odea v2 — usage.js: the Consumption (`/usage`) screen entry point.
 * Mounts `#usage-top-slot` (points 1–4 rendered by `usage-top.js` from an unfiltered
 * 24h snapshot) above `#usage-explore-slot` (points 5–8 mounted by `usage-explore.js`).
 * Native ES module, no build tool; lazy-loaded by `screens.js`.
 */

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */

import { $, afterAction, api, clear, h } from '../core/core.js';
import { t as tr } from '../i18n/i18n.js';
import { renderUsageTop } from './usage-top.js';
import { mountUsageExplore } from './usage-explore.js';
import { isUnfiltered24hFilter, planUsageOpenRequests, shouldUpdateUsageTop } from './usage-calls-pure.js';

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
let reqSeq = 0;

/** @returns {HTMLElement | null} */
function view() {
  return $('#view-consommation');
}

/** @param {unknown} [opts] */
async function fetchUsageTop(opts) {
  const seq = ++reqSeq;
  try {
    const u = /** @type {Reply<'GET /api/v3/ui/usage'>} */ (
      await api('GET', '/api/v3/ui/usage?window=24h', undefined, opts)
    );
    if (seq !== reqSeq) return;
    usage = u;
    renderUsageTop(topSlotEl, usage);
  } catch (e) {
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
  topSlotEl = topEl;
  exploreSlotEl = exploreEl;
  clear(el).appendChild(
    h('div', { class: 'co-page' },
      h('div', { class: 'co-title' }, titleEl),
      topEl,
      exploreEl),
  );
  exploreCtrl = mountUsageExplore(exploreEl, {
    enableMinuteFetch: true,
    handleContextFilter: false,
    hasTopData: () => usage !== null,
    onNeedTop: () => { void fetchUsageTop(); },
    onData: (res, filter, includeSubscriptions) => {
      if (shouldUpdateUsageTop(filter, includeSubscriptions)) {
        usage = res;
        renderUsageTop(topSlotEl, usage);
      }
    },
    onError: (_err, filter) => {
      if (isUnfiltered24hFilter(filter) && !usage) {
        renderUsageTop(topSlotEl, null);
      }
    },
  });
}

/**
 * Loads the unfiltered top summary and refreshes the mounted exploration panel.
 * @param {boolean} [full]
 * @param {unknown} [opts]
 */
export async function loadUsage(full, opts) {
  const el = view();
  if (!el) return;
  const firstMount = !exploreSlotEl || !el.contains(exploreSlotEl);
  ensureMounted(el);
  if (!firstMount && !full && el.querySelector('.ue-range-pop, .ue-bars-track:hover')) return;

  const currentFilter = exploreCtrl ? exploreCtrl.getFilter() : null;
  const plan = planUsageOpenRequests(currentFilter);

  if (!firstMount && exploreCtrl) {
    void exploreCtrl.refresh(opts, { includeSubscriptions: plan.exploreIncludeSubscriptions });
  }
  if (!plan.fetchTopSeparately) return;

  await fetchUsageTop(opts);
}

afterAction('consommation', () => { void loadUsage(true); });
globalThis.addEventListener('odea:context-filter', () => { if (view()) void loadUsage(true); });
globalThis.addEventListener('odea:lang', () => {
  if (titleEl) titleEl.textContent = tr('usage.title');
  if (topSlotEl) renderUsageTop(topSlotEl, usage);
});
