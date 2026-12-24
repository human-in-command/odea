// @ts-check
/*
 * Odea v2 — network-forest-time-pure.js: the arithmetic of the instant the forest looks at:
 * going back, playing on, and where it stands on the bar of the period. An instant is null for
 * now.
 *
 * Pure logic: neither DOM nor network.
 */

/** Closer to now than this, the instant looked at is now. */
const HEAD_MS = 2000;

/**
 * `ms` further back (negative: forward), never past now nor further than `reach`: an instant
 * already beyond it, as time goes by, is not pulled back.
 *
 * @param {number|null} viewed @param {number} now @param {number} ms @param {number} reach
 */
export function backed(viewed, now, ms, reach) {
  const from = viewed ?? now, at = Math.max(Math.min(now - reach, from), from - ms);
  return at > now - HEAD_MS ? null : at;
}

/**
 * The instant after playing `ms` of it from `viewed`, and the instant passed up to.
 *
 * @param {number} viewed @param {number} now @param {number} ms
 */
export function played(viewed, now, ms) {
  const to = viewed + Math.max(0, ms);
  return { viewed: to >= now ? null : to, upTo: Math.min(to, now) };
}

/** Where `at` stands on a bar of `period` ending now, from 0 to 1. */
export const barPart = (/** @type {number} */ now, /** @type {number} */ at, /** @type {number} */ period) =>
  Math.max(0, Math.min(1, 1 - (now - at) / period));
