// @ts-check
/*
 * Odea v2 — network-city-rings-pure.js: the golden rings of the city. A thread the human takes part
 * in hangs over the towers instead of lying on the ground: a ring straight above the session that
 * wrote the most in it, an arch from the human to it, a straight wire from it to each session.
 *
 * Pure logic: neither DOM nor network.
 */

/** The radius of a ring: the human wrote there over the period, or not. */
export const RING = { wrote: 17, silent: 9 };
/** How far apart two rings of a same height hang, center to center, and the height between two. */
const APART = 44, RISE = 36;
/** A ring leaves its tower only for a session that wrote this many times more. */
const CLEARLY = 1.5;

/**
 * @typedef {{x: number, z: number}} At
 * @typedef {{x: number, y: number, z: number}} Point
 * @typedef {{on: string, level: number, x: number, z: number}} Ring over the tower `on`, from level 0
 */

/**
 * Which tower a ring hangs over: that of the session that wrote the most; the last one as long as
 * no other wrote clearly more.
 * @param {string[]} ends the sessions of the thread that have a tower @param {Map<string, number>} wrote
 * @param {string} [last]
 */
export function towerOfRing(ends, wrote, last) {
  const said = (/** @type {string} */ id) => wrote.get(id) || 0;
  const most = [...ends].sort((a, b) => said(b) - said(a) || (a < b ? -1 : 1))[0];
  return last && ends.includes(last) && said(most) <= CLEARLY * said(last) ? last : most;
}

/**
 * Where the rings hang. Two that would touch take two heights; a ring already hung over its
 * tower keeps its own.
 * @param {{id: string, ends: string[], wrote: Map<string, number>}[]} threads
 * @param {(At & {id: string})[]} towers @param {Map<string, Ring>} [kept] the last places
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

/** How high a ring hangs over the lowest. @param {Ring} ring */
export const riseOf = (ring) => ring.level * RISE;

/** The pieces of a curve. */
const PIECES = 32;

/**
 * The arch of the human: leaves `a` level and falls on `b`.
 * @param {Point} a @param {Point} b @returns {Point[]}
 */
export function archOf(a, b) {
  const out = 0.45, fall = 0.6;   // how far it goes level, from how high it falls
  return Array.from({ length: PIECES + 1 }, (_, i) => {
    const t = i / PIECES, u = 1 - t, k0 = u * u * u, k1 = 3 * u * u * t, k2 = 3 * u * t * t, k3 = t * t * t;
    const mix = (/** @type {number} */ p, /** @type {number} */ q) => k0 * p + k1 * (p + (q - p) * out) + (k2 + k3) * q;
    return { x: mix(a.x, b.x), y: (k0 + k1) * a.y + k2 * (b.y + (a.y - b.y) * fall) + k3 * b.y, z: mix(a.z, b.z) };
  });
}

/**
 * Two crossed ribbons along a line, so that it reads from any side.
 * @param {Point[]} points @param {number} half the half width
 */
export function crossedRibbon(points, half) {
  /** @type {number[]} */ const out = [];
  const a = points[0], b = points[points.length - 1], d = Math.hypot(b.x - a.x, b.z - a.z);
  const side = d > 1e-3 ? { x: -(b.z - a.z) / d * half, z: (b.x - a.x) / d * half } : { x: half, z: 0 };
  // a wire that falls straight has no height to spread: its second ribbon turns the other way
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
