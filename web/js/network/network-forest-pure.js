// @ts-check
/*
 * Odea v2 — network-forest-pure.js: the stem of a session in the forest of time, cut in
 * segments: height is time at a regular scale, the instant shown at the top; thickness is the
 * work of each half hour, smoothed with its neighbors.
 *
 * Pure logic: neither DOM nor network.
 */

const HALF_MS = 30 * 60 * 1000;
/** The seconds of work in a half hour from which a segment is lit. */
const LIT_S = 300;

/**
 * @typedef {{from: number, to: number, share: number, lit: boolean}} Segment
 *   `from` and `to` are fractions of the period, 0 on the ground and 1 at the top; `share` is
 *   the part of the time worked, 0 to 1.
 */

/**
 * The segments of a stem, bottom first; half hours at rest that follow each other make one.
 * The stem starts at the birth of the session, or earlier when its chain had already worked.
 *
 * @param {number[]|null|undefined} halfHours seconds of work, oldest first, ending with the
 *   half hour of `nowMs`
 * @param {number} bornMs NaN when unknown
 * @param {number} nowMs
 * @param {number} [atMs] the instant shown at the top: a replayed one, else now
 * @returns {Segment[]}
 */
export function forestStem(halfHours, bornMs, nowMs, atMs = nowMs) {
  const series = halfHours || [];
  if (!series.length) return [];
  const first = Math.floor(nowMs / HALF_MS) * HALF_MS - (series.length - 1) * HALF_MS;
  const span = nowMs - first, ground = atMs - span;
  const shares = series.map((s, i) => Math.min(1, s / Math.max(1, Math.min(HALF_MS, nowMs - first - i * HALF_MS) / 1000)));
  const worked = series.findIndex((s) => s > 0);
  let born = Number.isFinite(bornMs) ? bornMs : first;
  if (worked >= 0) born = Math.min(born, first + worked * HALF_MS);
  /** @type {Segment[]} */ const out = [];
  series.forEach((seconds, i) => {
    const start = Math.max(first + i * HALF_MS, born, ground), end = Math.min(first + (i + 1) * HALF_MS, atMs);
    if (end <= start) return;
    const share = (2 * shares[i] + (shares[i - 1] ?? shares[i]) + (shares[i + 1] ?? shares[i])) / 4;
    const from = (start - ground) / span, to = (end - ground) / span, lit = seconds >= LIT_S;
    const last = out[out.length - 1];
    if (last && !lit && !share && !last.lit && !last.share) last.to = to;
    else out.push({ from, to, share, lit });
  });
  return out;
}
