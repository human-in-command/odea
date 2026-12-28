import { $, api, appendAll, clear, h } from './core.ts';
import { bindMenu } from './menu.ts';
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
} from './context-filter-pure.ts';
import type { ContextSpace } from './context-filter-pure.ts';
import { current } from '../shell/state.js';
import { bindPopoverClamp, clampPopover } from '../shell/popover-clamp.js';

interface ContextFilter {
  mode: string;
}

let filter: ContextFilter | null = null;
let spaces: ContextSpace[] = [];
let started = false;
let menuCtrl: { close: (focusBtn: boolean) => void } | null = null;

export function currentContextFilter() {
  if (!filter) filter = loadFilter(globalThis.localStorage);
  return filter;
}

export function currentSpaces() {
  return spaces;
}

function closePop(focusBtn?: boolean) {
  if (menuCtrl) menuCtrl.close(Boolean(focusBtn));
}

function choose(mode: string, focusBtn = true) {
  const next = filterForMode(mode);
  if (contextMode(next) !== contextMode(currentContextFilter())) {
    filter = next;
    saveFilter(globalThis.localStorage, filter);
    dispatchEvent(new CustomEvent('odea:context-filter', { detail: filter }));
  }
  closePop(focusBtn);
  render();
}

function fillPop(pop: HTMLElement) {
  const labels = contextLabels();
  pop.setAttribute('aria-label', labels.group);
  appendAll(clear(pop), spaceChoices(currentContextFilter(), spaces).map((c) => h('button', {
    class: 'cf-opt' + (c.on ? ' on' : ''), type: 'button', role: 'menuitemradio',
    'aria-checked': c.on ? 'true' : 'false', 'data-mode': c.mode, tabindex: c.on ? '0' : '-1',
    onclick: (ev: Event) => { ev.stopPropagation(); choose(c.mode); },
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
  const btn = $('#context-filter-btn') as (HTMLElement & { __armed?: boolean }) | null;
  const pop = $('#context-filter-pop');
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

function onStorage(ev: StorageEvent | null | undefined) {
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
