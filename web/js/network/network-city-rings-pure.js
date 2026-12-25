// @ts-check

export const RING = { wrote: 17, silent: 9 };
const APART = 44, RISE = 36;
// Only move a ring when another session wrote CLEARLY times more.
const CLEARLY = 1.5;

/**
 * @typedef {{x: number, z: number}} At
 * @typedef {{x: number, y: number, z: number}} Point
 * @typedef {{on: string, level: number, x: number, z: number}} Ring
 */

/**
 * @param {string[]} ends @param {Map<string, number>} wrote
 * @param {string} [last]
 */
export function towerOfRing(ends, wrote, last) {
  const said = (/** @type {string} */ id) => wrote.get(id) || 0;
  const most = [...ends].sort((a, b) => said(b) - said(a) || (a < b ? -1 : 1))[0];
  return last && ends.includes(last) && said(most) <= CLEARLY * said(last) ? last : most;
}

/**
 * @param {{id: string, ends: string[], wrote: Map<string, number>}[]} threads
 * @param {(At & {id: string})[]} towers @param {Map<string, Ring>} [kept]
 * @returns {Map<string, Ring>}
 */
export function placeRings(threads, towers, kept = new Map()) {
  const place = new Map(towers.map((t) => [t.id, t]));
  /** @type {Map<string, Ring>} */ const out = new Map();
  const asked = threads.flatMap(({ id, ends, wrote }) => {
    const on = towerOfRing(ends.filter((e) => place.has(e)), wrote, kept.get(id)?.on), tower = place.get(on);
    return tower ? [{ id, on, x: tower.x, z: tower.z, last: kept.get(id)?.on === on ? kept.get(id)?.level : undefined }] : [];
  });
  asked.sort((a, b) => (a.last ?? Infinity) - (b.last ?? Infinity) || (a.id < b.id ? -1 : 1));
  for (const { id, on, x, z, last } of asked) {
    const free = (/** @type {number} */ level) => [...out.values()].every((o) => o.level !== level || Math.hypot(o.x - x, o.z - z) >= APART);
    let level = last ?? 0;
    if (!free(level)) for (level = 0; !free(level); level++);
    out.set(id, { on, level, x, z });
  }
  return out;
}

/** Ring height. @param {Ring} ring */
export const riseOf = (ring) => ring.level * RISE;

const PIECES = 32;

/**
 * @param {Point} a @param {Point} b @returns {Point[]}
 */
export function archOf(a, b) {
  const out = 0.45, fall = 0.6; // cubic Bezier handle fractions: horizontal departure, vertical fall
  return Array.from({ length: PIECES + 1 }, (_, i) => {
    const t = i / PIECES, u = 1 - t, k0 = u * u * u, k1 = 3 * u * u * t, k2 = 3 * u * t * t, k3 = t * t * t;
    const mix = (/** @type {number} */ p, /** @type {number} */ q) => k0 * p + k1 * (p + (q - p) * out) + (k2 + k3) * q;
    return { x: mix(a.x, b.x), y: (k0 + k1) * a.y + k2 * (b.y + (a.y - b.y) * fall) + k3 * b.y, z: mix(a.z, b.z) };
  });
}

/**
 * @param {Point[]} points @param {number} half
 */
export function crossedRibbon(points, half) {
  /** @type {number[]} */ const out = [];
  const a = points[0], b = points[points.length - 1], d = Math.hypot(b.x - a.x, b.z - a.z);
  const side = d > 1e-3 ? { x: -(b.z - a.z) / d * half, z: (b.x - a.x) / d * half } : { x: half, z: 0 };
  // Near-vertical wire has no horizontal span; rotate second ribbon horizontally instead.
  const other = d > half * 8 ? [0, half, 0] : [side.z, 0, -side.x];
  for (let i = 1; i < points.length; i++) {
    const p = points[i - 1], q = points[i];
    for (const [x, y, z] of [[side.x, 0, side.z], other]) {
      const p0 = [p.x + x, p.y + y, p.z + z], p1 = [p.x - x, p.y - y, p.z - z], q0 = [q.x + x, q.y + y, q.z + z], q1 = [q.x - x, q.y - y, q.z - z];
      out.push(...p0, ...p1, ...q0, ...q0, ...p1, ...q1);
    }
  }
  return out;
}
