// @ts-check
/*
 * Odea v2 — network-forest-pure.js: the stem of a session in the forest of time, cut in
 * segments: height is time at a regular scale over the last eight hours, the instant shown at
 * the top; thickness is the work of each half hour, smoothed with its neighbors.
 *
 * Pure logic: neither DOM nor network.
 */

const HALF_MS = 30 * 60 * 1000;
/** The height of the forest, in scene units: the city's columns are lower. */
export const FOREST_HEIGHT = 450;
/** The angle the forest is looked at, in degrees above the ground: lower than the city's. */
export const FOREST_ELEVATION = 33;
/** The room the hour scale takes left of the projects, in scene units. */
export const FOREST_SCALE_ROOM = 420;
/** The seconds of work in a half hour from which a segment is lit. */
const LIT_S = 300;
/** The hours a stem shows: over a longer period, a half hour would be too thin to read. */
export const FOREST_SHOWN_MS = 8 * 60 * 60 * 1000;
/** The time a wheel turn of the framed depth goes through, and where play starts from. */
export const FOREST_WINDOW_MS = 20 * 60 * 1000;
/** How wide the lens is: about this long around the instant looked at is shown large. */
export const LENS_MS = 40 * 60 * 1000;

/**
 * Where an instant stands under the present as a share of the height, seen through a lens held
 * on the instant looked at: large around it, closer on both sides, everything staying in view.
 * 0 now, 1 at the far end of what is shown.
 *
 * @param {number} ms the instant placed @param {number} atMs the one looked at
 * @param {number} nowMs @param {number} [reach] how far back the screen goes
 * @param {number} [lens]
 */
export function lensDepth(ms, atMs, nowMs, reach = FOREST_SHOWN_MS, lens = LENS_MS) {
  const place = (/** @type {number} */ t) => Math.asinh((t - atMs) / lens);
  return (place(nowMs) - place(ms)) / (place(nowMs) - place(nowMs - reach));
}

/** How long a branch takes to reach the stem it starts. */
const RISE_MS = 14 * 60 * 1000;

/**
 * @typedef {{from: number, to: number, share: number, below: number, above: number,
 *   lit: boolean}} Segment
 *   `from` and `to` are fractions of the time shown, 0 on the ground and 1 at the top; `share`
 *   is the part of the time worked, 0 to 1; `below` and `above` are that part at both ends,
 *   shared with the neighbors so that a stem has no steps.
 */

/** The first instant of a series of `count` half hours ending with the one of `nowMs`. */
const firstOf = (/** @type {number} */ count, /** @type {number} */ nowMs) =>
  Math.floor(nowMs / HALF_MS) * HALF_MS - (count - 1) * HALF_MS;

/**
 * The time a stem shows: eight hours, or the period when it is shorter.
 *
 * @param {number} count the half hours of the series @param {number} nowMs
 */
export function forestSpan(count, nowMs) {
  return Math.min(FOREST_SHOWN_MS, nowMs - firstOf(Math.max(1, count), nowMs));
}

/**
 * Where a stem stops in the time shown, as a fraction of it: 1 at the top for a session alive
 * at the instant shown, 0 for one that ended under the ground.
 *
 * @param {number} endedMs NaN or Infinity while alive
 * @param {number} atMs the instant shown at the top @param {number} span
 */
export function forestEnd(endedMs, atMs, span) {
  if (!(endedMs < atMs)) return 1;
  return Math.max(0, 1 - (atMs - endedMs) / span);
}

/**
 * The height a branch climbs, as a fraction of the time shown.
 *
 * @param {number} count the half hours of the series @param {number} nowMs
 */
export function forestRise(count, nowMs) {
  return RISE_MS / forestSpan(count, nowMs);
}

/**
 * Where the branch from a launcher's stem to the stem it started climbs, or null when the
 * birth is under the ground or the launcher was not there yet.
 *
 * @param {Segment[]} child @param {Segment[]} launcher @param {number} rise
 * @returns {{from: number, to: number}|null}
 */
export function forestBranch(child, launcher, rise) {
  if (!child.length || !launcher.length) return null;
  const to = child[0].from, from = to - rise;
  if (from <= 0 || from < launcher[0].from || from > launcher[launcher.length - 1].to) return null;
  return { from, to };
}

/**
 * The segments of a stem, bottom first; half hours at rest that follow each other make one.
 * The stem starts at the birth of the session, or earlier when its chain had already worked.
 *
 * @param {number[]|null|undefined} halfHours seconds of work, oldest first, ending with the
 *   half hour of `nowMs`
 * @param {number} bornMs NaN when unknown
 * @param {number} nowMs
 * @param {number} [atMs] the instant shown at the top: a replayed one, else now
 * @param {number} [endMs] when the session ended: its stem stops there, thinning
 * @returns {Segment[]}
 */
export function forestStem(halfHours, bornMs, nowMs, atMs = nowMs, endMs = Infinity) {
  const series = halfHours || [];
  if (!series.length) return [];
  const first = firstOf(series.length, nowMs);
  const span = Math.min(FOREST_SHOWN_MS, nowMs - first), ground = atMs - span;
  const shares = series.map((s, i) => Math.min(1, s / Math.max(1, Math.min(HALF_MS, nowMs - first - i * HALF_MS) / 1000)));
  const worked = series.findIndex((s) => s > 0);
  let born = Number.isFinite(bornMs) ? bornMs : first;
  if (worked >= 0) born = Math.min(born, first + worked * HALF_MS);
  /** @type {Segment[]} */ const out = [];
  series.forEach((seconds, i) => {
    const start = Math.max(first + i * HALF_MS, born, ground), end = Math.min(first + (i + 1) * HALF_MS, atMs, endMs);
    if (end <= start) return;
    const near = (/** @type {number} */ k) => shares[k] ?? shares[i];
    const share = (2 * shares[i] + near(i - 1) + near(i + 1)) / 4;
    const below = (near(i - 1) + shares[i]) / 2, above = (shares[i] + near(i + 1)) / 2;
    const from = (start - ground) / span, to = (end - ground) / span, lit = seconds >= LIT_S;
    const last = out[out.length - 1];
    if (last && !lit && !share && !last.lit && !last.share) last.to = to;
    else out.push({ from, to, share, below, above, lit });
  });
  if (endMs < atMs && out.length) out[out.length - 1].above = 0;
  return out;
}
