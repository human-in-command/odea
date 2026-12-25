// @ts-check

/**
 * @typedef {{ x1: number, y1: number, x2: number, y2: number, ends: string[] }} Segment
 * @typedef {{ lx: number, lz: number }} Place
 * @typedef {{ rootCount: number, streamCount: number }} Shape
 */

export const CROSSING_COST = 120;
// Hysteresis threshold prevents settled sessions from shifting for minor layout gains.
export const IMPROVEMENT_THRESHOLD = 0.25;
export const GLIDE_MS = 900;

/**
 * @param {number} ax
 * @param {number} ay
 * @param {number} bx
 * @param {number} by
 * @param {number} cx
 * @param {number} cy
 * @returns {number}
 */
function side(ax, ay, bx, by, cx, cy) {
  return Math.sign((bx - ax) * (cy - ay) - (by - ay) * (cx - ax));
}

/**
 * @param {Segment} a
 * @param {Segment} b
 * @returns {boolean}
 */
export function segmentsCross(a, b) {
  if (a.ends.some((e) => b.ends.includes(e))) return false;
  if (Math.max(a.x1, a.x2) < Math.min(b.x1, b.x2) || Math.max(b.x1, b.x2) < Math.min(a.x1, a.x2)) return false;
  if (Math.max(a.y1, a.y2) < Math.min(b.y1, b.y2) || Math.max(b.y1, b.y2) < Math.min(a.y1, a.y2)) return false;
  return side(a.x1, a.y1, a.x2, a.y2, b.x1, b.y1) !== side(a.x1, a.y1, a.x2, a.y2, b.x2, b.y2)
    && side(b.x1, b.y1, b.x2, b.y2, a.x1, a.y1) !== side(b.x1, b.y1, b.x2, b.y2, a.x2, a.y2);
}

/**
 * @param {Segment[]} lines
 * @returns {{ crosses: number, length: number }}
 */
export function measureLines(lines) {
  let crosses = 0, length = 0;
  for (let i = 0; i < lines.length; i++) {
    length += Math.hypot(lines[i].x2 - lines[i].x1, lines[i].y2 - lines[i].y1);
    for (let j = i + 1; j < lines.length; j++) if (segmentsCross(lines[i], lines[j])) crosses++;
  }
  return { crosses, length };
}

/**
 * @param {{ crosses: number, length: number }} measure
 * @returns {number}
 */
export function layoutCost(measure) {
  return measure.crosses * CROSSING_COST + measure.length;
}

/**
 * @param {number} oldCost
 * @param {number} newCost
 * @returns {number}
 */
export function improvement(oldCost, newCost) {
  return oldCost > 0 ? (oldCost - newCost) / oldCost : 0;
}

/**
 * @param {{ previous: Shape|null, next: Shape, oldCost: number, newCost: number, forceCold?: boolean }} input
 * @returns {{ glide: boolean, reason: 'cold'|'topology'|'improvement'|'stationary' }}
 */
export function decideGlide({ previous, next, oldCost, newCost, forceCold = false }) {
  if (!previous || forceCold) return { glide: true, reason: 'cold' };
  if (previous.rootCount !== next.rootCount || previous.streamCount !== next.streamCount) return { glide: true, reason: 'topology' };
  if (improvement(oldCost, newCost) >= IMPROVEMENT_THRESHOLD) return { glide: true, reason: 'improvement' };
  return { glide: false, reason: 'stationary' };
}

/**
 * @param {Map<number, Place>} previous
 * @param {Map<number, Place>} next
 * @param {boolean} glide
 * @returns {Map<number, Place>}
 */
export function anchoredPlaces(previous, next, glide) {
  if (glide) return new Map(next);
  /** @type {Map<number, Place>} */
  const out = new Map();
  for (const [id, place] of next) out.set(id, previous.get(id) || place);
  return out;
}

/**
 * @param {Map<number, Place>} previous
 * @param {Map<number, Place>} next
 * @returns {{ maxDisplacement: number, moved: number }}
 */
export function displacement(previous, next) {
  let maxDisplacement = 0, moved = 0;
  for (const [id, place] of next) {
    const was = previous.get(id);
    if (!was) continue;
    const d = Math.hypot(place.lx - was.lx, place.lz - was.lz);
    if (d > maxDisplacement) maxDisplacement = d;
    if (d > 1) moved++;
  }
  return { maxDisplacement, moved };
}
