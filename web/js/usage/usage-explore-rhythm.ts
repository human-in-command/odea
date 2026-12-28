
export type Apiv3UsageCompare = import('../../../tests/front/types/api.generated.js').Apiv3UsageCompare;
export type Apiv3UsageCompareRow = import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow;
export type Apiv3UsageGroupBy = import('../../../tests/front/types/api.generated.js').Apiv3UsageGroupBy;
export type Apiv3UsageMetric = import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric;
export type Apiv3UsageRhythm = import('../../../tests/front/types/api.generated.js').Apiv3UsageRhythm;
export type ExploreFilterState = import('./usage-explore-pure.ts').ExploreFilterState;
export type RhythmBarModel = import('./usage-explore-chart-pure.ts').RhythmBarModel;
export type RhythmViewModel = import('./usage-explore-chart-pure.ts').RhythmViewModel;

import { formatInteger, formatPercent } from '../core/formats-pure.ts';
import { tp } from '../i18n/i18n-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { h } from '../core/core.ts';
import {
  EXPLORE_GROUP_BYS,
  MEASURE_META,
  compareRowDisplayLabel,
  formatMeasureDisplay,
  formatMetricScalar,
  formatSliceSpan,
  formatStepDuration,
  canFilterCompareRow,
  groupByLabel,
  isCompareRowFiltered,
  measureFieldValue,
} from './usage-explore-pure.ts';
import {
  buildRhythmLegend,
  buildRhythmViewModel,
  formatRhythmBarTime,
  pointerRatioToBarIndex,
  resolveDragSliceBounds,
  sliceRangeFromBars,
} from './usage-explore-chart-pure.ts';

function buildBarElement(bar: RhythmBarModel, metric: Apiv3UsageMetric): HTMLElement {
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

function buildBarTooltip(bar: RhythmBarModel, metric: Apiv3UsageMetric): HTMLElement {
  const disp = formatMeasureDisplay(bar.value, bar.partial, metric);
  const when = formatRhythmBarTime(bar.start, bar.end);
  return h('div', { class: 'ue-tip-inner' },
    h('span', { class: 'ue-tip-time', text: when }),
    h('strong', {
      class: disp.unknown ? 'ue-tip-val is-unknown' : 'ue-tip-val',
      text: bar.value === 0 ? tr('usage_explore.rhythm_empty_bar') : disp.text,
    }));
}

function wireRhythmInteractions(trackEl: HTMLElement, barEls: HTMLElement[], vm: RhythmViewModel, metric: Apiv3UsageMetric, tipEl: HTMLElement, onSelectSlice: (sliceFrom: string, sliceTo: string) => void, onClearSlice: () => void) {
  let anchorIdx: number | null = null;
  let currentIdx: number | null = null;
  let activePointerId: number | null = null;

  const showTip = (idx: number) => {
    const bar = vm.bars[idx];
    if (!bar) return;
    tipEl.replaceChildren(buildBarTooltip(bar, metric));
    tipEl.hidden = false;
    const pct = ((idx + 0.5) / Math.max(1, vm.bars.length)) * 100;
    tipEl.style.left = `${pct}%`;
    tipEl.classList.toggle('is-right', pct > 65);
  };

  const paintDrag = (a: number | null, b: number | null) => {
    const bounds = a != null && b != null ? resolveDragSliceBounds(a, b, vm.bars.length) : null;
    for (let i = 0; i < barEls.length; i += 1) {
      const inDrag = Boolean(bounds && i >= bounds.startBar && i <= bounds.endBar);
      barEls[i].classList.toggle('is-drag-preview', inDrag);
    }
  };

  const idxFromEvent = (ev: PointerEvent): number => {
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

  const finishDrag = (ev: PointerEvent) => {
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

export function renderRhythmPanel({ rhythm, compare, metric, onSelectSlice, onClearSlice }: {
  rhythm: Apiv3UsageRhythm | null | undefined;
  compare: Apiv3UsageCompare | null | undefined;
  metric: Apiv3UsageMetric;
  onSelectSlice: (sliceFrom: string, sliceTo: string) => void;
  onClearSlice: () => void;
}): HTMLElement {
  const vm = buildRhythmViewModel(rhythm, compare, metric);
  const meta = MEASURE_META[metric];
  const legend = buildRhythmLegend(compare, vm.slots);
  const fmtAxis = (v: number): string => formatMetricScalar(v, metric);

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

/** In-place highlight avoids full redraw while the server request is in flight. */
export function syncCompareGroupByPills(host: HTMLElement | null, selectedGroup: Apiv3UsageGroupBy) {
  if (!host || typeof host.querySelectorAll !== 'function') return;
  const subEl = host.querySelector('[data-ue-compare-group-label]');
  if (subEl) subEl.textContent = groupByLabel(selectedGroup);
  for (const btn of host.querySelectorAll('[data-ue-group-by]')) {
    const htmlBtn = (btn as HTMLElement);
    const key = (htmlBtn.dataset && htmlBtn.dataset.ueGroupBy) || btn.getAttribute('data-ue-group-by');
    const on = key === selectedGroup;
    btn.classList.toggle('is-on', on);
    btn.setAttribute('aria-pressed', on ? 'true' : 'false');
  }
}

/** Bind rows to loaded `compare.group_by` even while `filter.groupBy` highlights the pending pill. */
export function renderComparePanel({ compare, filter, slots, onGroupBy, onToggleCompareRow }: {
  compare: Apiv3UsageCompare | null | undefined;
  filter: ExploreFilterState;
  slots: Map<string, number>;
  onGroupBy: (groupBy: Apiv3UsageGroupBy) => void;
  onToggleCompareRow: (row: Apiv3UsageCompareRow, groupBy: Apiv3UsageGroupBy) => void;
}): HTMLElement {
  const selectedGroup = filter.groupBy;
  const dataGroup = (compare && compare.group_by) || filter.groupBy;
  const rows = (compare && Array.isArray(compare.rows)) ? compare.rows : [];
  const metric = filter.metric;
  const totalDisp = compare
    ? formatMeasureDisplay(measureFieldValue(compare.total, metric).value, measureFieldValue(compare.total, metric).partial, metric)
    : formatMeasureDisplay(null, false, metric);

  const primaryGroups = (['level', 'billing_tier', 'tool', 'account', 'model', 'project', 'thread'] as readonly Apiv3UsageGroupBy[]);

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
