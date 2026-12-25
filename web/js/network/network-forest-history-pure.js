// @ts-check
/*
 * Odea v2 — network-forest-history-pure.js: which slice of the message history to read next.
 * The screen holds one unbroken span, the whole period it shows: it reads it slice by slice,
 * newest first, and forgets what lies out of it.
 *
 * Pure logic: neither DOM nor network.
 */

const HOUR = 60 * 60 * 1000;
/** The hours of one read. */
const SLICE_H = 2;
/** How close to the newer end of the span held the instant may come before the next read,
 * and how much of the oldest part of the period may be missing without one. */
const AHEAD = HOUR;
/** How far from the instant looked at the history is still held: the day the bar shows, and a slice. */
export const HELD_MS = 26 * HOUR;
/** How old the newest read may get while the present is looked at. */
const STALE_MS = 30 * 1000;

/**
 * @typedef {{from: number, to: number}} Span the instants whose messages are all held
 * @typedef {{until: number|null, hours: number}} Read `until` null: up to now
 */

/**
 * The next read, or null when what is held is enough.
 *
 * @param {Span|null} held @param {number} at the instant looked at @param {number} now
 * @param {number} reach how far back the screen goes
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
 * The span held once a read came back: joined to what was held when they touch, else in its
 * place. A read cut short (`nextUntil`) is whole only from there on.
 *
 * @param {Span|null} held @param {{since: number, until: number, nextUntil: number|null}} read
 * @returns {Span}
 */
export function heldAfter(held, read) {
  const got = { from: read.nextUntil ?? read.since, to: read.until };
  if (!held || got.from > held.to || got.to < held.from) return got;
  return { from: Math.min(held.from, got.from), to: Math.max(held.to, got.to) };
}

/**
 * What is still held around the instant looked at.
 *
 * @param {Span|null} held @param {number} at
 * @returns {Span|null}
 */
export function trimmed(held, at) {
  if (!held) return null;
  const from = Math.max(held.from, at - HELD_MS), to = Math.min(held.to, at + HELD_MS);
  return from < to ? { from, to } : null;
}

/** @typedef {Map<string, Map<number, number>>} Contexts tokens by instant, by session code */

/**
 * Adds the context a read carries, if any, to what is held.
 *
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

/** Forgets the context measured before an instant. @param {Contexts} contexts @param {number} from */
export function dropContext(contexts, from) {
  for (const [code, series] of contexts) {
    for (const at of series.keys()) if (at < from) series.delete(at);
    if (!series.size) contexts.delete(code);
  }
}

/** How long to wait before reading again after `failures` failed reads in a row: longer each
 * time, ten minutes at most. */
export const retryDelay = (/** @type {number} */ failures) => Math.min(600000, 30000 * 2 ** Math.max(0, failures - 1));
