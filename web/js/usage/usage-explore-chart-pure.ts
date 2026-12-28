
export type Apiv3UsageCompare = import('../../../tests/front/types/api.generated.js').Apiv3UsageCompare;
export type Apiv3UsageCompareRow = import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow;
export type Apiv3UsageMetric = import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric;
export type Apiv3UsageRhythm = import('../../../tests/front/types/api.generated.js').Apiv3UsageRhythm;
export type Apiv3UsageRhythmBar = import('../../../tests/front/types/api.generated.js').Apiv3UsageRhythmBar;

export type RhythmBarSegment = {
  key: string;
  slot: number;
  value: number;
  heightPct: number;
};

export type RhythmBarModel = {
  index: number;
  bar: number;
  start: string;
  end: string;
  value: number | null;
  unknown: boolean;
  partial: boolean;
  empty: boolean;
  heightPct: number;
  selected: boolean;
  segments: RhythmBarSegment[];
};

export type RhythmAxisTick = {
  ms: number;
  at: number;
  mode: 'hour' | 'day';
  label: string;
};

export type RhythmViewModel = {
  stepS: number;
  axisTop: number;
  medianValue: number | null;
  medianPct: number | null;
  bars: RhythmBarModel[];
  ticks: RhythmAxisTick[];
  slots: Map<string, number>;
  slice: { startBar: number, endBar: number, from: string, to: string } | null;
};

import { currentAppLanguage, translate } from '../i18n/i18n-pure.ts';
import { formatHourMinute, formatShortDay, instanceParts } from '../core/formats-pure.ts';
import { compareRowDisplayLabel, measureFieldValue } from './usage-explore-pure.ts';

const EXPLORE_CHART_SLOTS = 6;

export function assignCompareColorSlots(rows: Apiv3UsageCompareRow[] | null | undefined): Map<string, number> {
  const slots: Map<string, number> = new Map();
  const list = Array.isArray(rows) ? rows : [];
  const used: Set<number> = new Set();

  for (const r of list) {
    if (r.color != null && r.color >= 1 && r.color <= EXPLORE_CHART_SLOTS && !used.has(r.color)) {
      slots.set(r.key, r.color);
      used.add(r.color);
    }
  }
  let nextSlot = 1;
  for (const r of list) {
    if (slots.has(r.key)) continue;
    while (nextSlot <= EXPLORE_CHART_SLOTS && used.has(nextSlot)) nextSlot += 1;
    if (nextSlot <= EXPLORE_CHART_SLOTS) {
      slots.set(r.key, nextSlot);
      used.add(nextSlot);
      nextSlot += 1;
    } else {
      slots.set(r.key, 0);
    }
  }
  return slots;
}

function niceAxisTop(maxVal: number): number {
  if (!(maxVal > 0)) return 1;
  const unit = 10 ** Math.floor(Math.log10(maxVal));
  const mults = [1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10];
  const found = mults.find((k) => k * unit >= maxVal * 0.999);
  return found ? found * unit : 10 * unit;
}

function buildRhythmAxisTicks(startMs: number, endMs: number, languageCode?: string): RhythmAxisTick[] {
  const lang = languageCode || currentAppLanguage();
  const span = endMs - startMs;
  if (!(span > 0)) return [];

  const table: Array<[number, number, 'hour' | 'day']> = [
    [2 * 3600e3, 1800e3, 'hour'],
    [8 * 3600e3, 3600e3, 'hour'],
    [16 * 3600e3, 2 * 3600e3, 'hour'],
    [36 * 3600e3, 4 * 3600e3, 'hour'],
    [4 * 86400e3, 12 * 3600e3, 'day'],
    [14 * 86400e3, 2 * 86400e3, 'day'],
    [45 * 86400e3, 7 * 86400e3, 'day'],
  ];
  let step = 14 * 86400e3;
  let mode: 'hour' | 'day' = 'day';
  for (const [limit, s, m] of table) {
    if (span <= limit) { step = s; mode = m; break; }
  }

  const p = instanceParts(new Date(startMs));
  const offset = Date.UTC(
    Number(p.year), Number(p.month) - 1, Number(p.day),
    Number(p.hour), Number(p.minute), Number(p.second),
  ) - startMs;
  const tzOffsetMs = Number.isFinite(offset) ? offset : 0;
  const localStart = startMs + tzOffsetMs;
  let cur = Math.ceil(localStart / step) * step;

  const ticks: RhythmAxisTick[] = [];
  while (cur - tzOffsetMs <= endMs && ticks.length < 9) {
    const ms = cur - tzOffsetMs;
    if (ms >= startMs && ms <= endMs) {
      const d = new Date(ms);
      ticks.push({
        ms,
        at: (ms - startMs) / span,
        mode,
        label: mode === 'day' ? formatShortDay(d, lang) : formatHourMinute(d, lang),
      });
    }
    cur += step;
  }
  return ticks;
}

export function formatRhythmBarTime(startIso: string, endIso: string, languageCode?: string): string {
  const lang = languageCode || currentAppLanguage();
  const s = new Date(startIso);
  const e = new Date(endIso);
  if (Number.isNaN(s.getTime()) || Number.isNaN(e.getTime())) return '—';
  const sp = instanceParts(s);
  const ep = instanceParts(e);
  const sameDay = sp.year === ep.year && sp.month === ep.month && sp.day === ep.day;
  const durMs = e.getTime() - s.getTime();
  if (durMs >= 12 * 3600e3) {
    return `${formatShortDay(s, lang)} – ${formatShortDay(e, lang)}`;
  }
  if (!sameDay) {
    return `${formatShortDay(s, lang)} ${formatHourMinute(s, lang)} – ${formatHourMinute(e, lang)}`;
  }
  return `${formatHourMinute(s, lang)} – ${formatHourMinute(e, lang)}`;
}

function buildBarSegments(bar: Apiv3UsageRhythmBar, metric: Apiv3UsageMetric, slots: Map<string, number>, axisTop: number): RhythmBarSegment[] {
  if (!Array.isArray(bar.by_group) || bar.by_group.length === 0 || !(axisTop > 0)) {
    return [];
  }
  const segments: RhythmBarSegment[] = [];
  let otherSum = 0;
  for (const g of bar.by_group) {
    const f = measureFieldValue(g.measures, metric);
    const val = f.value != null && f.value > 0 ? f.value : 0;
    if (val <= 0) continue;
    const slot = slots.get(g.key) ?? 0;
    if (slot === 0) {
      otherSum += val;
    } else {
      segments.push({ key: g.key, slot, value: val, heightPct: (val / axisTop) * 100 });
    }
  }
  segments.sort((a, b) => (b.value - a.value) || (a.slot - b.slot) || (a.key < b.key ? -1 : a.key > b.key ? 1 : 0));
  if (otherSum > 0) {
    segments.push({ key: '__other__', slot: 0, value: otherSum, heightPct: (otherSum / axisTop) * 100 });
  }
  return segments;
}

export function buildRhythmViewModel(rhythm: Apiv3UsageRhythm | null | undefined, compare: Apiv3UsageCompare | null | undefined, metric: Apiv3UsageMetric, languageCode?: string): RhythmViewModel {
  const lang = languageCode || currentAppLanguage();
  const rawBars = (rhythm && Array.isArray(rhythm.bars)) ? rhythm.bars : [];
  const slots = assignCompareColorSlots(compare && compare.rows);
  const medianRaw = rhythm && rhythm.median ? rhythm.median[metric] : null;
  const medianValue = medianRaw != null && Number.isFinite(medianRaw) ? medianRaw : null;

  let maxBar = medianValue != null ? medianValue : 0;
  for (const b of rawBars) {
    const f = measureFieldValue(b.measures, metric);
    if (f.value != null && f.value > maxBar) maxBar = f.value;
  }
  const axisTop = niceAxisTop(maxBar);
  const medianPct = medianValue != null && axisTop > 0 ? Math.min(100, Math.max(0, (medianValue / axisTop) * 100)) : null;

  const activeSlice = rhythm && rhythm.slice ? rhythm.slice : null;

  const bars: RhythmBarModel[] = rawBars.map((b, index) => {
    const f = measureFieldValue(b.measures, metric);
    const val = f.value;
    const unknown = val == null;
    const empty = val == null || val <= 0;
    const heightPct = val != null && val > 0 && axisTop > 0 ? Math.min(100, (val / axisTop) * 100) : 0;
    const selected = Boolean(activeSlice && index >= activeSlice.start_bar && index <= activeSlice.end_bar);
    return {
      index,
      bar: b.bar,
      start: b.start,
      end: b.end,
      value: val,
      unknown,
      partial: f.partial,
      empty,
      heightPct,
      selected,
      segments: buildBarSegments(b, metric, slots, axisTop),
    };
  });

  let ticks = ([] as RhythmAxisTick[]);
  if (rawBars.length > 0) {
    const startMs = Date.parse(rawBars[0].start);
    const endMs = Date.parse(rawBars[rawBars.length - 1].end);
    if (Number.isFinite(startMs) && Number.isFinite(endMs) && endMs > startMs) {
      ticks = buildRhythmAxisTicks(startMs, endMs, lang);
    }
  }

  return {
    stepS: rhythm ? rhythm.step_s : 0,
    axisTop,
    medianValue,
    medianPct,
    bars,
    ticks,
    slots,
    slice: activeSlice ? {
      startBar: activeSlice.start_bar,
      endBar: activeSlice.end_bar,
      from: activeSlice.from,
      to: activeSlice.to,
    } : null,
  };
}

export function resolveDragSliceBounds(startIndex: number, endIndex: number, barCount: number): { startBar: number, endBar: number } | null {
  if (!(barCount > 0)) return null;
  const clamp = (i: number): number => Math.max(0, Math.min(barCount - 1, Math.trunc(i)));
  const a = clamp(startIndex);
  const b = clamp(endIndex);
  return { startBar: Math.min(a, b), endBar: Math.max(a, b) };
}

export function pointerRatioToBarIndex(clientX: number, rectLeft: number, rectWidth: number, barCount: number): number {
  if (!(barCount > 0) || !(rectWidth > 0)) return 0;
  const ratio = Math.max(0, Math.min(0.999999, (clientX - rectLeft) / rectWidth));
  return Math.floor(ratio * barCount);
}

export function sliceRangeFromBars(bars: RhythmBarModel[], startIndex: number, endIndex: number): { startBar: number, endBar: number, sliceFrom: string, sliceTo: string } | null {
  if (!Array.isArray(bars) || bars.length === 0) return null;
  const bounds = resolveDragSliceBounds(startIndex, endIndex, bars.length);
  if (!bounds) return null;
  return {
    startBar: bounds.startBar,
    endBar: bounds.endBar,
    sliceFrom: bars[bounds.startBar].start,
    sliceTo: bars[bounds.endBar].end,
  };
}

export function buildRhythmLegend(compare: Apiv3UsageCompare | null | undefined, slots: Map<string, number>, languageCode?: string): Array<{ key: string, label: string, slot: number }> {
  const lang = languageCode || currentAppLanguage();
  const rows = (compare && Array.isArray(compare.rows)) ? compare.rows : [];
  if (!rows.length || !compare) return [];
  const out: Array<{ key: string, label: string, slot: number }> = [];
  let hasOverflow = false;
  for (const r of rows) {
    const slot = slots.get(r.key) ?? 0;
    if (slot === 0) {
      hasOverflow = true;
      continue;
    }
    out.push({ key: r.key, label: compareRowDisplayLabel(r, compare.group_by, lang), slot });
  }
  if (hasOverflow) {
    out.push({ key: '__other__', label: translate(lang, 'usage_explore.rhythm_others'), slot: 0 });
  }
  return out;
}
