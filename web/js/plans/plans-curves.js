// @ts-check
/*
 * Odea v2 — the user's interface, plans-curves.js:
 * the SVG curves of the plans detail sheet (#911): the 7-day credit curve, the per-scope
 * curves, the daily request curve, the plain consumption curve, and the burn pills.
 * Split from plans-popover.js to keep each module under the size cap.
 *
 * Native ES module, no build tool.
 */

import { h } from '../core/core.js';
import { AGG_WEEK, DAYS_WEEK, SLICES_WEEK, creditCurveSummary, runsOf, scopeCurveModels, weekMarkers, dayCurveHeading } from './plan-metering.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { formatDecimal, formatPercent } from '../core/formats-pure.js';
import { SVG_NS } from './plans-shared.js';

/** @typedef {import('./plan-metering.js').SeriesPoint} SeriesPoint */

export const HISTO_H = 28;
const HISTO_PX = 160;

/**
 * What was burned over a period ("3 points en 30 min").
 * @param {number} v
 * @param {string} period
 */
export function burnPill(v, period) {
  const n = v >= 1 ? Math.round(v) : Math.round(v * 10) / 10;
  return h('span', { class: 'f-delta', text: tn('forfaits.burned', n, { n: formatDecimal(n, 1), periode: period }) });
}

/**
 * The 7-day consumption sparkline of an account without a credit curve (#911): the daily
 * series as one line on its own peak scale, the last point dotted. Strictly the days the
 * series holds — nothing invented.
 */
/**
 * @param {number[]} daily
 * @returns {SVGSVGElement}
 */
export function usageCurveSvg(daily) {
  const width = 70;
  const values = daily.map((/** @type {number} */ v) => Math.max(0, Number(v) || 0));
  const n = values.length;
  const peak = Math.max(1, ...values);
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('viewBox', `0 0 ${width} ${HISTO_H}`);
  svg.setAttribute('width', String(HISTO_PX));
  svg.setAttribute('height', String(HISTO_H));
  // The sheet stretches every curve to its full width (the 7j / 24h marks land on the ends);
  // the strokes keep their width under the stretch (CSS, plans-popover.css).
  svg.setAttribute('preserveAspectRatio', 'none');
  svg.setAttribute('class', 'f-curve');
  svg.setAttribute('role', 'img');
  svg.setAttribute('aria-label', tp('forfaits.activity_days', { n }));
  const base = document.createElementNS(SVG_NS, 'line');
  base.setAttribute('x1', '0'); base.setAttribute('x2', String(width));
  base.setAttribute('y1', String(HISTO_H - 1)); base.setAttribute('y2', String(HISTO_H - 1));
  base.setAttribute('class', 'fc-base');
  svg.appendChild(base);
  const X = (/** @type {number} */ k) => (n > 1 ? width * k / (n - 1) : width);
  const Y = (/** @type {number} */ v) => (HISTO_H - 3) * (1 - v / peak) + 1.5;
  if (n > 1) {
    const d = values.map((v, i) => `${i ? 'L' : 'M'}${X(i).toFixed(1)} ${Y(v).toFixed(1)}`).join('');
    const area = document.createElementNS(SVG_NS, 'path');
    area.setAttribute('d', `${d}L${X(n - 1).toFixed(1)} ${HISTO_H - 1}L0 ${HISTO_H - 1}Z`);
    area.setAttribute('class', 'fc-area');
    svg.appendChild(area);
    const line = document.createElementNS(SVG_NS, 'path');
    line.setAttribute('d', d);
    line.setAttribute('class', 'fc-line');
    svg.appendChild(line);
  }
  const dot = document.createElementNS(SVG_NS, 'circle');
  dot.setAttribute('cx', X(n - 1).toFixed(1));
  dot.setAttribute('cy', Y(values[n - 1]).toFixed(1));
  dot.setAttribute('r', '1.8');
  dot.setAttribute('class', 'fc-point fc-point-end');
  svg.appendChild(dot);
  return svg;
}

/** The shared frame of a curve over `hours`: the veil over the last 24 h, the baseline, day ticks. */
/**
 * @param {SVGSVGElement} svg
 * @param {number} width
 * @param {number} hours
 */
function curveFrame(svg, width, hours) {
  const scale = width / hours;
  const { bande24h: strip24h, coches: ticks } = weekMarkers(hours);
  if (strip24h) {
    const r = document.createElementNS(SVG_NS, 'rect');
    r.setAttribute('x', String(strip24h.x * scale));
    r.setAttribute('y', '2');
    r.setAttribute('width', String(strip24h.largeur * scale));
    r.setAttribute('height', String(HISTO_H - 3));
    r.setAttribute('class', 'fc-strip-24h');
    svg.appendChild(r);
  }
  const base = document.createElementNS(SVG_NS, 'line');
  base.setAttribute('x1', '0');
  base.setAttribute('x2', String(width));
  base.setAttribute('y1', String(HISTO_H - 1));
  base.setAttribute('y2', String(HISTO_H - 1));
  base.setAttribute('class', 'fc-base');
  svg.appendChild(base);
  for (const { x, recent, bord: edge } of ticks) {
    const t = document.createElementNS(SVG_NS, 'line');
    t.setAttribute('x1', String(x * scale));
    t.setAttribute('x2', String(x * scale));
    t.setAttribute('y1', recent ? '5' : String(HISTO_H - 1 - (edge ? 5.5 : 3.2)));
    t.setAttribute('y2', String(HISTO_H - 1));
    t.setAttribute('class', `fc-day${recent ? ' fc-day-24h' : edge ? ' fc-day-bord' : ''}`);
    svg.appendChild(t);
  }
}

/** An empty curve canvas: viewBox, size, class, role and the shared frame. */
/**
 * @param {string|null} extraClass
 * @param {string|null} aria
 * @param {number} [hours]
 * @returns {SVGSVGElement}
 */
function curveSvg(extraClass, aria, hours = SLICES_WEEK) {
  const width = SLICES_WEEK;
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('viewBox', `0 0 ${width} ${HISTO_H}`);
  svg.setAttribute('width', String(HISTO_PX));
  svg.setAttribute('height', String(HISTO_H));
  svg.setAttribute('preserveAspectRatio', 'none');
  svg.setAttribute('class', `f-curve${extraClass ? ` ${extraClass}` : ''}`);
  svg.setAttribute('role', 'img');
  if (aria) svg.setAttribute('aria-label', aria);
  curveFrame(svg, width, hours);
  return svg;
}

/**
 * Credit sparkline: the percentage points burned on the longest window, 42 four-hour points
 * over 7 days, or every `step` hours since the start of the period of a limit longer than a
 * week; last 24 h highlighted, daily ticks along the baseline, dot at now. The top of the
 * frame is this curve's own peak (a stand-in of 1 only when nothing burned at all): each
 * subscription reads on its own scale, its peak written beside it.
 * A bucket without any reading (null) breaks the line: a gap stays a gap.
 */
/**
 * @param {Array.<number|null>} points
 * @param {{step?: number, days?: number}} [opts]
 * @returns {{svg: SVGSVGElement, total: number, pic: number, step: number, days: number}|null}
 */
export function weekCurve(points, { step = AGG_WEEK, days = DAYS_WEEK } = {}) {
  const summary = creditCurveSummary(points);
  if (!summary) return null;
  const n = points.length;
  const width = SLICES_WEEK;
  const pic = summary.peak || 1;
  const svg = curveSvg(null, tp('forfaits.curve_aria',
    { pas: step, n: days, pic: formatPercent(summary.peak, 1) }), points.length * step);
  const X = (/** @type {number} */ k) => (n > 1 ? width * k / (n - 1) : width);
  const Y = (/** @type {number} */ v) => (HISTO_H - 3) * (1 - v / pic) + 1.5;
  /**
   * @param {number} from
   * @param {number} to
   */
  const runs = (from, to) => runsOf(points, from, to);
  /** @param {number[]} run */
  const line = (run) => run.map((k, i) => `${i ? 'L' : 'M'}${X(k).toFixed(1)} ${Y(points[k] ?? 0).toFixed(1)}`).join('');
  for (const run of runs(0, n)) {
    if (run.length < 2) continue;
    const area = document.createElementNS(SVG_NS, 'path');
    const x0 = X(run[0]).toFixed(1);
    const x1 = X(run[run.length - 1]).toFixed(1);
    area.setAttribute('d', `${line(run)}L${x1} ${HISTO_H - 1}L${x0} ${HISTO_H - 1}Z`);
    area.setAttribute('class', 'fc-area');
    svg.appendChild(area);
  }
  const nbDay = Math.max(1, Math.round(24 / step));
  /** @type {Array.<[number, number, string]>} */
  const bands = [[0, n - nbDay + 1, 'fc-line'], [n - nbDay, n, 'fc-line fc-line-day']];
  for (const [from, to, cls] of bands) {
    for (const run of runs(Math.max(0, from), to)) {
      if (run.length < 2) continue;
      const p = document.createElementNS(SVG_NS, 'path');
      p.setAttribute('d', line(run));
      p.setAttribute('class', cls);
      svg.appendChild(p);
    }
  }
  for (let k = 0; k < n; k++) {
    if (points[k] == null) continue;
    const c = document.createElementNS(SVG_NS, 'circle');
    c.setAttribute('cx', X(k).toFixed(1));
    c.setAttribute('cy', Y(points[k] ?? 0).toFixed(1));
    c.setAttribute('r', k === n - 1 ? '1.8' : '1.2');
    c.setAttribute('class', `fc-point${k >= n - nbDay ? ' fc-point-day' : ''}${k === n - 1 ? ' fc-point-end' : ''}`);
    svg.appendChild(c);
  }
  return { svg, total: summary.total, pic: summary.peak, step, days };
}

/**
 * Today's request progression for a daily request-counted quota: the day's real readings
 * only (strict ground truth — no synthetic point at the UTC reset, so a single reading
 * draws its dot alone). Like `weekCurve`, the scale is the day's own peak (a stand-in of
 * 1 when nothing was used yet): on the fixed 0..limit scale a small count would hug the
 * baseline unreadably. The percentage and raw count stay in the heading and aria label.
 */
/**
 * @param {{points: Array.<{t: number, used: number}>, limit: number, start: number}} series
 * @param {number|null} nowMs
 * @returns {SVGSVGElement|null}
 */
export function dayRequestsCurve(series, nowMs) {
  const head = dayCurveHeading(series);
  if (!head) return null;
  const width = SLICES_WEEK;
  const points = series.points;
  const last = points[points.length - 1];
  const peak = Math.max(1, ...points.map((/** @type {{used: number}} */ p) => p.used));
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('viewBox', `0 0 ${width} ${HISTO_H}`);
  svg.setAttribute('width', String(HISTO_PX));
  svg.setAttribute('height', String(HISTO_H));
  svg.setAttribute('preserveAspectRatio', 'none');
  svg.setAttribute('class', 'f-curve');
  svg.setAttribute('role', 'img');
  svg.setAttribute('aria-label', head.aria);
  const base = document.createElementNS(SVG_NS, 'line');
  base.setAttribute('x1', '0');
  base.setAttribute('x2', String(width));
  base.setAttribute('y1', String(HISTO_H - 1));
  base.setAttribute('y2', String(HISTO_H - 1));
  base.setAttribute('class', 'fc-base');
  svg.appendChild(base);
  const end = Math.max(nowMs || 0, last.t, series.start + 1);
  const X = (/** @type {number} */ t) => width * (t - series.start) / (end - series.start);
  const Y = (/** @type {number} */ v) => (HISTO_H - 3) * (1 - Math.max(0, Math.min(peak, v)) / peak) + 1.5;
  if (points.length > 1) {
    const d = points.map((p, i) => `${i ? 'L' : 'M'}${X(p.t).toFixed(1)} ${Y(p.used).toFixed(1)}`).join('');
    const area = document.createElementNS(SVG_NS, 'path');
    area.setAttribute('d', `${d}L${X(last.t).toFixed(1)} ${HISTO_H - 1}L${X(points[0].t).toFixed(1)} ${HISTO_H - 1}Z`);
    area.setAttribute('class', 'fc-area');
    svg.appendChild(area);
    const line = document.createElementNS(SVG_NS, 'path');
    line.setAttribute('d', d);
    line.setAttribute('class', 'fc-line fc-line-day');
    svg.appendChild(line);
  }
  const dot = document.createElementNS(SVG_NS, 'circle');
  dot.setAttribute('cx', X(last.t).toFixed(1));
  dot.setAttribute('cy', Y(last.used).toFixed(1));
  dot.setAttribute('r', '1.8');
  dot.setAttribute('class', 'fc-point fc-point-day fc-point-end');
  svg.appendChild(dot);
  return svg;
}

/**
 * The multi-scope sheet's "Activity 7 days": one stacked curve per scope (in canonical
 * group order), each drawn on its own vertical scale (`peak || 1`) so a busy scope never
 * crushes a quieter one. Every SVG shares the same 7-day / 24-hour horizontal grid; each
 * entry carries the scope's color dot, short name and own peak.
 */
/**
 * @param {Array.<{scope: string, points: Array.<number|null>}>} curves
 * @param {{step?: number, days?: number}} [opts]
 */
export function weekCurveScopes(curves, { step = AGG_WEEK, days = DAYS_WEEK } = {}) {
  return scopeCurveModels(curves, { step, days, width: SLICES_WEEK, height: HISTO_H }).map((m) => {
    const scopeCls = `fc-scope-${m.cls}`;
    const svg = curveSvg(`f-curve-scope ${scopeCls}`, m.aria, m.hours);
    for (const pt of m.isolatedPoints) {
      const dot = document.createElementNS(SVG_NS, 'circle');
      dot.setAttribute('cx', pt.cx);
      dot.setAttribute('cy', pt.cy);
      dot.setAttribute('r', '1.2');
      dot.setAttribute('class', `fc-point ${scopeCls}`);
      svg.appendChild(dot);
    }
    for (const seg of m.segments) {
      const area = document.createElementNS(SVG_NS, 'path');
      area.setAttribute('d', seg.areaD);
      area.setAttribute('class', `fc-area ${scopeCls}`);
      svg.appendChild(area);
      const p = document.createElementNS(SVG_NS, 'path');
      p.setAttribute('d', seg.lineD);
      p.setAttribute('class', `fc-line ${scopeCls}`);
      svg.appendChild(p);
    }
    if (m.endPoint) {
      const dot = document.createElementNS(SVG_NS, 'circle');
      dot.setAttribute('cx', m.endPoint.cx);
      dot.setAttribute('cy', m.endPoint.cy);
      dot.setAttribute('r', '1.8');
      dot.setAttribute('class', `fc-point ${scopeCls} fc-point-end`);
      svg.appendChild(dot);
    }
    return {
      scope: m.scope,
      label: m.label,
      cls: m.cls,
      peak: m.peak,
      peakText: m.peakText,
      svg,
    };
  });
}

/** Renders one scope group inside the detail popover, longest window first. */
