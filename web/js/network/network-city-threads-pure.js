// @ts-check
/*
 * Odea v2 — network-city-threads-pure.js: the threads of the city, which lie on the ground: a
 * flat ring where the thread stands, a straight line to the foot of each participant, a
 * message as a lit piece of that line. Which threads show, their flat triangles, and what a
 * gesture picks on screen.
 *
 * Pure logic: neither DOM nor network.
 */

/** How high above the ground lines and rings lie (over streets and bases), and messages. */
export const THREAD_LIFT = 1.3;
export const MESSAGE_LIFT = 1.7;
/** The share of its line a message lights, at least. */
export const MESSAGE_SHARE = 0.14;
const DASH = { on: 6, off: 4 };
const WIDTH_STEP = 1.15;

/** @typedef {{x: number, z: number}} At */

/**
 * The threads whose participants stand in more than one project.
 * @param {{thread: string, repo: string|null|undefined}[]} lines one per participant
 */
export function crossingThreads(lines) {
  /** @type {Map<string, string>} */ const first = new Map();
  /** @type {Set<string>} */ const crossing = new Set();
  for (const { thread, repo } of lines) {
    if (!repo) continue;
    const seen = first.get(thread);
    if (seen === undefined) first.set(thread, repo);
    else if (seen !== repo) crossing.add(thread);
  }
  return crossing;
}

/**
 * From afar only the threads a human writes in, the active and the cross-project ones show;
 * the others on approach, when the pointer picks them or what they join, and while a message
 * passes.
 */
export function threadShown({ human = false, active = false, crossing = false, close = false, picked = false,
  passing = false } = {}) {
  return human || active || crossing || close || picked || passing;
}

/**
 * The least width of a line, in scene units: about `px` on screen at the distance of the
 * view, where `unit` is the scene units one px covers. By steps, so that lines are not redrawn
 * while the camera turns.
 * @param {number} unit
 */
export function leastWidth(unit, px = 1.3) {
  if (!(unit > 0)) return 0;
  return px * Math.pow(WIDTH_STEP, Math.round(Math.log(unit) / Math.log(WIDTH_STEP)));
}

/**
 * The flat triangles of a line from `a` to `b`, whole or dashed.
 * @param {At} a @param {At} b @param {number} width @param {number} y
 */
export function groundLine(a, b, width, y, dashed = false) {
  const dx = b.x - a.x, dz = b.z - a.z, d = Math.hypot(dx, dz);
  if (!(d > 0)) return [];
  const sx = -dz / d * width / 2, sz = dx / d * width / 2;
  /** @type {number[]} */ const out = [];
  const step = dashed ? DASH.on + DASH.off : d;
  for (let from = 0; from < d; from += step) {
    const t0 = from / d, t1 = Math.min(d, from + (dashed ? DASH.on : d)) / d;
    const x0 = a.x + dx * t0, z0 = a.z + dz * t0, x1 = a.x + dx * t1, z1 = a.z + dz * t1;
    out.push(x0 + sx, y, z0 + sz, x0 - sx, y, z0 - sz, x1 + sx, y, z1 + sz,
      x1 + sx, y, z1 + sz, x0 - sx, y, z0 - sz, x1 - sx, y, z1 - sz);
  }
  return out;
}

/**
 * The radius of a ring that stays clear of its neighbors, never under `least`.
 * @param {At} at @param {At[]} others @param {number} wanted @param {number} least
 */
export function fittedRadius(at, others, wanted, least) {
  let near = Infinity;
  for (const o of others) if (o !== at) near = Math.min(near, Math.hypot(o.x - at.x, o.z - at.z));
  return Math.max(least, Math.min(wanted, near / 2 - 0.5));
}

/**
 * The flat triangles of a ring around `at`, hollow up to `hollow` of its radius.
 * @param {At} at @param {number} radius @param {number} y
 */
export function groundRing(at, radius, y, hollow = 0.62, pieces = 24) {
  /** @type {number[]} */ const out = [];
  const point = (/** @type {number} */ i, /** @type {number} */ r) => [
    at.x + Math.cos(i * 2 * Math.PI / pieces) * r, y, at.z + Math.sin(i * 2 * Math.PI / pieces) * r];
  const inner = radius * hollow;
  for (let i = 0; i < pieces; i++) {
    out.push(...point(i, radius), ...point(i, inner), ...point(i + 1, radius),
      ...point(i + 1, radius), ...point(i, inner), ...point(i + 1, inner));
  }
  return out;
}

/**
 * The part of its line a message lights: from its tail to its head, as shares of the line,
 * never shorter than `MESSAGE_SHARE`.
 * @param {number} head @param {number} tail
 * @returns {[number, number]}
 */
export function messageSpan(head, tail) {
  const clamp = (/** @type {number} */ v) => Math.max(0, Math.min(1, v));
  const back = tail > head ? 1 : -1;
  const end = Math.abs(head - tail) < MESSAGE_SHARE ? head + back * MESSAGE_SHARE : tail;
  return [clamp(end), clamp(head)];
}

/**
 * How far a point of the screen is from a segment of the screen.
 * @param {number} px @param {number} py @param {number} ax @param {number} ay
 * @param {number} bx @param {number} by
 */
export function distanceToSegment(px, py, ax, ay, bx, by) {
  const dx = bx - ax, dy = by - ay, l = dx * dx + dy * dy;
  const t = l ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / l)) : 0;
  return Math.hypot(px - ax - dx * t, py - ay - dy * t);
}

/**
 * What a gesture takes first: a name, drawn over everything, so that what is read under the
 * pointer is what opens; then a column, a ring and a line.
 */
export const PICK = { name: 0, column: 1, ring: 2, line: 3 };

/**
 * The target of a gesture among what lies under the pointer: by kind (`PICK`), and within a
 * kind the closest miss, then the closest to the camera.
 * @template {{kind: number, miss: number, depth?: number}} T
 * @param {T[]} hits
 * @returns {T|null}
 */
export function firstHit(hits) {
  return hits.slice().sort((a, b) => a.kind - b.kind || a.miss - b.miss
    || (a.depth || 0) - (b.depth || 0))[0] || null;
}
