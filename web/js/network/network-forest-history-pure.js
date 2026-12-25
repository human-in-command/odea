// @ts-check

const HOUR = 60 * 60 * 1000;
const SLICE_H = 2;
const AHEAD = HOUR;
// 26h covers the 24h bar plus one slice.
export const HELD_MS = 26 * HOUR;
const STALE_MS = 30 * 1000;

/**
 * @typedef {{from: number, to: number}} Span
 * @typedef {{until: number|null, hours: number}} Read
 */

/**
 * @param {Span|null} held @param {number} at @param {number} now
 * @param {number} reach
 * @returns {Read|null}
 */
export function nextRead(held, at, now, reach) {
  if (!held || at < held.from || at > held.to + AHEAD) {
    return { until: at >= now - AHEAD ? null : at + AHEAD, hours: SLICE_H };
  }
  if (now - held.to > STALE_MS && at >= held.to - AHEAD) {
    return { until: now - held.to < AHEAD ? null : held.to + SLICE_H * HOUR, hours: now - held.to < AHEAD ? 1 : SLICE_H };
  }
  if (held.from > now - reach + AHEAD) return { until: held.from, hours: SLICE_H };
  return null;
}

/**
 * @param {Span|null} held @param {{since: number, until: number, nextUntil: number|null}} read
 * @returns {Span}
 */
export function heldAfter(held, read) {
  const got = { from: read.nextUntil ?? read.since, to: read.until };
  if (!held || got.from > held.to || got.to < held.from) return got;
  return { from: Math.min(held.from, got.from), to: Math.max(held.to, got.to) };
}

/**
 * @param {Span|null} held @param {number} at
 * @returns {Span|null}
 */
export function trimmed(held, at) {
  if (!held) return null;
  const from = Math.max(held.from, at - HELD_MS), to = Math.min(held.to, at + HELD_MS);
  return from < to ? { from, to } : null;
}

/** @typedef {Map<string, Map<number, number>>} Contexts */

/**
 * @param {Contexts} into
 * @param {{since: string, step_s: number, sessions: {session_code: string, slots: number[]|null,
 *   tokens: number[]|null}[]|null}|null|undefined} context
 */
export function addContext(into, context) {
  if (!context) return;
  const since = Date.parse(context.since);
  for (const s of context.sessions || []) {
    const series = into.get(s.session_code) || new Map();
    (s.slots || []).forEach((slot, i) => series.set(since + slot * context.step_s * 1000, (s.tokens || [])[i] || 0));
    into.set(s.session_code, series);
  }
}

/** Drop older context. @param {Contexts} contexts @param {number} from */
export function dropContext(contexts, from) {
  for (const [code, series] of contexts) {
    for (const at of series.keys()) if (at < from) series.delete(at);
    if (!series.size) contexts.delete(code);
  }
}

// Exponential backoff up to 10 min on consecutive read failures.
export const retryDelay = (/** @type {number} */ failures) => Math.min(600000, 30000 * 2 ** Math.max(0, failures - 1));
