/*
 * Odea v2 — the user's interface, network-curves.js:
 * the curves of the Network view cards: tokens produced over the last hour and over the day,
 * the signature of a card detail. Owner of the curve reads (`graph.courbesLecture`,
 * `graph.courbesJourLecture`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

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
 * What `detailsSession` reads, for the card signature.
 * @param {UiSession} s
 * @returns {string}
 */
export function detailSig(s) {
  return [formatAgentAddress(s, { shortModel: false }) || sessionAddress(s), textPresence(s), agoView(s), s.waiting, s.warning_code,
    (s.liaisons || []).join(','), s.handed_off ? relayedText(s) : '', s.messages, s.recent,
    sessionDrawnThreads(s), s.state, periodLabel(), recentMin()].join('~');
}

/**
 * The curve of tokens produced over the last hour, in 5 min slices: real data, where an
 * animation used to beat. Nothing while the session produced nothing.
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

/**
 * The card curves: GET /api/v3/activity/history over the last hour, reread at most once a
 * minute (the measure is per minute), only when a card is on screen; cards redraw on
 * arrival. Never filtered: a displayed card shows its own session's consumption.
 */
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

/**
 * the 24 h by 30 min, for the card of a session that produced nothing over the last hour;
 * reread at most every 5 min.
 */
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
