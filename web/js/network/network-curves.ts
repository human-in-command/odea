import { $, agoView, api, h, sessionAddress, textPresence } from '../core/core.ts';
import { DAY_CURVE, TOKENS_CURVE, curvePath, tokenSeries } from './network-pure.ts';
import { formatAgentAddress } from '../participants/agent-address-pure.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { periodLabel } from './network-view-state.js';
import { recentMin, relayedText, sessionDrawnThreads } from './network-facts.js';
import { tp } from '../i18n/i18n-pure.ts';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import type { Reply, UiOverviewSession } from '../../../tests/front/types/api.generated.js';
import type { NetworkGraph } from '../../../tests/front/types/network-scene.js';

const graph: NetworkGraph = sharedGraph;

export function detailSig(s: UiOverviewSession): string {
  return [formatAgentAddress(s, { shortModel: false }) || sessionAddress(s), textPresence(s), agoView(s), s.waiting, s.warning_code,
    (s.liaisons || []).join(','), s.handed_off ? relayedText(s) : '', s.messages, s.recent,
    sessionDrawnThreads(s), s.state, periodLabel(), recentMin()].join('~');
}

export function tokensCurve(seriesEntry: readonly number[] | null | undefined, title = tp('net.curve_1h')): HTMLElement | null {
  const L = 64, H = 16;
  const t = curvePath(seriesEntry, L, H);
  if (!t) return null;
  const el = h('span', { class: 'gl-curve', title: title });
  const SVG = 'http://www.w3.org/2000/svg';
  const node = (tag: string, attrs: Record<string, string | number>) => {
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
export function readCurves(): void {
  const c = graph.curvesRead || (graph.curvesRead = { readAt: 0, inFlight: false });
  if (c.inFlight || Date.now() - c.readAt < 60000) return;
  c.inFlight = true;
  const req = api('GET', unfilteredPath(`/api/v3/activity/history?since=${TOKENS_CURVE.minutes}&step=${TOKENS_CURVE.pas}`)) as Promise<Reply<'GET /api/v3/activity/history'>>;
  req.then((hist) => {
    graph.courbes = tokenSeries(hist);
    c.readAt = Date.now();
    dispatchEvent(new Event('odea:activite'));
  }, () => { c.readAt = Date.now(); })
    .finally(() => { c.inFlight = false; });
}

// 24h fallback when 1h curve is empty; throttled to every 5 min.
export function readCurvesDay(): void {
  const c = graph.dayCurvesRead || (graph.dayCurvesRead = { readAt: 0, inFlight: false });
  if (c.inFlight || Date.now() - c.readAt < 300000) return;
  c.inFlight = true;
  const req = api('GET', unfilteredPath(`/api/v3/activity/history?since=${DAY_CURVE.minutes}&step=${DAY_CURVE.pas}`)) as Promise<Reply<'GET /api/v3/activity/history'>>;
  req.then((hist) => {
    graph.courbesJour = { series: tokenSeries(hist, DAY_CURVE.minutes / DAY_CURVE.pas),
      debutMs: Date.parse(hist.start) };
    c.readAt = Date.now();
    dispatchEvent(new Event('odea:activite'));
  }, () => { c.readAt = Date.now(); })
    .finally(() => { c.inFlight = false; });
}
