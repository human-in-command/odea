// @ts-check
/*
 * Odea v2 — network-city-past-pure.js: when each session last called its model before a
 * replayed instant. The history is read by fixed blocks of time, each with the hours before it
 * that a prompt cache can still remember, so that a playback reads each block once.
 *
 * Pure logic: neither DOM nor network.
 */

const HOUR = 60 * 60 * 1000;
/** The hours of one block. */
const BLOCK_H = 3;
/** The server reads 24 hours at most. */
const MAX_H = 24;
/** How old the read of the block still running may get before the instant passes its end. */
const STALE_MS = 60 * 1000;

/**
 * @typedef {Map<string, number[]>} Calls by session code, the starts of the steps with a model call
 * @typedef {{to: number, calls: Calls}} Block held up to `to`
 */

/** The start of the block of an instant. */
export const blockOf = (/** @type {number} */ at) => Math.floor(at / (BLOCK_H * HOUR)) * BLOCK_H * HOUR;

/**
 * The read the instant calls for, or null when its block is held. `hours` back from `until`.
 *
 * @param {Block|undefined} held the block of the instant
 * @param {number} at @param {number} now
 * @param {number} lifetimeMin the longest cache of the tools
 * @returns {{start: number, until: number, hours: number}|null}
 */
export function pastRead(held, at, now, lifetimeMin) {
  if (held && (at <= held.to || now - held.to < STALE_MS)) return null;
  const start = blockOf(at), lead = Math.ceil(lifetimeMin / 60);
  return { start, until: Math.min(start + BLOCK_H * HOUR, now), hours: Math.min(MAX_H, BLOCK_H + lead) };
}

/**
 * The calls of the `context` of a message history.
 *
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

/**
 * The last call at or before the instant among the codes of a session, one per handoff; null
 * when none is known. The start of its step: a cache is never shown warmer than it was.
 *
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
