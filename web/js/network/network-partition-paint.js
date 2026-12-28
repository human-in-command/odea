import { RIBBON_Y, archPath, diamondPath, goldOf, lanesOf, launchPaths, lineagePaths, riverPath, rowsOf, ticksOf, xOf } from './network-partition-pure.ts';

/** @typedef {import('./network-temporal-pure.ts').Axis} Axis */
/** @typedef {import('./network-temporal-pure.ts').Score} Score */
/** @typedef {import('./network-temporal-pure.ts').Lineage} Lineage */
/** @typedef {import('./network-partition-pure.ts').Frame} Frame */
/** @typedef {import('./network-partition-pure.ts').Lane} Lane */
/** @typedef {import('./network-partition-pure.ts').Row} Row */
/** @typedef {{ tick: (atMs: number, day: boolean) => string, now: string, alone: (messages: number) => string }} PaintTexts */

const NS = 'http://www.w3.org/2000/svg';
const ALONE_ROOM = 170;
export const BRIDGES_DRAWN = 16;
const HOUR_ROOM = 52, DAY_ROOM = 64;

/**
 * @param {string} tag
 * @param {Record<string, string | number>} attrs
 * @param {string} [text]
 * @returns {SVGElement}
 */
export function svg(tag, attrs, text) {
  const el = /** @type {SVGElement} */ (document.createElementNS(NS, tag));
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
  if (text !== undefined) el.textContent = text;
  return el;
}

/**
 * @param {Score} score @param {Frame} frame @param {number} height @param {PaintTexts} texts
 * @returns {{ under: SVGElement[], hours: SVGElement[] }} what the rivers cover, and the hours, which stay in view when they scroll
 */
function ground(score, frame, height, texts) {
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

/**
 * @param {Score} score @param {Frame} frame @param {Lane[]} lanes
 * @returns {{ under: SVGElement[], over: SVGElement[] }}
 */
function gold(score, frame, lanes) {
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

/**
 * @param {Score} score @param {Frame} frame @param {number} room
 * @param {(p: import('./network-temporal-pure.ts').Project) => string} tint @param {PaintTexts} texts
 * @returns {{ nodes: SVGElement[], hours: SVGElement[], lanes: Lane[], height: number }}
 */
export function paintRivers(score, frame, room, tint, texts) {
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

/**
 * @param {Score} score @param {Lineage[]} lineages @param {Frame} frame @param {number} room @param {string} tint
 * @param {PaintTexts} texts
 * @returns {{ nodes: SVGElement[], hours: SVGElement[], rows: Row[], height: number }}
 */
export function paintLineages(score, lineages, frame, room, tint, texts) {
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

/**
 * @param {import('./network-temporal-pure.ts').Exchange[]} exchanges @param {Row[]} rows @param {number} x @param {Frame} frame
 * @returns {SVGElement[]} an arch for each exchange of the instant
 */
export function paintArches(exchanges, rows, x, frame) {
  const yOf = new Map(rows.map((r) => [r.id, r.y]));
  return exchanges.flatMap((e) => {
    const from = yOf.get(e.from), to = yOf.get(e.to);
    return from === undefined || to === undefined ? [] : [svg('path', { class: 'pt-arch', d: archPath(x, from, to, frame) })];
  });
}
