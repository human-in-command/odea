// @ts-check
/*
 * Odea v2 — usage-explore-chart-pure.js: pure Rhythm chart view-model, color slot
 * mapping (zero gold), Paris-time axis ticks, empty-bar preservation, median line ratio,
 * and click/drag/touch slice selection math. Zero DOM, zero browser globals.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageCompare} Apiv3UsageCompare */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow} Apiv3UsageCompareRow */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric} Apiv3UsageMetric */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageRhythm} Apiv3UsageRhythm */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageRhythmBar} Apiv3UsageRhythmBar */

/**
 * @typedef {object} RhythmBarSegment
 * @property {string} key
 * @property {number} slot
 * @property {number} value
 * @property {number} heightPct
 */

/**
 * @typedef {object} RhythmBarModel
 * @property {number} index
 * @property {number} bar
 * @property {string} start
 * @property {string} end
 * @property {number | null} value
 * @property {boolean} unknown
 * @property {boolean} partial
 * @property {boolean} empty
 * @property {number} heightPct
 * @property {boolean} selected
 * @property {RhythmBarSegment[]} segments
 */

/**
 * @typedef {object} RhythmAxisTick
 * @property {number} ms
 * @property {number} at
 * @property {'hour' | 'day'} mode
 * @property {string} label
 */

/**
 * @typedef {object} RhythmViewModel
 * @property {number} stepS
 * @property {number} axisTop
 * @property {number | null} medianValue
 * @property {number | null} medianPct
 * @property {RhythmBarModel[]} bars
 * @property {RhythmAxisTick[]} ticks
 * @property {Map<string, number>} slots
 * @property {{ startBar: number, endBar: number, from: string, to: string } | null} slice
 */

import { currentAppLanguage, translate } from '../i18n/i18n-pure.js';
import { formatHourMinute, formatShortDay, parisParts } from '../core/formats-pure.js';
import { compareRowDisplayLabel, measureFieldValue } from './usage-explore-pure.js';

const EXPLORE_CHART_SLOTS = 6;

/** Assigns color slots `1..6` (or `0` for overflow/"other") from Compare rows. */
/** @param {Apiv3UsageCompareRow[] | null | undefined} rows @returns {Map<string, number>} */
export function assignCompareColorSlots(rows) {
  /** @type {Map<string, number>} */
  const slots = new Map();
  const list = Array.isArray(rows) ? rows : [];
  /** @type {Set<number>} */
  const used = new Set();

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

/** Computes a round axis ceiling strictly covering `maxVal`. */
/** @param {number} maxVal @returns {number} */
function niceAxisTop(maxVal) {
  if (!(maxVal > 0)) return 1;
  const unit = 10 ** Math.floor(Math.log10(maxVal));
  const mults = [1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10];
  const found = mults.find((k) => k * unit >= maxVal * 0.999);
  return found ? found * unit : 10 * unit;
}

/** Computes evenly spaced Paris-time axis ticks across `[startMs, endMs]`. */
/** @param {number} startMs @param {number} endMs @param {string} [languageCode] @returns {RhythmAxisTick[]} */
function buildRhythmAxisTicks(startMs, endMs, languageCode) {
  const lang = languageCode || currentAppLanguage();
  const span = endMs - startMs;
  if (!(span > 0)) return [];

  /** @type {Array<[number, number, 'hour' | 'day']>} */
  const table = [
    [2 * 3600e3, 1800e3, 'hour'],
    [8 * 3600e3, 3600e3, 'hour'],
    [16 * 3600e3, 2 * 3600e3, 'hour'],
    [36 * 3600e3, 4 * 3600e3, 'hour'],
    [4 * 86400e3, 12 * 3600e3, 'day'],
    [14 * 86400e3, 2 * 86400e3, 'day'],
    [45 * 86400e3, 7 * 86400e3, 'day'],
  ];
  let step = 14 * 86400e3;
  /** @type {'hour' | 'day'} */
  let mode = 'day';
  for (const [limit, s, m] of table) {
    if (span <= limit) { step = s; mode = m; break; }
  }

  const p = parisParts(new Date(startMs));
  const offset = Date.UTC(
    Number(p.year), Number(p.month) - 1, Number(p.day),
    Number(p.hour), Number(p.minute), Number(p.second),
  ) - startMs;
  const parisOff = Number.isFinite(offset) ? offset : 0;
  const localStart = startMs + parisOff;
  let cur = Math.ceil(localStart / step) * step;

  /** @type {RhythmAxisTick[]} */
  const ticks = [];
  while (cur - parisOff <= endMs && ticks.length < 9) {
    const ms = cur - parisOff;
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

/** Formats a single rhythm bar time span concisely (`HH:MM` or `day HH:MM`). */
/** @param {string} startIso @param {string} endIso @param {string} [languageCode] @returns {string} */
export function formatRhythmBarTime(startIso, endIso, languageCode) {
  const lang = languageCode || currentAppLanguage();
  const s = new Date(startIso);
  const e = new Date(endIso);
  if (Number.isNaN(s.getTime()) || Number.isNaN(e.getTime())) return '—';
  const sp = parisParts(s);
  const ep = parisParts(e);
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

/** Builds stacked segments for one bar, preserving the empty-bar distinction. */
/**
 * @param {Apiv3UsageRhythmBar} bar
 * @param {Apiv3UsageMetric} metric
 * @param {Map<string, number>} slots
 * @param {number} axisTop
 * @returns {RhythmBarSegment[]}
 */
function buildBarSegments(bar, metric, slots, axisTop) {
  if (!Array.isArray(bar.by_group) || bar.by_group.length === 0 || !(axisTop > 0)) {
    return [];
  }
  /** @type {RhythmBarSegment[]} */
  const segments = [];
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

/** Builds the complete Rhythm chart view-model, keeping every empty bar visible. */
/**
 * @param {Apiv3UsageRhythm | null | undefined} rhythm
 * @param {Apiv3UsageCompare | null | undefined} compare
 * @param {Apiv3UsageMetric} metric
 * @param {string} [languageCode]
 * @returns {RhythmViewModel}
 */
export function buildRhythmViewModel(rhythm, compare, metric, languageCode) {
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

  /** @type {RhythmBarModel[]} */
  const bars = rawBars.map((b, index) => {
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

  let ticks = /** @type {RhythmAxisTick[]} */ ([]);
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

/** Normalizes any drag/touch `[startIndex, endIndex]` into ordered clamped bounds. */
/** @param {number} startIndex @param {number} endIndex @param {number} barCount @returns {{ startBar: number, endBar: number } | null} */
export function resolveDragSliceBounds(startIndex, endIndex, barCount) {
  if (!(barCount > 0)) return null;
  /** @param {number} i @returns {number} */
  const clamp = (i) => Math.max(0, Math.min(barCount - 1, Math.trunc(i)));
  const a = clamp(startIndex);
  const b = clamp(endIndex);
  return { startBar: Math.min(a, b), endBar: Math.max(a, b) };
}

/** Converts a pointer/touch `clientX` coordinate inside the plot rect to a bar index. */
/** @param {number} clientX @param {number} rectLeft @param {number} rectWidth @param {number} barCount @returns {number} */
export function pointerRatioToBarIndex(clientX, rectLeft, rectWidth, barCount) {
  if (!(barCount > 0) || !(rectWidth > 0)) return 0;
  const ratio = Math.max(0, Math.min(0.999999, (clientX - rectLeft) / rectWidth));
  return Math.floor(ratio * barCount);
}

/** Resolves `[sliceFrom, sliceTo]` ISO bounds from a drag selection on `bars`. */
/**
 * @param {RhythmBarModel[]} bars
 * @param {number} startIndex
 * @param {number} endIndex
 * @returns {{ startBar: number, endBar: number, sliceFrom: string, sliceTo: string } | null}
 */
export function sliceRangeFromBars(bars, startIndex, endIndex) {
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

/** Legend entries derived from Compare rows matching the chart's color slots. */
/**
 * @param {Apiv3UsageCompare | null | undefined} compare
 * @param {Map<string, number>} slots
 * @param {string} [languageCode]
 * @returns {Array<{ key: string, label: string, slot: number }>}
 */
export function buildRhythmLegend(compare, slots, languageCode) {
  const lang = languageCode || currentAppLanguage();
  const rows = (compare && Array.isArray(compare.rows)) ? compare.rows : [];
  if (!rows.length || !compare) return [];
  /** @type {Array<{ key: string, label: string, slot: number }>} */
  const out = [];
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
