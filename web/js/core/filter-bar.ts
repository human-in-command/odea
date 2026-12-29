import { appendAll, clear, h } from './core.ts';
import { bindDialog } from './dialog.ts';
import type { DialogController } from './dialog.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { canNarrow, facetOptions, hasFilters, holdsWords, pillText, searchOptions, toggleValue,
  withValues } from './filter-bar-pure.ts';
import type { FilterDimension, FilterState } from './filter-bar-pure.ts';

export type FacetOption = { value: string; label: string; count: number; weight: number; on: boolean };

export interface BarView<R extends object = object> {
  find: string;
  lead: HTMLElement | null;
  dims: FilterDimension<R>[];
  rows: R[];
  every: R[] | null;
  state: FilterState;
  narrowed: boolean;
  weight: (row: R) => number;
  figure: (option: FacetOption) => string;
}

export interface BarCtx<R extends object = object> {
  view: () => BarView<R>;
  query: () => string;
  setQuery: (next: string) => void;
  openKey: () => string | null;
  change: (next: FilterState) => void;
  open: (key: string) => void;
  closeDone: () => void;
}

const SEARCH_FROM = 8;
const GATHERED = '*';
const OF_EACH = 5;

let openBar: { el: HTMLElement; close: (focus: boolean) => void } | null = null;

function createFilterPopDialog(el: HTMLElement, onDismiss: () => string | null): DialogController {
  return bindDialog({
    manageHidden: false,
    bindTriggerClick: false,
    outsideIgnore: '.fb-pop, .fb-pill',
    initialFocus: null,
    onClose: ({ restoreFocus }) => {
      const key = onDismiss();
      if (restoreFocus && key) (el.querySelector(`[data-fb="pill:${key}"]`) as HTMLElement | null)?.focus();
    },
  });
}

function syncFilterPopDialog(popCtrl: DialogController, el: HTMLElement, openKey: string | null) {
  const pop = (el.querySelector('.fb-pop') as HTMLElement | null);
  const trig = openKey != null ? (el.querySelector(`[data-fb="pill:${openKey}"]`) as HTMLElement | null) : null;
  if (pop) {
    if (popCtrl.isOpen()) {
      popCtrl.setPanel(pop);
      popCtrl.setTrigger(trig);
    } else {
      popCtrl.open({ panel: pop, trigger: trig, focus: false });
    }
  } else if (popCtrl.isOpen()) {
    popCtrl.close({ restoreFocus: false });
  }
}

function renderFilterOption<R extends object>(dim: FilterDimension<R>, o: FacetOption, view: BarView<R>, change: (next: FilterState) => void) {
  return h('button', { class: `fb-opt${o.on ? ' on' : ''}`, type: 'button', role: 'checkbox',
    'aria-checked': o.on ? 'true' : 'false', dataset: { fb: `opt:${dim.key}:${o.value}` },
    onclick: () => change(toggleValue(view.state, dim.key, o.value)) },
  h('span', { class: 'fb-tick', 'aria-hidden': 'true', text: o.on ? '✓' : '' }),
  h('span', { class: 'fb-opt-name', text: o.label, title: o.label }),
  h('span', { class: 'fb-opt-n', text: view.figure(o) }));
}

function captureBarFocus(rest: HTMLElement) {
  const focused = rest.contains(document.activeElement) ? (document.activeElement as HTMLElement) : null;
  const mark = focused && focused.dataset.fb;
  const caret = focused && focused.tagName === 'INPUT' ? (focused as HTMLInputElement).selectionStart : null;
  return { mark, caret };
}

function restoreBarFocus(el: HTMLElement, { mark, caret }: { mark: string | undefined | null; caret: number | null }) {
  if (!mark) return;
  const again = ([...el.querySelectorAll('[data-fb]')].find((n) => (n as HTMLElement).dataset.fb === mark) as HTMLElement | undefined);
  again?.focus({ preventScroll: true });
  if (again && caret != null && 'setSelectionRange' in again) (again as HTMLInputElement).setSelectionRange(caret, caret);
}

function buildFilterSearch(query: string, onInput: (nextQuery: string) => void) {
  const search = h('input', { class: 'fb-search', type: 'search', 'data-poll-free': true,
    dataset: { fb: 'search' }, placeholder: tp('filters.search'), 'aria-label': tp('filters.search') });
  search.value = query;
  search.addEventListener('input', () => onInput(search.value));
  return search;
}

export function choiceChips(list: [string, string, string?][], current: string, choose: (id: string) => void, label: string) {
  return h('div', { class: 'fb-seg', role: 'group', 'aria-label': label },
    list.map(([id, text, count]) => h('button', { class: `fb-chip${id === current ? ' on' : ''}`, type: 'button',
      dataset: { fb: `choice:${id}` }, 'aria-pressed': id === current ? 'true' : 'false',
      onclick: () => choose(id) }, text, count ? h('span', { class: 'fb-n', text: count }) : null)));
}

function everyOption<R extends object>(ctx: BarCtx<R>, dim: FilterDimension<R>): FacetOption[] {
  const view = ctx.view();
  return facetOptions(view.every || view.rows, view.dims, { [dim.key]: view.state[dim.key] || [] }, dim.key, view.weight);
}

function inlineChips<R extends object>(ctx: BarCtx<R>, dim: FilterDimension<R>) {
  const view = ctx.view();
  const options = everyOption(ctx, dim);
  if (!canNarrow(options, (view.every || view.rows).length)) return null;
  return h('div', { class: 'fb-inline', role: 'group', 'aria-label': dim.label },
    options.map((o) => h('button', { class: `fb-chip${o.on ? ' on' : ''}`, type: 'button',
      dataset: { fb: `${dim.key}:${o.value}` }, 'aria-pressed': o.on ? 'true' : 'false',
      onclick: () => ctx.change(toggleValue(ctx.view().state, dim.key, o.value)) }, o.label)));
}

function pill<R extends object>(ctx: BarCtx<R>, dim: FilterDimension<R>) {
  const view = ctx.view();
  const { label, choice } = pillText(dim, view.state);
  const isOpen = ctx.openKey() === dim.key;
  if (!isOpen && !canNarrow(everyOption(ctx, dim), (view.every || view.rows).length)) return null;
  return h('span', { class: 'fb-wrap' },
    h('button', { class: `fb-pill${choice ? ' on' : ''}`, type: 'button', dataset: { fb: `pill:${dim.key}` },
      'aria-haspopup': 'dialog', 'aria-expanded': isOpen ? 'true' : 'false', onclick: () => ctx.open(dim.key) },
    h('span', { text: label }), choice ? h('b', { text: choice }) : null,
    h('i', { class: 'fb-caret', 'aria-hidden': 'true' })),
    isOpen ? popover(ctx, dim) : null);
}

/** Gathered pill. */
function gatheredPill<R extends object>(ctx: BarCtx<R>) {
  const view = ctx.view();
  const isOpen = ctx.openKey() === GATHERED;
  const offered = view.dims.some((d) => canNarrow(everyOption(ctx, d), (view.every || view.rows).length));
  return [
    isOpen || offered ? h('span', { class: 'fb-wrap' },
      h('button', { class: 'fb-pill', type: 'button', dataset: { fb: `pill:${GATHERED}` },
        'aria-haspopup': 'dialog', 'aria-expanded': isOpen ? 'true' : 'false', onclick: () => ctx.open(GATHERED) },
      tp('filters.add'), h('i', { class: 'fb-caret', 'aria-hidden': 'true' })),
      isOpen ? gatheredPopover(ctx) : null) : null,
    view.dims.flatMap((d) => (view.state[d.key] || []).map((value) => h('button', { class: 'fb-pill on', type: 'button',
      dataset: { fb: `chip:${d.key}:${value}` }, 'aria-label': tp('filters.remove', { nom: `${d.label} ${d.name(value)}` }),
      onclick: () => ctx.change(toggleValue(ctx.view().state, d.key, value)) },
    h('span', { text: d.label }), h('b', { text: d.name(value) }), h('i', { class: 'fb-x', 'aria-hidden': 'true', text: '×' })))),
  ];
}

function gatheredPopover<R extends object>(ctx: BarCtx<R>) {
  const view = ctx.view();
  const groups = view.dims.map((dim) => ({ dim, options: facetOptions(view.rows, view.dims, view.state, dim.key, view.weight) }))
    .filter(({ options }) => canNarrow(options, (view.every || view.rows).length));
  const list = h('div', { class: 'fb-list' });
  const fill = () => {
    const query = ctx.query();
    const found = groups.map(({ dim, options }) => ({ dim, shown: options.filter((o) => holdsWords(`${dim.label} ${o.label}`, query)) }))
      .filter(({ shown }) => shown.length);
    appendAll(clear(list), found.length ? found.map(({ dim, shown }) => h('section', { 'aria-label': dim.label },
      h('h4', { text: dim.label }),
      (query ? shown : shown.slice(0, OF_EACH)).map((o) => option(ctx, dim, o)),
      !query && shown.length > OF_EACH ? h('p', { class: 'fb-none', text: `+ ${shown.length - OF_EACH}` }) : null))
      : [h('p', { class: 'fb-none', text: tp('filters.none') })]);
  };
  fill();
  return h('div', { class: 'fb-pop fb-pop-all', role: 'dialog', 'aria-label': tp('filters.add') },
    h('div', { class: 'fb-pop-head' }, h('b', { text: tp('filters.add') }),
      h('button', { class: 'fb-link fb-done', type: 'button', text: tp('filters.done'), onclick: () => ctx.closeDone() })),
    searchField(ctx, fill), list);
}

function option<R extends object>(ctx: BarCtx<R>, dim: FilterDimension<R>, o: FacetOption) {
  return renderFilterOption(dim, o, ctx.view(), ctx.change);
}

function searchField<R extends object>(ctx: BarCtx<R>, fill: () => void) {
  return buildFilterSearch(ctx.query(), (nextQuery) => { ctx.setQuery(nextQuery); fill(); });
}

function popover<R extends object>(ctx: BarCtx<R>, dim: FilterDimension<R>) {
  const view = ctx.view();
  const options = facetOptions(view.rows, view.dims, view.state, dim.key, view.weight);
  const held = view.state[dim.key] || [];
  const list = h('div', { class: 'fb-list' });
  const fill = () => {
    const shown = searchOptions(options, ctx.query());
    appendAll(clear(list), shown.length ? shown.map((o) => option(ctx, dim, o))
      : [h('p', { class: 'fb-none', text: tp('filters.none') })]);
  };
  fill();
  const search = options.length >= SEARCH_FROM ? searchField(ctx, fill) : null;
  return h('div', { class: 'fb-pop', role: 'dialog', 'aria-label': dim.label },
    h('div', { class: 'fb-pop-head' },
      h('b', { text: dim.label }),
      held.length ? h('button', { class: 'fb-link', type: 'button', dataset: { fb: 'reset' },
        text: tp('filters.all'), onclick: () => ctx.change(withValues(ctx.view().state, dim.key, [])) }) : null,
      h('button', { class: 'fb-link fb-done', type: 'button', text: tp('filters.done'),
        onclick: () => ctx.closeDone() })),
    search, list);
}

export function createFilterBar<R extends object = object>({ onChange, onFind = null, onClear = null, gathered = false }: {
  onChange: (state: FilterState) => void;
  onFind?: ((query: string) => void) | null;
  onClear?: (() => void) | null;
  gathered?: boolean;
}) {
  // Never redrawn so IME/accent composition is not interrupted.
  const find = onFind ? h('input', { class: 'fb-find', type: 'search', spellcheck: 'false', dataset: { pollFree: '' },
    placeholder: tp('filters.search'), 'aria-label': tp('filters.search'), oninput: () => onFind(find.value) }) : null;
  const rest = h('div', { class: 'fb-rest' });
  const el = h('div', { class: 'fb', role: 'search', 'aria-label': tp('filters.aria') }, find, rest);
  let view: BarView<R> = { find: '', lead: null, dims: [], rows: [], every: null, state: {}, narrowed: false, weight: () => 1,
    figure: (o) => String(o.count) };
  let openKey: string | null = null;
  let query = '';

  const popCtrl: DialogController = createFilterPopDialog(el, () => {
    if (openKey == null) return null;
    const key = openKey;
    openKey = null;
    query = '';
    if (openBar === bar) openBar = null;
    draw();
    return key;
  });

  const bar = {
    el,
    update(next: Partial<BarView<R>>) { view = { ...view, ...next }; draw(); },
    close(focus: boolean) {
      const key = openKey;
      openKey = null; query = '';
      if (openBar === bar) openBar = null;
      popCtrl.close({ restoreFocus: false });
      draw();
      if (focus && key) el.querySelector(`[data-fb="pill:${key}"]`)?.focus();
    },
  };

  const change = (state: FilterState) => { view = { ...view, state }; draw(); onChange(state); };

  function open(key: string) {
    if (openKey === key) { bar.close(false); return; }
    if (openBar && openBar !== bar) openBar.close(false);
    openBar = bar; openKey = key; query = '';
    draw();
    // Focus search on hover devices only; on touch the virtual keyboard would hide the list.
    if (matchMedia('(hover: hover)').matches) el.querySelector('.fb-search')?.focus({ preventScroll: true });
  }

  const ctx: BarCtx<R> = {
    view: () => view,
    query: () => query,
    setQuery: (next) => { query = next; },
    openKey: () => openKey,
    change,
    open,
    closeDone: () => bar.close(true),
  };

  function draw() {
    const heldFocus = captureBarFocus(rest);
    const scroll = el.querySelector('.fb-list')?.scrollTop || 0;
    const scrollX = [rest.scrollLeft, el.querySelector('.fb-dims')?.scrollLeft || 0];
    const on = hasFilters(view.state) || view.narrowed;
    el.classList.toggle('is-open', openKey != null);
    if (find && find.value !== view.find) find.value = view.find;
    appendAll(clear(rest), [
      view.lead,
      h('div', { class: 'fb-dims' },
        gathered ? gatheredPill(ctx) : [view.dims.filter((d) => d.inline).map((d) => inlineChips(ctx, d)),
          view.dims.filter((d) => !d.inline).map((d) => pill(ctx, d))],
        on ? h('button', { class: 'fb-link fb-clear', type: 'button', dataset: { fb: 'clear' },
          text: tp('filters.clear'), onclick: () => { openKey = null; if (onClear) onClear(); else change({}); } }) : null),
    ]);
    const dims = el.querySelector('.fb-dims');
    if (dims) [rest.scrollLeft, dims.scrollLeft] = scrollX;
    // Anchor right if the popover would overflow the viewport.
    const pop = el.querySelector('.fb-pop');
    if (pop && pop.getBoundingClientRect().right > innerWidth - 8) pop.classList.add('is-end');
    syncFilterPopDialog(popCtrl, el, openKey);
    const list = el.querySelector('.fb-list');
    if (list) list.scrollTop = scroll;
    restoreBarFocus(el, heldFocus);
  }

  return bar;
}
