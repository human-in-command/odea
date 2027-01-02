import { BRIDGES_DRAWN, svg } from './network-partition-paint.ts';
import {
  angleOf,
  arcSegmentPath,
  dialAlonePaths,
  dialBridgePath,
  dialExchangePaths,
  dialGoldOf,
  dialLabelPos,
  dialLaunchPaths,
  dialLineagePaths,
  dialLineageRingsOf,
  dialProjectRingsOf,
  dialSpan,
  dialSummaryOf,
  dialTicksOf,
  fitHubLabel,
  polar,
  polarDiamondPath,
  polarRiverPath,
} from './network-dial-pure.ts';
import type { DialFrame, DialProjectRing, DialSessionRing, DialSummary } from './network-dial-pure.ts';
import type { Axis, Exchange, Lineage, Project, Score } from './network-temporal-pure.ts';

export interface DialPaintTexts {
  tick: (atMs: number, day: boolean) => string;
  now: string;
  projectName: (key: string) => string;
  count: (n: number) => string;
  messagesUnit: (n: number) => string;
  messagesCount: (n: number, compact: boolean) => string;
  sessionsCount: (n: number) => string;
  bridgesShort: (n: number) => string;
  back: string;
  backShort: string;
}

function trackElement(axis: Axis, frame: DialFrame, r: number, cls: string): SVGElement {
  const { startAngle, sweep, circadian } = dialSpan(axis);
  if (circadian) return svg('circle', { class: cls, cx: frame.cx, cy: frame.cy, r });
  return svg('path', { class: cls, d: arcSegmentPath(frame.cx, frame.cy, r, startAngle, startAngle + sweep) });
}

function dialGround(score: Score, frame: DialFrame, texts: DialPaintTexts): { under: SVGElement[]; hand: SVGElement[] } {
  const { axis } = score;
  const under: SVGElement[] = [];
  for (const d of dialAlonePaths(score.alone, axis, frame)) {
    under.push(svg('path', { class: 'dl-alone', d }));
  }
  under.push(trackElement(axis, frame, frame.outerR, 'dl-bezel'));
  under.push(trackElement(axis, frame, frame.bandInnerR, 'dl-band-edge'));
  for (const t of dialTicksOf(axis, frame)) {
    const inner = t.major ? frame.outerR - 5 : frame.outerR - 3;
    const outer = t.major ? frame.outerR + 5 : frame.outerR + 2;
    const p0 = polar(frame.cx, frame.cy, inner, t.angle);
    const p1 = polar(frame.cx, frame.cy, outer, t.angle);
    under.push(svg('line', {
      class: t.day ? 'dl-tick dl-day' : t.major ? 'dl-tick dl-major' : 'dl-tick',
      x1: p0.x, y1: p0.y, x2: p1.x, y2: p1.y,
    }));
    if (t.major) {
      const s0 = polar(frame.cx, frame.cy, frame.bandInnerR, t.angle);
      const s1 = polar(frame.cx, frame.cy, frame.crownR - 3, t.angle);
      under.push(svg('line', { class: t.day ? 'dl-spoke dl-day' : 'dl-spoke', x1: s0.x, y1: s0.y, x2: s1.x, y2: s1.y }));
    }
    if (t.labeled) {
      const pt = dialLabelPos(frame, t.angle);
      under.push(svg('text', {
        class: t.day ? 'dl-hour dl-hour-day' : 'dl-hour',
        x: pt.x, y: pt.y, 'text-anchor': pt.anchor,
      }, texts.tick(t.atMs, t.day)));
    }
  }
  const nowAngle = angleOf(axis, axis.nowMs);
  const n0 = polar(frame.cx, frame.cy, frame.hubR, nowAngle);
  const n1 = polar(frame.cx, frame.cy, frame.outerR + 5, nowAngle);
  const nLbl = dialLabelPos(frame, nowAngle);
  const hand = [
    svg('line', { class: 'dl-now-casing', x1: n0.x, y1: n0.y, x2: n1.x, y2: n1.y }),
    svg('line', { class: 'dl-now', x1: n0.x, y1: n0.y, x2: n1.x, y2: n1.y }),
    svg('circle', { class: 'dl-now-dot', cx: n1.x, cy: n1.y, r: 2.3 }),
    svg('text', { class: 'dl-now-text', x: nLbl.x, y: nLbl.y, 'text-anchor': nLbl.anchor }, texts.now),
  ];
  return { under, hand };
}

function dialGoldLayer(score: Score, frame: DialFrame, rings: DialProjectRing[]): { under: SVGElement[]; over: SVGElement[] } {
  const { petals, drops, dots } = dialGoldOf(score.pulses, score.axis, frame, rings);
  const under = [
    trackElement(score.axis, frame, frame.crownR, 'dl-crown-track'),
    drops ? svg('path', { class: 'dl-drops', d: drops }) : null,
  ].filter(Boolean) as SVGElement[];
  const over = [
    petals ? svg('path', { class: 'dl-crown', d: petals }) : null,
    ...dots.map((d) => svg('circle', { class: 'dl-gold', cx: d.x, cy: d.y, r: frame.narrow ? 1.8 : 2.3 })),
  ].filter(Boolean) as SVGElement[];
  return { under, over };
}

function dialHub(summary: DialSummary, frame: DialFrame, focusTint: string | null, texts: DialPaintTexts): SVGElement {
  const roomy = frame.hubR >= 56;
  const g = svg('g', summary.kind === 'project'
    ? { class: 'dl-hub-group dl-hub-back', role: 'button', tabindex: 0, 'aria-label': texts.back }
    : { class: 'dl-hub-group' });
  if (summary.kind === 'project') {
    g.appendChild(svg('title', {}, texts.back));
  }
  g.appendChild(svg('circle', { class: 'dl-hub', cx: frame.cx, cy: frame.cy, r: frame.hubR }));
  if (frame.hubR >= 38) {
    g.appendChild(svg('circle', { class: 'dl-hub-inner', cx: frame.cx, cy: frame.cy, r: frame.hubR - 4 }));
  }
  if (summary.kind === 'overview') {
    g.appendChild(svg('text', { class: 'dl-hub-value', x: frame.cx, y: frame.cy - (roomy ? 10 : 5) }, texts.count(summary.messages)));
    g.appendChild(svg('text', { class: 'dl-hub-label', x: frame.cx, y: frame.cy + (roomy ? 8 : 9) }, texts.messagesUnit(summary.messages)));
    if (roomy) {
      const meta = svg('text', { class: 'dl-hub-meta', x: frame.cx, y: frame.cy + 25 });
      if (summary.human > 0) meta.appendChild(svg('tspan', { class: 'dl-hub-human' }, `● ${texts.count(summary.human)}`));
      if (summary.human > 0 && summary.bridges > 0) meta.appendChild(svg('tspan', {}, ' · '));
      if (summary.bridges > 0) meta.appendChild(svg('tspan', { class: 'dl-hub-bridge' }, texts.bridgesShort(summary.bridges)));
      if (meta.childNodes.length) g.appendChild(meta);
    }
    return g;
  }
  if (focusTint) {
    const dot = svg('circle', { class: 'dl-hub-swatch', cx: frame.cx, cy: frame.cy - (roomy ? 30 : 21), r: roomy ? 3.5 : 3 });
    dot.style.setProperty('--river', focusTint);
    g.appendChild(dot);
  }
  g.appendChild(svg('text', { class: 'dl-hub-title', x: frame.cx, y: frame.cy - (roomy ? 13 : 8) }, fitHubLabel(summary.title, frame.hubR)));
  g.appendChild(svg('text', { class: 'dl-hub-label', x: frame.cx, y: frame.cy + (roomy ? 4 : 5) }, texts.messagesCount(summary.messages, !roomy)));
  g.appendChild(svg('text', { class: 'dl-hub-label', x: frame.cx, y: frame.cy + (roomy ? 18 : 17) }, texts.sessionsCount(summary.sessions)));
  if (roomy) {
    g.appendChild(svg('text', { class: 'dl-hub-cue', x: frame.cx, y: frame.cy + 33 }, texts.backShort));
  }
  return g;
}

export function paintDialOverview(
  score: Score,
  frame: DialFrame,
  tint: (p: Project) => string,
  texts: DialPaintTexts,
): { nodes: SVGElement[]; rings: DialProjectRing[]; overflow: Project[]; summary: DialSummary } {
  const flowing = score.projects.filter((p) => p.active);
  const { rings, overflow } = dialProjectRingsOf(flowing, frame);
  const ringByKey = new Map(rings.map((ring) => [ring.key, ring]));
  const projectByKey = new Map(flowing.map((p) => [p.key, p]));
  const { under, hand } = dialGround(score, frame, texts);
  const gold = dialGoldLayer(score, frame, rings);
  const tracks = rings.map((ring) => trackElement(score.axis, frame, ring.r, 'dl-ring-track'));
  const rivers = rings.map((ring) => {
    const p = projectByKey.get(ring.key) as Project;
    const el = svg('path', {
      class: 'dl-ring',
      d: polarRiverPath(p.value, score.axis, frame, ring),
      'data-key': p.key,
    });
    el.style.setProperty('--river', tint(p));
    return el;
  });
  const bridges: SVGElement[] = [];
  for (const b of score.bridges) {
    if (bridges.length >= BRIDGES_DRAWN * 3) break;
    const from = ringByKey.get(b.from), to = ringByKey.get(b.to);
    if (!from || !to) continue;
    const angle = angleOf(score.axis, b.atMs);
    bridges.push(svg('path', { class: 'dl-bridge', d: dialBridgePath(from.r, to.r, angle, frame, b.thread) }));
    const p0 = polar(frame.cx, frame.cy, from.r, angle);
    const p1 = polar(frame.cx, frame.cy, to.r, angle);
    bridges.push(svg('circle', { class: 'dl-bridge-dot', cx: p0.x, cy: p0.y, r: 2 }));
    bridges.push(svg('circle', { class: 'dl-bridge-dot', cx: p1.x, cy: p1.y, r: 2 }));
  }
  const relays = rings.flatMap((ring) => {
    const p = projectByKey.get(ring.key) as Project;
    return p.handoffs.map((r) => svg('path', {
      class: 'dl-relay',
      d: polarDiamondPath(frame.cx, frame.cy, ring.r, angleOf(score.axis, r.atMs), frame.narrow ? 3.2 : 4),
    }));
  });
  const summary = dialSummaryOf(score, undefined, texts.projectName);
  const hub = dialHub(summary, frame, null, texts);
  return {
    nodes: [...under, ...tracks, ...gold.under, ...rivers, ...bridges, ...gold.over, ...relays, ...hand, hub],
    rings,
    overflow,
    summary,
  };
}

export function paintDialFocus(
  score: Score,
  focus: Project,
  lineages: Lineage[],
  frame: DialFrame,
  tint: string,
  texts: DialPaintTexts,
): {
  nodes: SVGElement[];
  rings: DialSessionRing[];
  ringBySessionId: Map<number, DialSessionRing>;
  hiddenSessions: number;
  summary: DialSummary;
} {
  const { axis } = score;
  const { rings, ringBySessionId, hiddenSessions } = dialLineageRingsOf(lineages, frame, axis);
  const { under, hand } = dialGround(score, frame, texts);
  const own = { ...score, pulses: score.pulses.map((p) => ({ ...p, projects: [] })) };
  const gold = dialGoldLayer(own, frame, []);
  const orbitRadii = [...new Set(rings.map((ring) => ring.r))];
  const tracks = orbitRadii.map((r) => trackElement(axis, frame, r, 'dl-ring-track'));
  const launchD = dialLaunchPaths(lineages, ringBySessionId, axis, frame);
  const launches = launchD ? [svg('path', { class: 'dl-launch', d: launchD })] : [];
  for (const el of launches) el.style.setProperty('--river', tint);
  const lines = lineages.flatMap((l) => {
    const ring = ringBySessionId.get(l.sessionId);
    if (!ring) return [];
    const { life, levels } = dialLineagePaths(l, axis, frame, ring.r, ring.half);
    const group = svg('g', { class: 'dl-lineage', 'data-session-id': l.sessionId });
    group.style.setProperty('--river', tint);
    if (life) group.appendChild(svg('path', { class: 'dl-life', d: life }));
    levels.forEach((d, n) => {
      if (d) group.appendChild(svg('path', { class: `dl-work dl-work-${n}`, d }));
    });
    for (const at of l.humanAt) {
      const pt = polar(frame.cx, frame.cy, ring.r, angleOf(axis, at));
      group.appendChild(svg('circle', { class: 'dl-gold', cx: pt.x, cy: pt.y, r: frame.narrow ? 2 : 2.5 }));
    }
    for (const r of l.handoffs) {
      group.appendChild(svg('path', {
        class: 'dl-relay',
        d: polarDiamondPath(frame.cx, frame.cy, ring.r, angleOf(axis, r.atMs), frame.narrow ? 3.8 : 4.6),
      }));
    }
    return [group];
  });
  const summary = dialSummaryOf(score, focus, texts.projectName);
  const hub = dialHub(summary, frame, tint, texts);
  return {
    nodes: [...under, ...tracks, ...gold.under, ...launches, ...lines, ...gold.over, ...hand, hub],
    rings,
    ringBySessionId,
    hiddenSessions,
    summary,
  };
}

export function paintDialCursor(
  axis: Axis,
  frame: DialFrame,
  t: number,
  exchanges: Exchange[],
  lineages: Lineage[],
  ringBySessionId: Map<number, DialSessionRing>,
): SVGElement[] {
  const angle = angleOf(axis, t);
  const p0 = polar(frame.cx, frame.cy, frame.hubR, angle);
  const p1 = polar(frame.cx, frame.cy, frame.outerR + 2, angle);
  const arches = dialExchangePaths(exchanges, lineages, ringBySessionId, angle, frame)
    .map((d) => svg('path', { class: 'dl-arch', d }));
  return [svg('line', { class: 'dl-cursor-line', x1: p0.x, y1: p0.y, x2: p1.x, y2: p1.y }), ...arches];
}
