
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
import { bindPopoverClamp, clampPopover } from '../shell/popover-clamp.js';

/** @typedef {import('./context-filter-pure.js').ContextSpace} ContextSpace */
/** @typedef {{mode: string}} ContextFilter */

/** @type {ContextFilter|null} */
let filter = null;
/** @type {ContextSpace[]} */
let spaces = [];
let started = false;
/** @type {{close: (focusBtn: boolean) => void}|null} */
let menuCtrl = null;

export function currentContextFilter() {
  if (!filter) filter = loadFilter(globalThis.localStorage);
  return filter;
}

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
  if (!pop.hidden) { fillPop(pop); clampPopover(pop); }
}

function arm() {
  const btn = $('#context-filter-btn'); const pop = $('#context-filter-pop');
  if (!btn || !pop || btn.__armed) return;
  btn.__armed = true;
  const popClamp = bindPopoverClamp(pop);
  menuCtrl = bindMenu({
    trigger: btn,
    panel: pop,
    itemSelector: '.cf-opt',
    focusSelector: '.cf-opt.on, .cf-opt',
    outsideIgnore: '#context-filter',
    closeOnTab: true,
    onOpen: () => { fillPop(pop); popClamp.clamp(); },
    onClose: () => { popClamp.reset(); },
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
  }
}

export function syncContextFilterView() {
  render();
}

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
