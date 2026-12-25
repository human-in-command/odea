// @ts-check

const HOUR = 60 * 60 * 1000;
const BLOCK_H = 3;
// Server caps message-history reads at 24h.
const MAX_H = 24;
const STALE_MS = 60 * 1000;

/**
 * @typedef {Map<string, number[]>} Calls
 * @typedef {{to: number, calls: Calls}} Block
 */

export const blockOf = (/** @type {number} */ at) => Math.floor(at / (BLOCK_H * HOUR)) * BLOCK_H * HOUR;

/**
 * @param {Block|undefined} held
 * @param {number} at @param {number} now
 * @param {number} lifetimeMin
 * @returns {{start: number, until: number, hours: number}|null}
 */
export function pastRead(held, at, now, lifetimeMin) {
  if (held && (at <= held.to || now - held.to < STALE_MS)) return null;
  const start = blockOf(at), lead = Math.ceil(lifetimeMin / 60);
  return { start, until: Math.min(start + BLOCK_H * HOUR, now), hours: Math.min(MAX_H, BLOCK_H + lead) };
}

/**
 * @param {{since: string, step_s: number, sessions: Array<{session_code: string, slots: number[]|null}>|null}|null|undefined} context
 * @returns {Calls}
 */
export function callsOf(context) {
  /** @type {Calls} */ const calls = new Map();
  if (!context) return calls;
  const since = Date.parse(context.since), step = context.step_s * 1000;
  for (const s of context.sessions || []) calls.set(s.session_code, (s.slots || []).map((slot) => since + slot * step));
  return calls;
}

// Uses step start timestamp so cache never reads warmer than it was.
/**
 * @param {Calls} calls @param {Array<string|null|undefined>} codes @param {number} at
 * @returns {number|null}
 */
export function lastCall(calls, codes, at) {
  let last = null;
  for (const code of codes) {
    for (const t of (code && calls.get(code)) || []) {
      if (t <= at && (last === null || t > last)) last = t;
    }
  }
  return last;
}
