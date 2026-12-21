// @ts-check
/*
 * Odea v2 — usage-explore-rhythm.js:
 * Renders the Rhythm chart (Point 6: active-intervals median line, empty bars kept
 * visible, click/drag & mobile touch slice selection) and the Compare panel (Point 7).
 * Native ES module, no build tool; zero innerHTML.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageCompare} Apiv3UsageCompare */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow} Apiv3UsageCompareRow */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageGroupBy} Apiv3UsageGroupBy */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric} Apiv3UsageMetric */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageRhythm} Apiv3UsageRhythm */
/** @typedef {import('./usage-explore-pure.js').ExploreFilterState} ExploreFilterState */
/** @typedef {import('./usage-explore-chart-pure.js').RhythmBarModel} RhythmBarModel */
/** @typedef {import('./usage-explore-chart-pure.js').RhythmViewModel} RhythmViewModel */

import { formatInteger, formatPercent } from '../core/formats-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { h } from '../core/core.js';
import {
  EXPLORE_GROUP_BYS,
  EXPLORE_LEVELS,
  MEASURE_META,
  compareRowDisplayLabel,
  formatMeasureDisplay,
  formatMetricScalar,
  formatSliceSpan,
  formatStepDuration,
  groupByLabel,
  measureFieldValue,
} from './usage-explore-pure.js';
import {
  buildRhythmLegend,
  buildRhythmViewModel,
  formatRhythmBarTime,
  pointerRatioToBarIndex,
  resolveDragSliceBounds,
  sliceRangeFromBars,
} from './usage-explore-chart-pure.js';

/** @param {RhythmBarModel} bar @param {Apiv3UsageMetric} metric @returns {HTMLElement} */
function buildBarElement(bar, metric) {
  const disp = formatMeasureDisplay(bar.value, bar.partial, metric);
  const when = formatRhythmBarTime(bar.start, bar.end);
  const aria = tp('usage_explore.rhythm_bar_aria', {
    when,
    val: bar.empty && !bar.unknown ? tr('usage_explore.rhythm_empty_bar') : disp.text,
  });

  const colChildren = [];
  if (bar.segments.length > 0) {
    colChildren.push(
      h('span', { class: 'ue-bar-stack' },
        bar.segments.map((seg) => h('i', {
          class: `ue-bar-seg ue-cs-${seg.slot}`,
          style: `height:${Math.max(1.5, seg.heightPct).toFixed(2)}%`,
        }))),
    );
  } else if (bar.heightPct > 0) {
    colChildren.push(h('i', {
      class: 'ue-bar-fill ue-cs-1',
      style: `height:${Math.max(1.5, bar.heightPct).toFixed(2)}%`,
    }));
  }

  return h('button', {
    type: 'button',
    class: `ue-bar${bar.empty ? ' is-empty' : ''}${bar.unknown ? ' is-unknown' : ''}${bar.selected ? ' is-selected' : ''}`,
    dataset: { barIdx: String(bar.index) },
    'aria-label': aria,
    'aria-pressed': bar.selected ? 'true' : 'false',
  }, colChildren);
}

/** @param {RhythmBarModel} bar @param {Apiv3UsageMetric} metric @returns {HTMLElement} */
function buildBarTooltip(bar, metric) {
  const disp = formatMeasureDisplay(bar.value, bar.partial, metric);
  const when = formatRhythmBarTime(bar.start, bar.end);
  return h('div', { class: 'ue-tip-inner' },
    h('span', { class: 'ue-tip-time', text: when }),
    h('strong', {
      class: disp.unknown ? 'ue-tip-val is-unknown' : 'ue-tip-val',
      text: bar.value === 0 ? tr('usage_explore.rhythm_empty_bar') : disp.text,
    }));
}

/**
 * Wires pointer (mouse + touch) click/drag and keyboard slice selection on the chart plot.
 * @param {HTMLElement} trackEl
 * @param {HTMLElement[]} barEls
 * @param {RhythmViewModel} vm
 * @param {Apiv3UsageMetric} metric
 * @param {HTMLElement} tipEl
 * @param {(sliceFrom: string, sliceTo: string) => void} onSelectSlice
 * @param {() => void} onClearSlice
 */
function wireRhythmInteractions(trackEl, barEls, vm, metric, tipEl, onSelectSlice, onClearSlice) {
  /** @type {number | null} */
  let anchorIdx = null;
  /** @type {number | null} */
  let currentIdx = null;
  /** @type {number | null} */
  let activePointerId = null;

  /** @param {number} idx */
  const showTip = (idx) => {
    const bar = vm.bars[idx];
    if (!bar) return;
    tipEl.replaceChildren(buildBarTooltip(bar, metric));
    tipEl.hidden = false;
    const pct = ((idx + 0.5) / Math.max(1, vm.bars.length)) * 100;
    tipEl.style.left = `${pct}%`;
    tipEl.classList.toggle('is-right', pct > 65);
  };

  /** @param {number | null} a @param {number | null} b */
  const paintDrag = (a, b) => {
    const bounds = a != null && b != null ? resolveDragSliceBounds(a, b, vm.bars.length) : null;
    for (let i = 0; i < barEls.length; i += 1) {
      const inDrag = Boolean(bounds && i >= bounds.startBar && i <= bounds.endBar);
      barEls[i].classList.toggle('is-drag-preview', inDrag);
    }
  };

  /** @param {PointerEvent} ev @returns {number} */
  const idxFromEvent = (ev) => {
    const rect = trackEl.getBoundingClientRect();
    return pointerRatioToBarIndex(ev.clientX, rect.left, rect.width, vm.bars.length);
  };

  trackEl.addEventListener('pointerdown', (ev) => {
    if (ev.button !== 0 && ev.pointerType === 'mouse') return;
    if (!vm.bars.length) return;
    activePointerId = ev.pointerId;
    anchorIdx = idxFromEvent(ev);
    currentIdx = anchorIdx;
    paintDrag(anchorIdx, currentIdx);
    showTip(currentIdx);
    try { trackEl.setPointerCapture(ev.pointerId); } catch (e) { /* test env */ }
  });

  trackEl.addEventListener('pointermove', (ev) => {
    if (!vm.bars.length) return;
    const idx = idxFromEvent(ev);
    showTip(idx);
    if (activePointerId !== null && ev.pointerId === activePointerId && anchorIdx !== null) {
      currentIdx = idx;
      paintDrag(anchorIdx, currentIdx);
    }
  });

  /** @param {PointerEvent} ev */
  const finishDrag = (ev) => {
    if (activePointerId === null || ev.pointerId !== activePointerId) return;
    const start = anchorIdx;
    const end = currentIdx != null ? currentIdx : start;
    activePointerId = null;
    anchorIdx = null;
    currentIdx = null;
    paintDrag(null, null);
    if (start == null || end == null) return;
    const range = sliceRangeFromBars(vm.bars, start, end);
    if (!range) return;
    if (
      vm.slice &&
      range.startBar === range.endBar &&
      vm.slice.startBar === range.startBar &&
      vm.slice.endBar === range.endBar
    ) {
      onClearSlice();
      return;
    }
    onSelectSlice(range.sliceFrom, range.sliceTo);
  };

  trackEl.addEventListener('pointerup', finishDrag);
  trackEl.addEventListener('pointercancel', () => {
    activePointerId = null;
    anchorIdx = null;
    currentIdx = null;
    paintDrag(null, null);
  });
  trackEl.addEventListener('pointerleave', () => { tipEl.hidden = true; });
  trackEl.addEventListener('keydown', (ev) => {
    if (ev.key === 'Escape' && vm.slice) { ev.preventDefault(); onClearSlice(); return; }
    if (ev.key === 'Enter' || ev.key === ' ') {
      const focused = barEls.findIndex((el) => el === document.activeElement);
      if (focused >= 0) {
        ev.preventDefault();
        const range = sliceRangeFromBars(vm.bars, focused, focused);
        if (!range) return;
        if (vm.slice && vm.slice.startBar === range.startBar && vm.slice.endBar === range.endBar) {
          onClearSlice();
        } else {
          onSelectSlice(range.sliceFrom, range.sliceTo);
        }
      }
      return;
    }
    const step = ev.key === 'ArrowLeft' ? -1 : (ev.key === 'ArrowRight' ? 1 : 0);
    if (!step) return;
    const focused = barEls.findIndex((el) => el === document.activeElement);
    const next = focused < 0 ? 0 : Math.max(0, Math.min(barEls.length - 1, focused + step));
    if (barEls[next]) { ev.preventDefault(); barEls[next].focus(); showTip(next); }
  });
}

/**
 * Renders the Rhythm chart panel (Point 6).
 * @param {object} opts
 * @param {Apiv3UsageRhythm | null | undefined} opts.rhythm
 * @param {Apiv3UsageCompare | null | undefined} opts.compare
 * @param {Apiv3UsageMetric} opts.metric
 * @param {(sliceFrom: string, sliceTo: string) => void} opts.onSelectSlice
 * @param {() => void} opts.onClearSlice
 * @returns {HTMLElement}
 */
export function renderRhythmPanel({ rhythm, compare, metric, onSelectSlice, onClearSlice }) {
  const vm = buildRhythmViewModel(rhythm, compare, metric);
  const meta = MEASURE_META[metric];
  const legend = buildRhythmLegend(compare, vm.slots);
  /** @param {number} v @returns {string} */
  const fmtAxis = (v) => formatMetricScalar(v, metric);

  const sliceSpan = vm.slice ? formatSliceSpan(vm.slice.from, vm.slice.to) : null;
  const sliceBanner = sliceSpan ? h('div', { class: 'ue-slice-banner' },
    h('span', { text: tp('usage_explore.rhythm_slice_active', sliceSpan) }),
    h('button', {
      type: 'button',
      class: 'ue-slice-clear-btn',
      onclick: onClearSlice,
      text: tr('usage_explore.slice_clear'),
    })) : null;

  if (!vm.bars.length) {
    return h('section', { class: 'panel ue-rhythm', dataset: { ueSection: 'rhythm' } },
      h('div', { class: 'ue-sec-head' },
        h('h2', { text: tr('usage_explore.rhythm_title') }),
        h('span', { class: 'ue-sub', title: tr(meta.tipKey), text: tr(meta.labelKey) })),
      h('p', { class: 'ue-empty', text: tr('usage_explore.empty_data') }));
  }

  const tipEl = h('div', { class: 'ue-chart-tip', hidden: true });
  const barEls = vm.bars.map((b) => buildBarElement(b, metric));
  const trackEl = h('div', {
    class: 'ue-bars-track',
    role: 'group',
    'aria-label': tr('usage_explore.rhythm_title'),
  }, barEls);

  wireRhythmInteractions(trackEl, barEls, vm, metric, tipEl, onSelectSlice, onClearSlice);

  const medianNode = vm.medianPct != null && vm.medianValue != null ? h('div', {
    class: 'ue-median-line',
    style: `bottom:${vm.medianPct.toFixed(2)}%`,
  }, h('span', {
    class: 'ue-median-label',
    text: tp('usage_explore.rhythm_median_value', {
      val: formatMetricScalar(vm.medianValue, metric),
      step: formatStepDuration(vm.stepS),
    }),
  })) : null;

  return h('section', { class: 'panel ue-rhythm', dataset: { ueSection: 'rhythm' } },
    h('div', { class: 'ue-sec-head' },
      h('div', { class: 'ue-sec-title' },
        h('h2', { text: tr('usage_explore.rhythm_title') }),
        h('span', { class: 'ue-sub', title: tr(meta.tipKey), text: tr(meta.labelKey) }),
        h('span', { class: 'ue-hint', text: tr('usage_explore.rhythm_hint') })),
      legend.length ? h('div', { class: 'ue-legend' },
        legend.map((it) => h('span', { class: 'ue-leg-item' },
          h('i', { class: `ue-leg-dot ue-cs-${it.slot}` }),
          h('span', { text: it.label })))) : null),
    sliceBanner,
    h('div', { class: 'ue-chart-wrap' },
      h('div', { class: 'ue-y-axis', 'aria-hidden': 'true' },
        h('span', { text: fmtAxis(vm.axisTop) }),
        h('span', { text: fmtAxis(vm.axisTop / 2) }),
        h('span', { text: '0' })),
      h('div', { class: 'ue-plot' },
        h('div', { class: 'ue-grid', 'aria-hidden': 'true' }, h('i'), h('i'), h('i')),
        medianNode,
        trackEl,
        tipEl),
      h('div', { class: 'ue-x-axis', 'aria-hidden': 'true' },
        vm.ticks.map((tk) => h('span', {
          style: `left:${(tk.at * 100).toFixed(2)}%`,
          class: tk.at < 0.05 ? 'is-start' : (tk.at > 0.95 ? 'is-end' : null),
          text: tk.label,
        })))));
}

/** @param {Apiv3UsageCompareRow} row @param {Apiv3UsageGroupBy} groupBy @param {ExploreFilterState} filter @returns {boolean} */
function isCompareRowFiltered(row, groupBy, filter) {
  if (groupBy === 'billing_tier') return filter.billingTier === row.key;
  if (groupBy === 'level') return filter.level === row.key;
  if (groupBy === 'tool') return filter.tool === row.key;
  if (groupBy === 'project') return filter.project === row.key;
  if (groupBy === 'account') return row.tool_account_id != null && filter.toolAccountId === row.tool_account_id;
  return false;
}

/** @param {Apiv3UsageCompareRow} row @param {Apiv3UsageGroupBy} groupBy @returns {boolean} */
function canFilterCompareRow(row, groupBy) {
  if (row.key === 'unknown' || row.key === 'unassigned' || row.key === '?' || row.key === 'none') return false;
  if (groupBy === 'billing_tier') return row.key === 'paid' || row.key === 'free' || row.key === 'local';
  if (groupBy === 'level') return EXPLORE_LEVELS.includes(/** @type {import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel} */ (row.key));
  if (groupBy === 'tool' || groupBy === 'project') return true;
  if (groupBy === 'account') return row.tool_account_id != null && row.tool_account_id > 0;
  return false;
}

/**
 * Updates Compare `group_by` pill highlights and subtitle in place for immediate feedback
 * before the server responds (zero full list redraw).
 * @param {HTMLElement | null} host
 * @param {Apiv3UsageGroupBy} selectedGroup
 */
export function syncCompareGroupByPills(host, selectedGroup) {
  if (!host || typeof host.querySelectorAll !== 'function') return;
  const subEl = host.querySelector('[data-ue-compare-group-label]');
  if (subEl) subEl.textContent = groupByLabel(selectedGroup);
  for (const btn of host.querySelectorAll('[data-ue-group-by]')) {
    const htmlBtn = /** @type {HTMLElement} */ (btn);
    const key = (htmlBtn.dataset && htmlBtn.dataset.ueGroupBy) || btn.getAttribute('data-ue-group-by');
    const on = key === selectedGroup;
    btn.classList.toggle('is-on', on);
    btn.setAttribute('aria-pressed', on ? 'true' : 'false');
  }
}

/**
 * Renders the Compare breakdown panel (Point 7).
 * Highlights the active `group_by` pill from `filter.groupBy` immediately while binding
 * row display & filtering to the loaded `compare.group_by`.
 * @param {object} opts
 * @param {Apiv3UsageCompare | null | undefined} opts.compare
 * @param {ExploreFilterState} opts.filter
 * @param {Map<string, number>} opts.slots
 * @param {(groupBy: Apiv3UsageGroupBy) => void} opts.onGroupBy
 * @param {(row: Apiv3UsageCompareRow, groupBy: Apiv3UsageGroupBy) => void} opts.onToggleCompareRow
 * @returns {HTMLElement}
 */
export function renderComparePanel({ compare, filter, slots, onGroupBy, onToggleCompareRow }) {
  const selectedGroup = filter.groupBy;
  const dataGroup = (compare && compare.group_by) || filter.groupBy;
  const rows = (compare && Array.isArray(compare.rows)) ? compare.rows : [];
  const metric = filter.metric;
  const totalDisp = compare
    ? formatMeasureDisplay(measureFieldValue(compare.total, metric).value, measureFieldValue(compare.total, metric).partial, metric)
    : formatMeasureDisplay(null, false, metric);

  const primaryGroups = /** @type {readonly Apiv3UsageGroupBy[]} */ (['level', 'billing_tier', 'tool', 'account', 'model', 'project', 'thread']);

  return h('section', { class: 'panel ue-compare', dataset: { ueSection: 'compare' } },
    h('div', { class: 'ue-sec-head' },
      h('div', { class: 'ue-sec-title' },
        h('h2', { text: tr('usage_explore.compare_title') }),
        h('span', { class: 'ue-sub', dataset: { ueCompareGroupLabel: '1' }, text: groupByLabel(selectedGroup) })),
      h('div', { class: 'ue-group-pills', role: 'group', 'aria-label': tr('usage_explore.group_by_label') },
        primaryGroups.filter((g) => EXPLORE_GROUP_BYS.includes(g)).map((g) => h('button', {
          type: 'button',
          class: `ue-chip${selectedGroup === g ? ' is-on' : ''}`,
          dataset: { ueGroupBy: g },
          'aria-pressed': selectedGroup === g ? 'true' : 'false',
          onclick: () => onGroupBy(g),
          text: groupByLabel(g),
        })))),
    rows.length === 0 ? h('p', { class: 'ue-empty', text: tr('usage_explore.empty_data') }) : h('div', { class: 'ue-cmp-list' },
      h('div', { class: 'ue-cmp-head-row', role: 'row' },
        h('span', { text: tr('usage_explore.compare_col_group') }),
        h('span', { class: 'ta-r', text: tr('usage_explore.compare_col_sessions') }),
        h('span', { class: 'ta-r', text: tr('usage_explore.compare_col_measure') }),
        h('span', { class: 'ta-r', text: tr('usage_explore.compare_col_share') })),
      rows.map((r) => {
        const lbl = compareRowDisplayLabel(r, dataGroup);
        const f = measureFieldValue(r.measures, metric);
        const disp = formatMeasureDisplay(f.value, f.partial, metric);
        const slot = slots.get(r.key) ?? 0;
        const shareTxt = r.share_pct != null ? formatPercent(r.share_pct, 1) : '—';
        const shareWidth = r.share_pct != null ? Math.max(2, Math.min(100, r.share_pct)) : 0;
        const clickable = canFilterCompareRow(r, dataGroup);
        const active = isCompareRowFiltered(r, dataGroup, filter);

        const labelNode = clickable ? h('button', {
          type: 'button',
          class: `ue-cmp-btn${active ? ' is-on' : ''}`,
          title: tp('usage_explore.compare_filter_tip', { label: lbl }),
          'aria-pressed': active ? 'true' : 'false',
          onclick: () => onToggleCompareRow(r, dataGroup),
        }, h('i', { class: `ue-leg-dot ue-cs-${slot}` }), h('span', { text: lbl })) : h('span', { class: 'ue-cmp-lbl' },
          h('i', { class: `ue-leg-dot ue-cs-${slot}` }), h('span', { text: lbl }));

        return h('div', { class: `ue-cmp-row${active ? ' is-on' : ''}`, role: 'row' },
          labelNode,
          h('span', { class: 'ue-num ta-r', text: formatInteger(r.sessions) }),
          h('span', { class: `ue-num ta-r${disp.unknown ? ' is-unknown' : ''}`, text: disp.text }),
          h('div', { class: 'ue-share-cell' },
            h('span', { class: 'ue-share-bar' }, shareWidth > 0 ? h('i', { class: `ue-cs-${slot}`, style: `width:${shareWidth}%` }) : null),
            h('span', { class: 'ue-num ta-r', text: shareTxt })));
      }),
      compare ? h('div', { class: 'ue-cmp-total', role: 'row' },
        h('span', { text: tr('usage_explore.compare_total') }),
        h('span', { class: 'ue-num ta-r', text: formatInteger(compare.sessions) }),
        h('span', { class: `ue-num ta-r${totalDisp.unknown ? ' is-unknown' : ''}`, text: totalDisp.text }),
        h('span', { class: 'ue-num ta-r', text: '' })) : null));
}
