// @ts-check
/*
 * Odea v2 — network-city-drop-pure.js: a message on its way in the city, as a drop of light as
 * wide as its track: round in front, pointed behind, with a short trail that fades. The track
 * darkens softly around it, then takes its color back.
 *
 * Pure logic: neither DOM nor network.
 */

/**
 * @typedef {{x: number, y: number, z: number}} Point
 * @typedef {{points: number[], alphas: number[]}} Strip triangles, and the opacity of each corner
 */

/** The drop, per width of its track: its body, never shorter than `least`; its trail, per body. */
const BODY = { per: 5, least: 16 }, TRAIL = 1.6;
/** The share of the body its round front takes, and how wide it still is where the trail starts. */
const FRONT = 0.2, NECK = 0.4;
/** How dark the track gets around the drop, and over how many bodies in front of it. */
const SHADE = { most: 0.85, ahead: 1.3 };
const PIECES = 26;

const clamp = (/** @type {number} */ v) => Math.max(0, Math.min(1, v));

/** How long the body of a drop is on a track. @param {number} width */
export const bodyOf = (width) => Math.max(BODY.least, BODY.per * width);

/** How wide a drop is, as a share of its track, at `v` bodies behind its front. @param {number} v */
export function dropWidth(v) {
  if (v < 0 || v > 1 + TRAIL) return 0;
  if (v < FRONT) return Math.sqrt(1 - (1 - v / FRONT) ** 2);
  return v < 1 ? 1 - (1 - NECK) * (v - FRONT) / (1 - FRONT) : NECK * (1 - (v - 1) / TRAIL);
}

/** How bright it is there. @param {number} v */
export const dropLight = (v) => (v < 0 ? 0 : clamp(1 - (v - 0.5) / (0.5 + TRAIL)));

/** How dark the track is there: most along the body, back to nothing on both sides. @param {number} v */
export function shadeAt(v) {
  const t = v < 0 ? clamp(1 + v / SHADE.ahead) : clamp(1 - (v - 1) / TRAIL);
  return SHADE.most * t * t * (3 - 2 * t);
}

/**
 * A strip along a way, of a width and an opacity that change. Lying flat, or crossed so that it
 * reads from any side.
 * @param {Point[]} way @param {number} from @param {number} to distances along it
 * @param {(s: number) => number} widthAt @param {(s: number) => number} alphaAt @param {boolean} crossed
 * @returns {Strip}
 */
function strip(way, from, to, widthAt, alphaAt, crossed) {
  /** @type {Strip} */ const out = { points: [], alphas: [] };
  /** @type {{p: Point, side: Point, a: number}[]} */ const cuts = [];
  // read in the order of the way, whichever way the message goes: it bends with every corner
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
        const upright = c.side.y === 0;   // on a vertical way both strips stand, square to each other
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

function ring(/** @type {Point} */ at, /** @type {number} */ from, /** @type {number} */ to, /** @type {number} */ a, b = a) {
  const out = /** @type {Strip} */ ({ points: [], alphas: [] }), sides = 28;
  const corner = (/** @type {number} */ i, /** @type {number} */ r, /** @type {number} */ alpha) => {
    out.points.push(at.x + Math.cos(i * 2 * Math.PI / sides) * r, at.y + HELD.lift, at.z + Math.sin(i * 2 * Math.PI / sides) * r);
    out.alphas.push(alpha);
  };
  for (let i = 0; i < sides; i++) {
    corner(i, from, a); corner(i, to, b); corner(i + 1, to, b);
    if (from) { corner(i, from, a); corner(i + 1, to, b); corner(i + 1, from, a); }
  }
  return out;
}

/** @param {Point} at a round, which stays seen @param {number} pulse 0 to 1 */
export function heldOf(at, pulse) {
  return {
    hole: ring(at, 0, HELD.hole, 0.9),
    crown: ring(at, HELD.inner, HELD.outer + (HELD.most - HELD.outer) * pulse, 0.45 + 0.5 * pulse, 0),
    heart: ring(at, 0, HELD.heart, 1),
  };
}

/**
 * The drop of a message and the shade around it.
 * @param {Point[]} way @param {number} head where its front is, as a share of the way
 * @param {1|-1} heading 1 towards the end of the way, -1 back to its start
 * @param {number} width of its track @param {boolean} [crossed] for a way in the air
 * @returns {{drop: Strip, shade: Strip}|null}
 */
export function dropOf(way, head, heading, width, crossed = false) {
  if (way.length < 2) return null;
  const whole = way.slice(1).reduce((sum, q, k) => sum + Math.hypot(q.x - way[k].x, q.y - way[k].y, q.z - way[k].z), 0);
  if (!(whole > 0)) return null;
  // a short way makes a short drop
  const body = Math.min(bodyOf(width), whole / 3), front = clamp(head) * whole;
  const behind = (/** @type {number} */ s) => (front - s) * heading / body;
  const within = (/** @type {number} */ v) => Math.max(0, Math.min(whole, front - heading * v * body));
  return {
    drop: strip(way, within(0), within(1 + TRAIL), (s) => width * dropWidth(behind(s)), (s) => dropLight(behind(s)), crossed),
    shade: strip(way, within(-SHADE.ahead), within(1 + TRAIL), () => width, (s) => shadeAt(behind(s)), crossed),
  };
}
