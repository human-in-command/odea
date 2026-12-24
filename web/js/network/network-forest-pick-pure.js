// @ts-check

import { pickNearest } from './network-forest-look-pure.js';

/**
 * @typedef {{ id: string | null, x: number, y: number, w: number, h: number }} NameBox
 * @typedef {{ id: string, points: { x: number, y: number }[] }} Line
 * @typedef {{ id: string, x: number, y: number }} Dot
 * @typedef {{ kind: 'name' | 'head' | 'line' | 'column', id: string | null }} Target
 */

export const LINE_REACH = 6;
export const HEAD_REACH = 13;
const NAME_MARGIN = 2;

/**
 * @param {{ names: NameBox[], heads?: Dot[], lines: Line[], columns: Dot[] }} targets the names on screen, the heads (the badges above the columns), the lines of the discussions and the columns
 * @param {number} x the pixel, from the left of the view
 * @param {number} y the pixel, from the top of the view
 * @param {number} radius the reach of a column
 * @returns {Target | null} what a click picks: a name first, then a head within thirteen pixels, then a line within six, then the nearest column
 */
export function pickTarget(targets, x, y, radius) {
  const name = targets.names.find((b) => x >= b.x - NAME_MARGIN && x <= b.x + b.w + NAME_MARGIN
    && y >= b.y - NAME_MARGIN && y <= b.y + b.h + NAME_MARGIN);
  if (name) return { kind: 'name', id: name.id };
  const head = pickNearest(targets.heads ?? [], x, y, HEAD_REACH);
  if (head !== null) return { kind: 'head', id: head };
  /** @type {string | null} */
  let line = null;
  let reach = LINE_REACH;
  for (const l of targets.lines) {
    for (let i = 0; i + 1 < l.points.length; i++) {
      const d = distanceToSegment(l.points[i], l.points[i + 1], x, y);
      if (d < reach) {
        reach = d;
        line = l.id;
      }
    }
  }
  if (line !== null) return { kind: 'line', id: line };
  const column = pickNearest(targets.columns, x, y, radius);
  return column === null ? null : { kind: 'column', id: column };
}

/**
 * @param {{ x: number, y: number }} a
 * @param {{ x: number, y: number }} b
 * @param {number} x
 * @param {number} y
 * @returns {number} the distance from the pixel to the segment
 */
function distanceToSegment(a, b, x, y) {
  const dx = b.x - a.x, dy = b.y - a.y;
  const t = Math.min(1, Math.max(0, ((x - a.x) * dx + (y - a.y) * dy) / (dx * dx + dy * dy || 1)));
  return Math.hypot(a.x + dx * t - x, a.y + dy * t - y);
}
