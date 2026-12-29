import { RIBBON_Y, archPath, diamondPath, goldOf, lanesOf, launchPaths, lineagePaths, riverPath, rowsOf, ticksOf, xOf } from './network-partition-pure.ts';
import type { Frame, Lane, Row } from './network-partition-pure.ts';
import type { Exchange, Lineage, Project, Score } from './network-temporal-pure.ts';

export type PaintTexts = { tick: (atMs: number, day: boolean) => string; now: string; alone: (messages: number) => string };

const NS = 'http://www.w3.org/2000/svg';
const ALONE_ROOM = 170;
export const BRIDGES_DRAWN = 16;
const HOUR_ROOM = 52, DAY_ROOM = 64;

export function svg(tag: string, attrs: Record<string, string | number>, text?: string): SVGElement {
  const el = document.createElementNS(NS, tag) as SVGElement;
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
  if (text !== undefined) el.textContent = text;
  return el;
}

// Returns what the rivers cover, and the hours, which stay in view when they scroll.
function ground(score: Score, frame: Frame, height: number, texts: PaintTexts): { under: SVGElement[]; hours: SVGElement[] } {
  const { axis } = score, out = [], hours = [];
  for (const a of score.alone) {
    const x = xOf(axis, frame, a.startMs), wide = xOf(axis, frame, a.endMs) - x;
    out.push(svg('rect', { class: 'pt-alone', x, y: 0, width: Math.max(0, wide), height }));
    if (wide >= ALONE_ROOM) out.push(svg('text', { class: 'pt-alone-text', x: x + wide / 2, y: 11 }, texts.alone(a.messages)));
  }
  const nowX = xOf(axis, frame, axis.nowMs);
  for (const t of ticksOf(axis, frame)) {
    const x = xOf(axis, frame, t.atMs);
    out.push(svg('line', { class: t.day ? 'pt-tick pt-day' : 'pt-tick', x1: x, x2: x, y1: 16, y2: height }));
    if (nowX - x > (t.day ? DAY_ROOM : HOUR_ROOM)) hours.push(svg('text', { class: 'pt-hour', x, y: 12 }, texts.tick(t.atMs, t.day)));
  }
  out.push(svg('line', { class: 'pt-now', x1: nowX, x2: nowX, y1: 16, y2: height }));
  hours.push(svg('text', { class: 'pt-now-text', x: frame.right + 8, y: 12 }, texts.now));
  return { under: out, hours };
}

function gold(score: Score, frame: Frame, lanes: Lane[]): { under: SVGElement[]; over: SVGElement[] } {
  const { ribbon, drops, dots } = goldOf(score.pulses, score.axis, frame, lanes);
  const wide = Math.max(1.5, Math.min(5, ((frame.right - frame.left) / score.axis.count) * 0.55));
  const bars = ribbon.map(({ x, half }) => `M${x - wide / 2} ${RIBBON_Y - half}h${wide}v${half * 2}h${-wide}Z`).join('');
  return {
    under: [svg('line', { class: 'pt-ribbon-line', x1: frame.left, x2: frame.right, y1: RIBBON_Y, y2: RIBBON_Y }),
      svg('path', { class: 'pt-drops', d: drops })],
    over: [svg('path', { class: 'pt-ribbon', d: bars }),
      ...dots.map((d) => svg('circle', { class: 'pt-gold', cx: d.x, cy: d.y, r: frame.narrow ? 1.6 : 2.2 }))],
  };
}

export function paintRivers(
  score: Score,
  frame: Frame,
  room: number,
  tint: (p: Project) => string,
  texts: PaintTexts,
): { nodes: SVGElement[]; hours: SVGElement[]; lanes: Lane[]; height: number } {
  const flowing = score.projects.filter((p) => p.active);
  const { lanes, height } = lanesOf(flowing, frame, room);
  const laneOf = new Map(lanes.map((l) => [l.key, l]));
  const { under, over } = gold(score, frame, lanes);
  const rivers = flowing.map((p, i) => {
    const el = svg('path', { class: 'pt-river', d: riverPath(p.value, score.axis, frame, lanes[i]), 'data-key': p.key });
    el.style.setProperty('--river', tint(p));
    return el;
  });
  const bridges = score.bridges.flatMap((b) => {
    const from = laneOf.get(b.from), to = laneOf.get(b.to);
    return from && to ? [svg('path', { class: 'pt-bridge', d: archPath(xOf(score.axis, frame, b.atMs), from.y, to.y, frame) })] : [];
  }).slice(0, BRIDGES_DRAWN);
  const relays = flowing.flatMap((p, i) => p.handoffs.map((r) =>
    svg('path', { class: 'pt-relay', d: diamondPath(xOf(score.axis, frame, r.atMs), lanes[i].y, 4) })));
  const back = ground(score, frame, height, texts);
  return { nodes: [...back.under, ...under, ...rivers, ...bridges, ...over, ...relays], hours: back.hours, lanes, height };
}

export function paintLineages(
  score: Score,
  lineages: Lineage[],
  frame: Frame,
  room: number,
  tint: string,
  texts: PaintTexts,
): { nodes: SVGElement[]; hours: SVGElement[]; rows: Row[]; height: number } {
  const { axis } = score, { rows, height } = rowsOf(lineages, frame, room);
  const own = { ...score, pulses: score.pulses.map((p) => ({ ...p, projects: [] })) };
  const { under, over } = gold(own, frame, []);
  const launches = svg('path', { class: 'pt-launch', d: launchPaths(lineages, rows, axis, frame) });
  launches.style.setProperty('--river', tint);
  const lines = lineages.flatMap((l, i) => {
    const y = rows[i].y, { life, levels } = lineagePaths(l, axis, frame, y);
    const els = [svg('path', { class: 'pt-life', d: life }), ...levels.map((d, n) => svg('path', { class: `pt-work pt-work-${n}`, d }))];
    for (const el of els) el.style.setProperty('--river', tint);
    return [...els, ...l.humanAt.map((at) => svg('circle', { class: 'pt-gold', cx: xOf(axis, frame, at), cy: y, r: 2.4 })),
      ...l.handoffs.map((r) => svg('path', { class: 'pt-relay', d: diamondPath(xOf(axis, frame, r.atMs), y, 5) }))];
  });
  const back = ground(score, frame, height, texts);
  return { nodes: [...back.under, ...under, launches, ...lines, ...over], hours: back.hours, rows, height };
}

export function paintArches(exchanges: Exchange[], rows: Row[], x: number, frame: Frame): SVGElement[] {
  const yOf = new Map(rows.map((r) => [r.id, r.y]));
  return exchanges.flatMap((e) => {
    const from = yOf.get(e.from), to = yOf.get(e.to);
    return from === undefined || to === undefined ? [] : [svg('path', { class: 'pt-arch', d: archPath(x, from, to, frame) })];
  });
}
