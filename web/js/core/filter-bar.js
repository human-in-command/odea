/*
 * Odea — filter-bar.js: the filter bar shared by the Usage, Documents and Sessions screens.
 * On one line, right above what it filters: a search field if the screen wants one, its own
 * leading control (a period), the chips of an inline dimension, then one pill per other
 * dimension. A control that could not narrow anything does not show. A pill opens a
 * list where several values can be ticked; it stays open while ticking, and the screen
 * redraws underneath. On a phone the list is a sheet at the bottom of the screen. A
 * `gathered` bar has one pill, "Filter", whose list holds every dimension, and a chip to let
 * go of each value chosen.
 *
 * The bar keeps its own node: the screen mounts `bar.el` once and calls `bar.update(…)` at
 * each read, so that an open list, its search and the focus survive the poll. The rules live
 * in filter-bar-pure.js.
 */

import { appendAll, clear, h } from './core.js';
import { bindDialog } from './dialog.js';
import { tp } from '../i18n/i18n-pure.js';
import { canNarrow, facetOptions, hasFilters, holdsWords, pillText, searchOptions, toggleValue,
  withValues } from './filter-bar-pure.js';

/** @typedef {import('./filter-bar-pure.js').FilterDimension} FilterDimension */
/** @typedef {import('./filter-bar-pure.js').FilterState} FilterState */

/**
 * One option of a dimension, as the pure rules count it.
 * @typedef {{value: string, label: string, count: number, weight: number, on: boolean}} FacetOption
 */

/**
 * What the bar draws: the rows, the dimensions and the state, as the screen gives them.
 * @typedef {object} BarView
 * @property {string} find
 * @property {HTMLElement|null} lead
 * @property {FilterDimension[]} dims
 * @property {object[]} rows
 * @property {object[]|null} every
 * @property {FilterState} state
 * @property {boolean} narrowed
 * @property {(row: object) => number} weight
 * @property {(option: FacetOption) => string} figure
 */

/**
 * What the drawing functions read and do, handed over from the bar's closure.
 * @typedef {object} BarCtx
 * @property {() => BarView} view
 * @property {() => string} query
 * @property {(next: string) => void} setQuery
 * @property {() => string | null} openKey
 * @property {(next: FilterState) => void} change
 * @property {(key: string) => void} open
 * @property {() => void} closeDone
 */

const SEARCH_FROM = 8;   // a list this long gets a search field
const GATHERED = '*';    // the open list of a gathered bar
const OF_EACH = 5;       // what a gathered list shows of each dimension before one searches

/** @type {{ el: HTMLElement, update: (next: Partial<BarView>) => void, close: (focus: boolean) => void } | null} */
let openBar = null;      // one list open at a time, all bars together

/** @param {HTMLElement} el @param {() => string | null} onDismiss @returns {import('./dialog.js').DialogController} */
function createFilterPopDialog(el, onDismiss) {
  return bindDialog({
    manageHidden: false,
    bindTriggerClick: false,
    outsideIgnore: '.fb-pop, .fb-pill',
    initialFocus: null,
    onClose: ({ restoreFocus }) => {
      const key = onDismiss();
      if (restoreFocus && key) /** @type {HTMLElement | null} */ (el.querySelector(`[data-fb="pill:${key}"]`))?.focus();
    },
  });
}

/** @param {import('./dialog.js').DialogController} popCtrl @param {HTMLElement} el @param {string | null} openKey */
function syncFilterPopDialog(popCtrl, el, openKey) {
  const pop = /** @type {HTMLElement | null} */ (el.querySelector('.fb-pop'));
  const trig = openKey != null ? /** @type {HTMLElement | null} */ (el.querySelector(`[data-fb="pill:${openKey}"]`)) : null;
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

/** @param {FilterDimension} dim @param {FacetOption} o @param {BarView} view @param {(next: FilterState) => void} change */
function renderFilterOption(dim, o, view, change) {
  return h('button', { class: `fb-opt${o.on ? ' on' : ''}`, type: 'button', role: 'checkbox',
    'aria-checked': o.on ? 'true' : 'false', dataset: { fb: `opt:${dim.key}:${o.value}` },
    onclick: () => change(toggleValue(view.state, dim.key, o.value)) },
  h('span', { class: 'fb-tick', 'aria-hidden': 'true', text: o.on ? '✓' : '' }),
  h('span', { class: 'fb-opt-name', text: o.label, title: o.label }),
  h('span', { class: 'fb-opt-n', text: view.figure(o) }));
}

/** @param {HTMLElement} rest */
function captureBarFocus(rest) {
  const focused = rest.contains(document.activeElement) ? /** @type {HTMLElement} */ (document.activeElement) : null;
  const mark = focused && focused.dataset.fb;
  const caret = focused && focused.tagName === 'INPUT' ? /** @type {HTMLInputElement} */ (focused).selectionStart : null;
  return { mark, caret };
}

/** @param {HTMLElement} el @param {{ mark: string | undefined | null, caret: number | null }} held */
function restoreBarFocus(el, { mark, caret }) {
  if (!mark) return;
  const again = /** @type {HTMLElement | undefined} */ ([...el.querySelectorAll('[data-fb]')].find((n) => /** @type {HTMLElement} */ (n).dataset.fb === mark));
  again?.focus({ preventScroll: true });
  if (again && caret != null && 'setSelectionRange' in again) /** @type {HTMLInputElement} */ (again).setSelectionRange(caret, caret);
}

/** @param {string} query @param {(nextQuery: string) => void} onInput */
function buildFilterSearch(query, onInput) {
  const search = h('input', { class: 'fb-search', type: 'search', 'data-poll-free': true,
    dataset: { fb: 'search' }, placeholder: tp('filters.search'), 'aria-label': tp('filters.search') });
  search.value = query;
  search.addEventListener('input', () => onInput(search.value));
  return search;
}

/**
 * The chips of one exclusive choice (a period, a view): `list` is `[[id, label, count?], …]`.
 * @param {[string, string, string?][]} list
 * @param {string} current
 * @param {(id: string) => void} choose
 * @param {string} label
 */
export function choiceChips(list, current, choose, label) {
  return h('div', { class: 'fb-seg', role: 'group', 'aria-label': label },
    list.map(([id, text, count]) => h('button', { class: `fb-chip${id === current ? ' on' : ''}`, type: 'button',
      dataset: { fb: `choice:${id}` }, 'aria-pressed': id === current ? 'true' : 'false',
      onclick: () => choose(id) }, text, count ? h('span', { class: 'fb-n', text: count }) : null)));
}

/** Every option of one dimension, as the other filters leave it (it decides what shows). */
/** @param {BarCtx} ctx @param {FilterDimension} dim @returns {FacetOption[]} */
function everyOption(ctx, dim) {
  const view = ctx.view();
  return facetOptions(view.every || view.rows, view.dims, { [dim.key]: view.state[dim.key] || [] }, dim.key, view.weight);
}

/** @param {BarCtx} ctx @param {FilterDimension} dim */
function inlineChips(ctx, dim) {
  const view = ctx.view();
  const options = everyOption(ctx, dim);
  if (!canNarrow(options, (view.every || view.rows).length)) return null;
  return h('div', { class: 'fb-inline', role: 'group', 'aria-label': dim.label },
    options.map((o) => h('button', { class: `fb-chip${o.on ? ' on' : ''}`, type: 'button',
      dataset: { fb: `${dim.key}:${o.value}` }, 'aria-pressed': o.on ? 'true' : 'false',
      onclick: () => ctx.change(toggleValue(ctx.view().state, dim.key, o.value)) }, o.label)));
}

/** @param {BarCtx} ctx @param {FilterDimension} dim */
function pill(ctx, dim) {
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

/** The one pill of a gathered bar, then a chip per value chosen. @param {BarCtx} ctx */
function gatheredPill(ctx) {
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

/** @param {BarCtx} ctx */
function gatheredPopover(ctx) {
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

/** @param {BarCtx} ctx @param {FilterDimension} dim @param {FacetOption} o */
function option(ctx, dim, o) {
  return renderFilterOption(dim, o, ctx.view(), ctx.change);
}

/**
 * The search field of a list, `fill` redrawing what it finds.
 * @param {BarCtx} ctx @param {() => void} fill
 */
function searchField(ctx, fill) {
  return buildFilterSearch(ctx.query(), (nextQuery) => { ctx.setQuery(nextQuery); fill(); });
}

/** @param {BarCtx} ctx @param {FilterDimension} dim */
function popover(ctx, dim) {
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

/**
 * A filter bar. `onChange(state)` is called at each choice, `onFind(query)` as one types in
 * the search field (no `onFind`: no field), `onClear()` by the link that lifts everything
 * (`onChange({})` by default), `gathered`: one list for all the dimensions.
 * `update({ find, lead, dims, rows, every, state, narrowed, weight, figure })`: `find` the words typed,
 * `lead` a node or null, `rows` what the options count, `every` the rows before anything
 * narrowed them (they decide which controls show; `rows` by default), `narrowed` whether there is
 * something to lift, beyond the filters, `weight(row)` what
 * orders the options, `figure(option)` the number shown beside each.
 * @param {{onChange: (state: FilterState) => void, onFind?: ((query: string) => void) | null, onClear?: (() => void) | null, gathered?: boolean}} options
 */
/**
 * @param {{onChange: (state: import('./filter-bar-pure.js').FilterState) => void, onFind?: ((query: string) => void) | null, onClear?: (() => void) | null, gathered?: boolean}} opts
 */
export function createFilterBar({ onChange, onFind = null, onClear = null, gathered = false }) {
  // The field is never redrawn: a redraw would cut an accent being composed.
  const find = onFind ? h('input', { class: 'fb-find', type: 'search', spellcheck: 'false', dataset: { pollFree: '' },
    placeholder: tp('filters.search'), 'aria-label': tp('filters.search'), oninput: () => onFind(find.value) }) : null;
  const rest = h('div', { class: 'fb-rest' });
  const el = h('div', { class: 'fb', role: 'search', 'aria-label': tp('filters.aria') }, find, rest);
  /** @type {BarView} */
  let view = { find: '', lead: null, dims: [], rows: [], every: null, state: {}, narrowed: false, weight: () => 1,
    figure: (o) => String(o.count) };
  /** @type {string | null} */
  let openKey = null;
  let query = '';

  /** @type {import('./dialog.js').DialogController} */
  const popCtrl = createFilterPopDialog(el, () => {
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
    /** @param {Partial<BarView>} next */
    update(next) { view = { ...view, ...next }; draw(); },
    /** @param {boolean} focus */
    close(focus) {
      const key = openKey;
      openKey = null; query = '';
      if (openBar === bar) openBar = null;
      popCtrl.close({ restoreFocus: false });
      draw();
      if (focus && key) el.querySelector(`[data-fb="pill:${key}"]`)?.focus();
    },
  };

  /** @param {FilterState} state */
  const change = (state) => { view = { ...view, state }; draw(); onChange(state); };

  /** @param {string} key */
  function open(key) {
    if (openKey === key) { bar.close(false); return; }
    if (openBar && openBar !== bar) openBar.close(false);
    openBar = bar; openKey = key; query = '';
    draw();
    // With a mouse, typing searches at once; on a phone the keyboard would hide the list.
    if (matchMedia('(hover: hover)').matches) el.querySelector('.fb-search')?.focus({ preventScroll: true });
  }

  /** @type {BarCtx} */
  const ctx = {
    view: () => view,
    query: () => query,
    setQuery: (next) => { query = next; },
    openKey: () => openKey,
    change,
    open,
    closeDone: () => bar.close(true),
  };

  function draw() {
    // What the reader holds survives the redraw: the focus, the caret and the scroll.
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
    // A list that would leave the screen hangs from the right edge of its pill.
    const pop = el.querySelector('.fb-pop');
    if (pop && pop.getBoundingClientRect().right > innerWidth - 8) pop.classList.add('is-end');
    syncFilterPopDialog(popCtrl, el, openKey);
    const list = el.querySelector('.fb-list');
    if (list) list.scrollTop = scroll;
    restoreBarFocus(el, heldFocus);
  }

  return bar;
}
