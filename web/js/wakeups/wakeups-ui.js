/*
 * Odea v2 — the user's interface, wakeups-ui.js: the "New wake-up" panel of the thread
 * sheet (redesigned following the owner's choice: easily create a wake-up with sliders,
 * intuitive things, in 2-3 clicks, add a bit of text and done).
 *
 * Three modes by intent:
 *  1. "In…" (default): smooth notched slider (5 min → 1 week), 4 one-click chips and a
 *     "Repeat / <duration>" pill;
 *  2. "At / On": one-click day chips (Today, Tomorrow, coming days or discreet calendar) +
 *     15 min time slider and −15m / +15m steps;
 *  3. "Recurring": Working days (Mon–Fri), Every day or Mon..Sun grid + 15 min time slider,
 *     without a forced "5 times" end (active while the thread is open, with an unfoldable
 *     "Bound…" option).
 *
 * Logic without DOM: wakeups-pure.js (tests: tests/front). Native ES module. The panel's
 * sections share one context object (`PanelCtx`): each section reads and writes the state
 * through it, and the redraw and preview are reached through it at event time.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { api, clear, errorBox, h } from '../core/core.js';
import { t as tr } from '../i18n/i18n.js';
import { loadPresets } from '../composer/composer.js';
import {
  today, creationBodyOptionA, scheduleBodyOptionA, initialStateOptionA, TIMES_MAX,
  chosenDateLabel, presetOptions, stepCount, summaryOptionA, presetText,
} from './wakeups-pure.js';
import { clockIcon } from './wakeups-display.js';
import {
  icIn, icCalendar, icLoop, icPresets,
  buildInTab, buildDateTab, buildRecurringTab,
} from './wakeups-ui-sections.js';

/** @typedef {import('./wakeups-pure.js').PanelState} PanelState */
/** @typedef {import('./wakeups-pure.js').Preset} Preset */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */

const PREVIEW_WAITING_MS = 220;

/**
 * The state the panel's sections share.
 * @typedef {object} PanelCtx
 * @property {PanelState} state the scheduling being edited
 * @property {boolean} expandedBound the "Bound…" detail is open
 * @property {boolean} openOtherDate the calendar of "At / On" is open
 * @property {boolean} openPresets the presets list is open
 * @property {Preset[]} presets the user's presets, once read
 * @property {boolean} readPresets the presets were asked for
 * @property {HTMLElement} status the status line of the panel
 * @property {number|null} timer the pending preview
 * @property {number} rank the preview in progress (a late answer is dropped)
 * @property {() => void} syncUI redraws the panel from its state
 * @property {() => void} preview asks the server for the summary of the state
 */

/**
 * The tabs of the panel (the three modes) and the blocks they show.
 * @param {PanelCtx} ctx
 */
function tabsSection(ctx) {
  const TABS = /** @type {Array<[string, string, () => SVGSVGElement]>} */ ([
    ['in', 'rev.tab_in', icIn],
    ['date', 'rev.tab_at', icCalendar],
    ['recurring', 'rev.tab_recurring', icLoop],
  ]);
  const tabsBtn = TABS.map(([id, label, icFn]) => h('button', {
    class: 'rev-tab', type: 'button', dataset: { tab: id },
    'aria-pressed': String(id === 'in'),
    onclick: () => {
      ctx.state.tab = id;
      ctx.syncUI();
      ctx.preview();
    },
  }, icFn(), h('span', { text: tp(label) })));
  const tabsBar = h('div', { class: 'rev-tabs', role: 'group', 'aria-label': tp('rev.mode_aria') }, tabsBtn);

  const onTabChange = () => {
    ctx.syncUI();
    ctx.preview();
  };
  const inTab = buildInTab({
    getState: () => ctx.state,
    onChange: onTabChange,
    onPickTomorrow9: () => { ctx.openOtherDate = false; onTabChange(); },
  });
  const dateTab = buildDateTab({
    getState: () => ctx.state,
    onChange: onTabChange,
    isOpenOtherDate: () => ctx.openOtherDate,
    setOpenOtherDate: (v) => { ctx.openOtherDate = v; },
  });
  const recTab = buildRecurringTab({
    getState: () => ctx.state,
    onChange: onTabChange,
  });
  return {
    tabsBar,
    tabsBtn,
    inTab,
    dateTab,
    recTab,
    inBlock: inTab.block,
    dateBlock: dateTab.block,
    recurringBlock: recTab.block,
    otherDateInput: dateTab.otherDateInput,
    weekButtons: recTab.weekButtons,
  };
}

/**
 * The optional bound of a recurring wake-up: open-ended, a number of times, or a date.
 * @param {PanelCtx} ctx
 */
function boundSection(ctx) {
  const summaryBound = h('span', { class: 'rev-bound-txt' });
  const clampBtn = h('button', {
    class: 'rev-link-btn', type: 'button', text: tp('rev.bound'),
    onclick: () => {
      ctx.expandedBound = !ctx.expandedBound;
      if (ctx.expandedBound && ctx.state.boundMode === 'open') ctx.state.boundMode = 'occurrences';
      ctx.syncUI();
      ctx.preview();
    },
  });
  const modesBound = [
    ['open', 'rev.bound_none'],
    ['occurrences', 'rev.bound_after'],
    ['date', 'rev.bound_until'],
  ].map(([id, lbl]) => h('button', {
    class: 'chip rev-chip', type: 'button', text: tp(lbl), dataset: { bm: id },
    onclick: () => {
      ctx.state.boundMode = id;
      if (id === 'open') ctx.expandedBound = false;
      ctx.syncUI();
      ctx.preview();
    },
  }));
  const timesInput = h('input', {
    type: 'number', inputmode: 'numeric', min: '1', max: String(TIMES_MAX), step: '1',
    class: 'rev-nb-times', value: String(ctx.state.occurrences), 'aria-label': tp('rev.n_occurrences_aria'),
  });
  const timesBoundRow = h('div', { class: 'rev-stepper' },
    h('button', { class: 'chip rev-pas', type: 'button', text: '−', 'aria-label': tp('rev.one_less'),
      onclick: () => { ctx.state.occurrences = stepCount(timesInput.value, -1); ctx.syncUI(); ctx.preview(); } }),
    timesInput,
    h('button', { class: 'chip rev-pas', type: 'button', text: '+', 'aria-label': tp('rev.one_more'),
      onclick: () => { ctx.state.occurrences = stepCount(timesInput.value, 1); ctx.syncUI(); ctx.preview(); } }),
    h('span', { class: 'cmp-hint', text: tp('rev.times_word') }));
  const dateBoundInput = h('input', {
    type: 'date', class: 'rev-date-native', value: ctx.state.untilDate, 'aria-label': tp('rev.until_date_aria'),
  });
  const boundDetail = h('div', { class: 'rev-bound-detail', hidden: true },
    h('div', { class: 'rev-chips' }, modesBound),
    timesBoundRow,
    dateBoundInput);
  const boundBlock = h('div', { class: 'rev-bound', hidden: true },
    h('div', { class: 'rev-bound-head' }, summaryBound, clampBtn),
    boundDetail);

  timesInput.addEventListener('input', () => { ctx.state.occurrences = timesInput.value; ctx.preview(); });
  dateBoundInput.addEventListener('change', () => { ctx.state.untilDate = dateBoundInput.value; ctx.syncUI(); ctx.preview(); });
  return { boundBlock, boundDetail, modesBound, timesInput, timesBoundRow, dateBoundInput, summaryBound, clampBtn };
}

/**
 * The free text of the wake-up, and the presets it can be filled from (read on first open).
 * @param {PanelCtx} ctx
 */
function textSection(ctx) {
  const btnPresets = h('button', {
    class: 'rev-preset-pill', type: 'button', 'aria-expanded': 'false',
    title: tp('rev.preset_tip'),
  }, icPresets(), h('span', { text: 'Presets ▾' }));
  const presetsList = h('div', { class: 'rev-presets-list', hidden: true });
  const free = h('textarea', {
    class: 'rev-textarea', rows: '2',
    placeholder: tp('rev.text_ph'),
    'aria-label': tp('rev.text_aria'),
  });
  const textBlock = h('div', { class: 'rev-txt-wrap' },
    h('div', { class: 'rev-txt-top' },
      h('label', { text: tp('rev.text_label') }),
      btnPresets),
    presetsList,
    free);

  const drawPresets = () => {
    clear(presetsList);
    const opts = presetOptions(ctx.presets);
    if (!opts.length) {
      presetsList.appendChild(h('div', { class: 'faint rev-presets-empty',
        text: tp('rev.no_preset') }));
      return;
    }
    for (const o of opts) {
      presetsList.appendChild(h('button', {
        class: 'chip rev-chip cyan', type: 'button', text: o.label,
        onclick: () => {
          free.value = presetText(ctx.presets, o.value);
          ctx.openPresets = false;
          presetsList.hidden = true;
          btnPresets.setAttribute('aria-expanded', 'false');
          free.focus();
        },
      }));
    }
  };
  btnPresets.addEventListener('click', () => {
    ctx.openPresets = !ctx.openPresets;
    presetsList.hidden = !ctx.openPresets;
    btnPresets.setAttribute('aria-expanded', String(ctx.openPresets));
    if (ctx.openPresets && !ctx.readPresets) {
      ctx.readPresets = true;
      clear(presetsList).appendChild(h('span', { class: 'faint rev-presets-empty', text: tp('common.loading') }));
      loadPresets().then((/** @type {Preset[]} */ items) => {
        ctx.presets = items;
        drawPresets();
      }, (/** @type {Error} */ e) => {
        ctx.readPresets = false;
        ctx.openPresets = false;
        presetsList.hidden = true;
        clear(ctx.status).appendChild(errorBox(e));
      });
    } else if (ctx.openPresets) {
      drawPresets();
    }
  });
  return { textBlock, free, btnPresets, presetsList };
}

/**
 * The live summary of the state, asked to the server after a short wait; a late answer is
 * dropped.
 * @param {PanelCtx} ctx
 * @param {HTMLElement} summary
 * @param {{id: number|string}} t the thread
 * @returns {() => void}
 */
function previewOf(ctx, summary, t) {
  return () => {
    clearTimeout(ctx.timer ?? undefined);
    const me = ++ctx.rank;
    const r = scheduleBodyOptionA(ctx.state, new Date());
    if (r.error) {
      summary.className = 'rev-live attente';
      summary.textContent = r.error;
      return;
    }
    summary.className = 'rev-live attente';
    summary.textContent = '…';
    ctx.timer = setTimeout(async () => {
      try {
        // The path holds the thread id, so api() has no route key for it: the answer type is named here.
        const rep = await /** @type {Promise<Reply<'POST /api/v3/ui/threads/{thread_id}/wakeups/preview'>>} */ (
          api('POST', `/api/v3/ui/threads/${t.id}/wakeups/preview`, r.payload));
        if (me !== ctx.rank) return;
        summary.className = 'rev-live';
        summary.replaceChildren(
          h('b', { class: 'rev-pret', text: tp('rev.ready') }),
          document.createTextNode(` · ${summaryOptionA(rep, ctx.state)}`),
        );
      } catch (e) {
        if (me !== ctx.rank) return;
        summary.className = 'rev-live attente';
        summary.textContent = (e && e.body && e.body.why) || (e && e.message) || 'Programmation illisible.';
      }
    }, PREVIEW_WAITING_MS);
  };
}

/**
 * The redraw of the panel from its state: the active tab, the bound, the mode fields.
 * @param {PanelCtx} ctx
 * @param {{tabs: ReturnType<typeof tabsSection>, bound: ReturnType<typeof boundSection>, otherDateInput: HTMLInputElement}} parts
 * @returns {() => void}
 */
function syncOf(ctx, { tabs, bound, otherDateInput }) {
  return () => {
    const now = new Date();
    const todayKey = today(now);
    for (const d of [otherDateInput, bound.dateBoundInput]) d.min = todayKey;

    tabs.tabsBtn.forEach((b) => {
      const on = b.dataset.tab === ctx.state.tab;
      b.classList.toggle('on', on);
      b.setAttribute('aria-pressed', String(on));
    });
    tabs.inBlock.hidden = ctx.state.tab !== 'in';
    tabs.dateBlock.hidden = ctx.state.tab !== 'date';
    tabs.recurringBlock.hidden = ctx.state.tab !== 'recurring';

    tabs.inTab.sync(now, ctx.state);
    tabs.dateTab.sync(now, ctx.state);
    tabs.recTab.sync(ctx.state);

    // Bound (visible on every recurring wake-up)
    const isRecurring = ctx.state.tab === 'recurring' || (ctx.state.tab === 'in' && ctx.state.repeat);
    bound.boundBlock.hidden = !isRecurring;
    if (isRecurring) {
      if (ctx.state.boundMode === 'open' && !ctx.expandedBound) {
        bound.summaryBound.textContent = tp('rev.active_while_open');
        bound.clampBtn.textContent = tp('rev.bound');
        bound.boundDetail.hidden = true;
      } else {
        bound.summaryBound.textContent = ctx.state.boundMode === 'occurrences'
          ? tp('rev.bounded_to', { n: ctx.state.occurrences, occurrences: tn('rev.n_occurrences', Number(ctx.state.occurrences)) })
          : ctx.state.boundMode === 'date' ? tp('rev.until_x', { quand: chosenDateLabel(ctx.state.untilDate, now) })
            : tp('rev.active_while_open');
        bound.clampBtn.textContent = bound.boundDetail.hidden && !ctx.expandedBound ? tp('rev.edit') : tp('rev.collapse');
        bound.boundDetail.hidden = !ctx.expandedBound;
        bound.modesBound.forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.bm === ctx.state.boundMode)));
        bound.timesInput.value = String(ctx.state.occurrences);
        bound.dateBoundInput.value = ctx.state.untilDate ?? '';
        bound.timesBoundRow.hidden = ctx.state.boundMode !== 'occurrences';
        bound.dateBoundInput.hidden = ctx.state.boundMode !== 'date';
      }
    }
  };
}

/**
 * The keys of the panel: Escape closes it (or the presets first), Enter sends from a field.
 * @param {{ctx: PanelCtx, text: ReturnType<typeof textSection>, show: (on: boolean) => void, putDown: HTMLElement}} parts
 * @returns {(ev: KeyboardEvent) => void}
 */
function keydownOf({ ctx, text, show, putDown }) {
  return (ev) => {
    if (ev.key === 'Escape') {
      ev.stopPropagation();
      if (ctx.openPresets) {
        ctx.openPresets = false;
        text.presetsList.hidden = true;
        text.btnPresets.setAttribute('aria-expanded', 'false');
        return;
      }
      show(false);
      return;
    }
    if (ev.key === 'Enter' && /** @type {HTMLElement} */ (ev.target).tagName === 'INPUT') {
      ev.preventDefault();
      putDown.click();
    }
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey) && ev.target === text.free) {
      ev.preventDefault();
      putDown.click();
    }
  };
}

/**
 * The "Schedule" action: checks the state, then creates the wake-up on the thread.
 * @param {{ctx: PanelCtx, text: ReturnType<typeof textSection>, tabs: ReturnType<typeof tabsSection>, bound: ReturnType<typeof boundSection>, show: (on: boolean) => void, putDown: HTMLButtonElement}} parts
 * @param {{id: number|string}} t
 * @returns {() => Promise<void>}
 */
function submitOf({ ctx, text, tabs, bound, show, putDown }, t) {
  return async () => {
    const r = creationBodyOptionA(text.free.value, ctx.state, new Date());
    if (r.error) {
      clear(ctx.status).appendChild(h('div', { class: 'error-line', role: 'alert', text: r.error }));
      if (r.field === 'text') text.free.focus();
      else if (r.field === 'occurrences') bound.timesInput.focus();
      else if (r.field === 'until') bound.dateBoundInput.focus();
      else if (r.field === 'days') tabs.weekButtons[0].focus();
      return;
    }
    putDown.disabled = true;
    clear(ctx.status);
    try {
      // The path holds the thread id, so api() has no route key for it: the answer type is named here.
      await /** @type {Promise<Reply<'POST /api/v3/ui/threads/{thread_id}/wakeups'>>} */ (
        api('POST', `/api/v3/ui/threads/${t.id}/wakeups`, r.payload));
      text.free.value = '';
      show(false);
    } catch (e) {
      if (e.status !== 401) clear(ctx.status).appendChild(errorBox(e));
    }
    putDown.disabled = false;
  };
}

/**
 * The panel to create a wake-up of thread `t`: `{ button, headButton, panel, show }`.
 * @param {{id: number|string}} t
 */
export function formWakeup(t) {
  /** @type {PanelCtx} */
  const ctx = {
    state: initialStateOptionA(new Date()),
    expandedBound: false,
    openOtherDate: false,
    openPresets: false,
    presets: [],
    readPresets: false,
    status: h('div', { class: 'cmp-stat', role: 'status' }),
    timer: null,
    rank: 0,
    syncUI: () => {},
    preview: () => {},
  };
  const summary = h('div', { class: 'rev-live', 'aria-live': 'polite' });
  const cancel = h('button', { class: 'btn small', type: 'button', text: tp('common.cancel') });
  const putDown = h('button', { class: 'btn small primary rev-submit', type: 'button', text: tp('rev.schedule') });

  // -- Panel header
  const closeX = h('button', { class: 'rev-close', type: 'button', text: '×',
    'aria-label': tp('rev.close_panel_aria'), title: tp('cp.close_esc') });
  const header = h('div', { class: 'rev-top' },
    clockIcon(),
    h('span', { class: 'rev-top-t', text: tp('rev.new') }),
    h('span', { class: 'sub', text: 'Paris' }),
    closeX);

  const tabs = tabsSection(ctx);
  const bound = boundSection(ctx);
  const text = textSection(ctx);
  ctx.preview = previewOf(ctx, summary, t);
  ctx.syncUI = syncOf(ctx, { tabs, bound, otherDateInput: tabs.otherDateInput });

  const panel = h('div', { class: 'close-panel card confirm wakeup-panel', hidden: true },
    header,
    tabs.tabsBar,
    tabs.inBlock,
    tabs.dateBlock,
    tabs.recurringBlock,
    bound.boundBlock,
    text.textBlock,
    h('div', { class: 'rev-act' }, summary, h('div', { class: 'rev-act-btns' }, cancel, putDown)),
    ctx.status);

  const putBack = () => {
    ctx.state = initialStateOptionA(new Date());
    ctx.expandedBound = false;
    ctx.openOtherDate = false;
    ctx.openPresets = false;
    text.presetsList.hidden = true;
    text.btnPresets.setAttribute('aria-expanded', 'false');
    ctx.syncUI();
    // once closed, each input finds its own reference again so that `busy(viewEl)` lets the
    // thread heartbeat resume.
    for (const d of panel.querySelectorAll('input')) d.defaultValue = d.value;
  };

  const button = h('button', {
    class: 'chip poser wakeup-new', type: 'button',
    'aria-label': tp('rev.schedule_aria'),
    title: tp('rev.schedule_tip'),
  }, h('span', { text: tr('threads.schedule') }), h('span', { class: 'wakeup-new-suite', text: '' }));

  const headButton = h('button', {
    class: 'chip poser wakeup-head-btn', type: 'button',
    'aria-label': tr('threads.schedule'),
    title: tr('threads.schedule'),
    text: tr('threads.schedule'),
  });

  const show = (/** @type {boolean} */ on) => {
    panel.hidden = !on;
    button.hidden = on;
    button.setAttribute('aria-expanded', String(on));
    headButton.setAttribute('aria-expanded', String(on));
    if (on) {
      putBack();
      ctx.preview();
      text.free.focus();
    } else {
      clear(ctx.status);
      putBack();
    }
  };

  button.addEventListener('click', () => show(panel.hidden));
  closeX.addEventListener('click', () => show(false));
  cancel.addEventListener('click', () => show(false));

  panel.addEventListener('keydown', keydownOf({ ctx, text, show, putDown }));
  putDown.addEventListener('click', submitOf({ ctx, text, tabs, bound, show, putDown }, t));

  putBack();
  return { button, headButton, panel, show };
}
