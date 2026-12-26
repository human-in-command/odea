// @ts-check

/**
 * @typedef {{x: number, y: number, z: number}} Point
 * @typedef {{points: number[], alphas: number[]}} Strip
 */

const BODY = { per: 5, least: 16 }, TRAIL = 1.6;
const FRONT = 0.2, NECK = 0.4;
const SHADE = { most: 0.85, ahead: 1.3 };
const PIECES = 26;

const clamp = (/** @type {number} */ v) => Math.max(0, Math.min(1, v));

/** Body length. @param {number} width */
export const bodyOf = (width) => Math.max(BODY.least, BODY.per * width);

/** Drop width. @param {number} v */
export function dropWidth(v) {
  if (v < 0 || v > 1 + TRAIL) return 0;
  if (v < FRONT) return Math.sqrt(1 - (1 - v / FRONT) ** 2);
  return v < 1 ? 1 - (1 - NECK) * (v - FRONT) / (1 - FRONT) : NECK * (1 - (v - 1) / TRAIL);
}

/** Drop light. @param {number} v */
export const dropLight = (v) => (v < 0 ? 0 : clamp(1 - (v - 0.5) / (0.5 + TRAIL)));

/** Track shade. @param {number} v */
export function shadeAt(v) {
  const t = v < 0 ? clamp(1 + v / SHADE.ahead) : clamp(1 - (v - 1) / TRAIL);
  return SHADE.most * t * t * (3 - 2 * t);
}

/**
 * @param {Point[]} way @param {number} from @param {number} to
 * @param {(s: number) => number} widthAt @param {(s: number) => number} alphaAt @param {boolean} crossed
 * @returns {Strip}
 */
function strip(way, from, to, widthAt, alphaAt, crossed) {
  /** @type {Strip} */ const out = { points: [], alphas: [] };
  /** @type {{p: Point, side: Point, a: number}[]} */ const cuts = [];
  // Walk way in forward order regardless of travel direction so corners bend cleanly.
  const start = Math.min(from, to), end = Math.max(from, to);
  let done = 0, i = 1;
  const pieces = way.slice(1).map((q, k) => Math.hypot(q.x - way[k].x, q.y - way[k].y, q.z - way[k].z));
  for (let k = 0; k <= PIECES; k++) {
    const s = start + (end - start) * k / PIECES;
    while (i < pieces.length && s > done + pieces[i - 1]) done += pieces[i++ - 1];
    const a = way[i - 1], b = way[i], long = pieces[i - 1] || 1, t = (s - done) / long, flat = Math.hypot(b.x - a.x, b.z - a.z);
    const half = widthAt(s) / 2;
    cuts.push({ p: { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t, z: a.z + (b.z - a.z) * t }, a: alphaAt(s),
      side: flat > 1e-3 ? { x: -(b.z - a.z) / flat * half, y: half, z: (b.x - a.x) / flat * half } : { x: half, y: 0, z: half } });
  }
  for (let k = 1; k < cuts.length; k++) {
    const [m, n] = [cuts[k - 1], cuts[k]];
    for (const way of crossed ? [0, 1] : [0]) {
      const edge = (/** @type {typeof m} */ c, /** @type {number} */ sign) => {
        const upright = c.side.y === 0; // vertical way: both crossed strips stand perpendicular to each other
        const d = way ? (upright ? { x: 0, y: 0, z: c.side.z } : { x: 0, y: c.side.y, z: 0 }) : { x: c.side.x, y: 0, z: upright ? 0 : c.side.z };
        return [c.p.x + sign * d.x, c.p.y + sign * d.y, c.p.z + sign * d.z];
      };
      out.points.push(...edge(m, 1), ...edge(m, -1), ...edge(n, 1), ...edge(n, 1), ...edge(m, -1), ...edge(n, -1));
      out.alphas.push(m.a, m.a, n.a, n.a, m.a, n.a);
    }
  }
  return out;
}

const HELD = { hole: 6.7, heart: 4.9, inner: 10.4, outer: 17, most: 23, lift: 0.3 };
export const CIRCUIT_HELD = { hole: 3.0, heart: 2.1, inner: 4.8, outer: 8.6, most: 12.2, lift: 0.3 };

function ring(/** @type {Point} */ at, /** @type {number} */ from, /** @type {number} */ to, /** @type {number} */ a, b = a, lift = HELD.lift, sides = 28) {
  const out = /** @type {Strip} */ ({ points: [], alphas: [] });
  const corner = (/** @type {number} */ i, /** @type {number} */ r, /** @type {number} */ alpha) => {
    out.points.push(at.x + Math.cos(i * 2 * Math.PI / sides) * r, at.y + lift, at.z + Math.sin(i * 2 * Math.PI / sides) * r);
    out.alphas.push(alpha);
  };
  for (let i = 0; i < sides; i++) {
    corner(i, from, a); corner(i, to, b); corner(i + 1, to, b);
    if (from) { corner(i, from, a); corner(i + 1, to, b); corner(i + 1, from, a); }
  }
  return out;
}

/** @param {Point} at @param {number} pulse @param {typeof HELD} [spec] @param {number} [sides] */
export function heldOf(at, pulse, spec = HELD, sides = 28) {
  return {
    hole: ring(at, 0, spec.hole, 0.9, 0.9, spec.lift, sides),
    crown: ring(at, spec.inner, spec.outer + (spec.most - spec.outer) * pulse, 0.45 + 0.5 * pulse, 0, spec.lift, sides),
    heart: ring(at, 0, spec.heart, 1, 1, spec.lift, sides),
  };
}

/**
 * @param {Point[]} way @param {number} head
 * @param {1|-1} heading
 * @param {number} width @param {boolean} [crossed]
 * @returns {{drop: Strip, shade: Strip}|null}
 */
export function dropOf(way, head, heading, width, crossed = false) {
  if (way.length < 2) return null;
  const whole = way.slice(1).reduce((sum, q, k) => sum + Math.hypot(q.x - way[k].x, q.y - way[k].y, q.z - way[k].z), 0);
  if (!(whole > 0)) return null;
  // Clamp drop body to 1/3 of short paths.
  const body = Math.min(bodyOf(width), whole / 3), front = clamp(head) * whole;
  const behind = (/** @type {number} */ s) => (front - s) * heading / body;
  const within = (/** @type {number} */ v) => Math.max(0, Math.min(whole, front - heading * v * body));
  return {
    drop: strip(way, within(0), within(1 + TRAIL), (s) => width * dropWidth(behind(s)), (s) => dropLight(behind(s)), crossed),
    shade: strip(way, within(-SHADE.ahead), within(1 + TRAIL), () => width, (s) => shadeAt(behind(s)), crossed),
  };
}
