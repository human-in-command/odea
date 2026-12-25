// @ts-check

const HALF_MS = 30 * 60 * 1000;
export const FOREST_HEIGHT = 450;
export const FOREST_ELEVATION = 33;
export const FOREST_SCALE_ROOM = 420;
const LIT_S = 300;
// Beyond 8h, half-hour segments become too thin to read.
export const FOREST_SHOWN_MS = 8 * 60 * 60 * 1000;
export const FOREST_WINDOW_MS = 20 * 60 * 1000;
export const LENS_MS = 40 * 60 * 1000;

// Hyperbolic asinh lens expands the looked-at instant while keeping the full span in view.
/**
 * @param {number} ms @param {number} atMs
 * @param {number} nowMs @param {number} [reach]
 * @param {number} [lens]
 */
export function lensDepth(ms, atMs, nowMs, reach = FOREST_SHOWN_MS, lens = LENS_MS) {
  const place = (/** @type {number} */ t) => Math.asinh((t - atMs) / lens);
  return (place(nowMs) - place(ms)) / (place(nowMs) - place(nowMs - reach));
}

const RISE_MS = 14 * 60 * 1000;

/**
 * @typedef {{from: number, to: number, share: number, below: number, above: number,
 *   lit: boolean}} Segment
 */

const firstOf = (/** @type {number} */ count, /** @type {number} */ nowMs) =>
  Math.floor(nowMs / HALF_MS) * HALF_MS - (count - 1) * HALF_MS;

/**
 * @param {number} count @param {number} nowMs
 */
export function forestSpan(count, nowMs) {
  return Math.min(FOREST_SHOWN_MS, nowMs - firstOf(Math.max(1, count), nowMs));
}

/**
 * @param {number} endedMs
 * @param {number} atMs @param {number} span
 */
export function forestEnd(endedMs, atMs, span) {
  if (!(endedMs < atMs)) return 1;
  return Math.max(0, 1 - (atMs - endedMs) / span);
}

/**
 * @param {number} count @param {number} nowMs
 */
export function forestRise(count, nowMs) {
  return RISE_MS / forestSpan(count, nowMs);
}

/**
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
 * @param {number[]|null|undefined} halfHours
 * @param {number} bornMs
 * @param {number} nowMs
 * @param {number} [atMs]
 * @param {number} [endMs]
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
