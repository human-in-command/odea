// @ts-check
/*
 * Odea v2 — network-city-threads-pure.js: what lies on the ground of the city for its
 * threads: the ring of a pad, the piece of a track a message lights, and what a gesture picks on
 * screen. The tracks themselves: network-city-tracks-pure.js.
 *
 * Pure logic: neither DOM nor network.
 */

/** How high above the ground tracks and pads lie, and messages. */
export const THREAD_LIFT = 1.3;
export const MESSAGE_LIFT = 1.7;

/** @typedef {{x: number, z: number}} At */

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
export const PICK = { name: 0, hung: 1, column: 2, ring: 3, line: 4 };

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

/**
 * Whether a thread was there at a slice of a replay: from its first message (or from the start,
 * when it had some before the period) to its last once it is closed.
 * @param {{state?: string, series?: number[]|null, messages_total?: number|null}|null|undefined} thread
 * @param {number|null} cut the slice, null for now
 */
export function thereAt(thread, cut) {
  const series = thread?.series;
  if (cut === null || !series) return true;
  const first = series.findIndex((n) => n > 0), last = series.reduce((at, n, i) => (n > 0 ? i : at), -1);
  const older = (thread?.messages_total || 0) > series.reduce((a, n) => a + n, 0);
  if (!older && (first < 0 || first > cut)) return false;
  return thread?.state !== 'closed' || last >= cut;
}
