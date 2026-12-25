
import { $, agoView, api, h, sessionAddress, textPresence } from '../core/core.js';
import { DAY_CURVE, TOKENS_CURVE, curvePath, tokenSeries } from './network-pure.js';
import { formatAgentAddress } from '../participants/agent-address-pure.js';
import { graph as sharedGraph } from './network-graph.js';
import { periodLabel } from './network-view-state.js';
import { recentMin, relayedText, sessionDrawnThreads } from './network-facts.js';
import { tp } from '../i18n/i18n-pure.js';
import { unfilteredPath } from '../core/context-filter-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {{ readAt: number, inFlight: boolean }} CurveReadState */
/**
 * @typedef {{
 *   curvesRead?: CurveReadState,
 *   dayCurvesRead?: CurveReadState,
 *   courbes?: Map<number, number[]>,
 *   courbesJour?: { series: Map<number, number[]>, debutMs: number },
 * }} CurvesGraph
 */

/** @type {CurvesGraph} */
const graph = /** @type {CurvesGraph} */ (/** @type {unknown} */ (sharedGraph));

/**
 * @param {UiSession} s
 * @returns {string}
 */
export function detailSig(s) {
  return [formatAgentAddress(s, { shortModel: false }) || sessionAddress(s), textPresence(s), agoView(s), s.waiting, s.warning_code,
    (s.liaisons || []).join(','), s.handed_off ? relayedText(s) : '', s.messages, s.recent,
    sessionDrawnThreads(s), s.state, periodLabel(), recentMin()].join('~');
}

/**
 * @param {readonly number[] | null | undefined} seriesEntry
 * @param {string} [title]
 * @returns {HTMLElement | null}
 */
export function tokensCurve(seriesEntry, title = tp('net.curve_1h')) {
  const L = 64, H = 16;
  const t = curvePath(seriesEntry, L, H);
  if (!t) return null;
  const el = h('span', { class: 'gl-curve', title: title });
  const SVG = 'http://www.w3.org/2000/svg';
  /** @param {string} tag @param {Record<string, string | number>} attrs */
  const node = (tag, attrs) => {
    const n = document.createElementNS(SVG, tag);
    for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, String(v));
    return n;
  };
  const svg = node('svg', { width: L, height: H, viewBox: `0 0 ${L} ${H}`, 'aria-hidden': 'true' });
  svg.append(node('path', { d: t.area, class: 'aire' }), node('path', { d: t.line, class: 'ligne' }),
    node('circle', { cx: t.end[0], cy: t.end[1], r: 2, class: 'fin' }));
  el.append(svg);
  return el;
}

// Throttled to 1/min; unfiltered so card shows full session consumption.
export function readCurves() {
  const c = graph.curvesRead || (graph.curvesRead = { readAt: 0, inFlight: false });
  if (c.inFlight || Date.now() - c.readAt < 60000) return;
  c.inFlight = true;
  /** @type {Promise<import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/activity/history'>>} */
  const req = api('GET', unfilteredPath(`/api/v3/activity/history?since=${TOKENS_CURVE.minutes}&step=${TOKENS_CURVE.pas}`));
  req.then((hist) => {
    graph.courbes = tokenSeries(hist);
    c.readAt = Date.now();
    dispatchEvent(new Event('odea:activite'));
  }, () => { c.readAt = Date.now(); })
    .finally(() => { c.inFlight = false; });
}

// 24h fallback when 1h curve is empty; throttled to every 5 min.
export function readCurvesDay() {
  const c = graph.dayCurvesRead || (graph.dayCurvesRead = { readAt: 0, inFlight: false });
  if (c.inFlight || Date.now() - c.readAt < 300000) return;
  c.inFlight = true;
  /** @type {Promise<import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/activity/history'>>} */
  const req = api('GET', unfilteredPath(`/api/v3/activity/history?since=${DAY_CURVE.minutes}&step=${DAY_CURVE.pas}`));
  req.then((hist) => {
    graph.courbesJour = { series: tokenSeries(hist, DAY_CURVE.minutes / DAY_CURVE.pas),
      debutMs: Date.parse(hist.start) };
    c.readAt = Date.now();
    dispatchEvent(new Event('odea:activite'));
  }, () => { c.readAt = Date.now(); })
    .finally(() => { c.inFlight = false; });
}
