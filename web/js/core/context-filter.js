/*
 * Odea v2 — the user's interface, context-filter.js:
 * the header's dynamic Spaces selector. One pill in the style of "Auto handoff" (`.ra-btn`)
 * shows the active space (All by default); a click opens a menu of exclusive choices
 * (`menuitemradio`) populated from `GET /api/v3/ui/spaces`. The menu closes on a choice,
 * on Escape or on a click outside, and focus returns to the pill.
 *
 * The active selection is stored in `localStorage` (`odea.context_filter`, v2 `{mode}`);
 * on each change `odea:context-filter` tells filtered screens to reload. Reloads the
 * spaces list on startup and whenever `odea:spaces-changed` fires, falling back to `all`
 * if the stored space was deleted. A screen that changes the spaces awaits
 * `refreshSpaces()` before reading a filtered list.
 */

import { $, api, appendAll, clear, h } from './core.js';
import { bindMenu } from './menu.js';
import {
  SPACE_ALL,
  activeSpaceLabel,
  contextLabels,
  contextMode,
  filterAppliesTo,
  filterForMode,
  loadFilter,
  nextFilterFromStorage,
  reconcileFilter,
  saveFilter,
  spaceChoices,
  spacesCatalogSig,
} from './context-filter-pure.js';
import { current } from '../shell/state.js';

/** @typedef {import('./context-filter-pure.js').ContextSpace} ContextSpace */
/** @typedef {{mode: string}} ContextFilter */

/** @type {ContextFilter|null} */
let filter = null;
/** @type {ContextSpace[]} */
let spaces = [];
let started = false;
/** @type {{close: (focusBtn: boolean) => void}|null} */
let menuCtrl = null;

/** The current filter state (read from storage the first time). */
export function currentContextFilter() {
  if (!filter) filter = loadFilter(globalThis.localStorage);
  return filter;
}

/** The cached list of user spaces fetched from GET /api/v3/ui/spaces. */
export function currentSpaces() {
  return spaces;
}

/** @param {boolean|undefined} [focusBtn] */
function closePop(focusBtn) {
  if (menuCtrl) menuCtrl.close(Boolean(focusBtn));
}

/** @param {string} mode @param {boolean} [focusBtn] */
function choose(mode, focusBtn = true) {
  const next = filterForMode(mode);
  if (contextMode(next) !== contextMode(currentContextFilter())) {
    filter = next;
    saveFilter(globalThis.localStorage, filter);
    dispatchEvent(new CustomEvent('odea:context-filter', { detail: filter }));
  }
  closePop(focusBtn);
  render();
}

/** @param {HTMLElement} pop */
function fillPop(pop) {
  const labels = contextLabels();
  pop.setAttribute('aria-label', labels.group);
  appendAll(clear(pop), spaceChoices(currentContextFilter(), spaces).map((c) => h('button', {
    class: 'cf-opt' + (c.on ? ' on' : ''), type: 'button', role: 'menuitemradio',
    'aria-checked': c.on ? 'true' : 'false', 'data-mode': c.mode, tabindex: c.on ? '0' : '-1',
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); choose(c.mode); },
  }, h('span', { class: 'cf-check', 'aria-hidden': 'true', text: c.on ? '✓' : '' }), h('span', { text: c.label }))));
}

function render() {
  const wrap = $('#context-filter');
  const btn = $('#context-filter-btn'); const pop = $('#context-filter-pop');
  if (!wrap || !btn || !pop) return;
  const labels = contextLabels();
  const mode = contextMode(currentContextFilter());
  const label = activeSpaceLabel(currentContextFilter(), spaces);
  wrap.hidden = !filterAppliesTo(current);
  if (wrap.hidden) closePop(false);
  btn.dataset.mode = mode;
  btn.title = `${labels.group} · ${label}`;
  btn.setAttribute('aria-label', btn.title);
  appendAll(clear(btn), [
    h('i', { class: 'ra-p' + (mode === SPACE_ALL ? '' : ' marche'), 'aria-hidden': 'true' }),
    h('b', { text: label })]);
  if (!pop.hidden) fillPop(pop);
}

function arm() {
  const btn = $('#context-filter-btn'); const pop = $('#context-filter-pop');
  if (!btn || !pop || btn.__armed) return;
  btn.__armed = true;
  menuCtrl = bindMenu({
    trigger: btn,
    panel: pop,
    itemSelector: '.cf-opt',
    focusSelector: '.cf-opt.on, .cf-opt',
    outsideIgnore: '#context-filter',
    closeOnTab: true,
    onOpen: () => fillPop(pop),
  });
}

/** @param {StorageEvent|null|undefined} ev */
function onStorage(ev) {
  const res = nextFilterFromStorage(currentContextFilter(), globalThis.localStorage, ev ? ev.key : null, spaces);
  filter = res.filter;
  if (res.changed) {
    dispatchEvent(new CustomEvent('odea:context-filter', { detail: filter }));
  }
  render();
}

/**
 * Reloads spaces from GET /api/v3/ui/spaces and reconciles the active filter. A screen that
 * just changed the spaces awaits this before a filtered read: a deleted active space has
 * then already fallen back to `all`.
 */
export async function refreshSpaces() {
  try {
    const prevSig = spacesCatalogSig(spaces);
    const res = await api('GET', '/api/v3/ui/spaces?context=all');
    spaces = (res && Array.isArray(res.items)) ? res.items : [];
    const nextSig = spacesCatalogSig(spaces);
    const rec = reconcileFilter(currentContextFilter(), spaces);
    if (rec.changed) {
      filter = rec.filter;
      saveFilter(globalThis.localStorage, filter);
      dispatchEvent(new CustomEvent('odea:context-filter', { detail: filter }));
    }
    render();
    if (nextSig !== prevSig) {
      dispatchEvent(new CustomEvent('odea:spaces-loaded', { detail: spaces }));
    }
  } catch {
    // Keep existing spaces list if offline or locked.
  }
}

/** Shows or hides the selector for the screen just displayed (called by app.js on navigation). */
export function syncContextFilterView() {
  render();
}

/** Draws the selector, loads server spaces, and keeps labels and cross-tab state in step. */
export function startContextFilter() {
  arm();
  render();
  if (!started) {
    started = true;
    addEventListener('odea:lang', render);
    addEventListener('storage', onStorage);
    addEventListener('odea:spaces-changed', () => { refreshSpaces(); });
  }
  refreshSpaces();
}
