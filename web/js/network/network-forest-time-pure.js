// @ts-check

const HEAD_MS = 2000;

// Never clamp away a past instant already beyond reach as time advances.
/**
 * @param {number|null} viewed @param {number} now @param {number} ms @param {number} reach
 */
export function backed(viewed, now, ms, reach) {
  const from = viewed ?? now, at = Math.max(Math.min(now - reach, from), from - ms);
  return at > now - HEAD_MS ? null : at;
}

/**
 * @param {number} viewed @param {number} now @param {number} ms
 */
export function played(viewed, now, ms) {
  const to = viewed + Math.max(0, ms);
  return { viewed: to >= now ? null : to, upTo: Math.min(to, now) };
}

export const barPart = (/** @type {number} */ now, /** @type {number} */ at, /** @type {number} */ period) =>
  Math.max(0, Math.min(1, 1 - (now - at) / period));
