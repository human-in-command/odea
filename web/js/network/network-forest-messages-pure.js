// @ts-check

export const TALK_MS = 35 * 60000;
export const LEAVE_MS = 3 * 3600000;
export const DOSE_REACH_MS = 8 * 3600000;
export const DOSE_LOW = 20;
export const DOSE_HIGH = 140;
export const DOSE_MOVE = 0.15;

/**
 * @typedef {object} Message
 * @property {number} thread
 * @property {number} at
 * @property {boolean} human
 * @property {string[] | null} readers
 */

/**
 * @param {Message[]} messages
 * @param {number} nowMs
 * @returns {Set<number>} the discussions that spoke in the last 35 minutes
 */
export function talkingThreads(messages, nowMs) {
  const out = new Set();
  for (const m of messages) if (m.at <= nowMs && nowMs - m.at < TALK_MS) out.add(m.thread);
  return out;
}

/**
 * @param {Message[]} messages
 * @param {number} atMs
 * @returns {number} the discussions that spoke in the eight hours before the instant
 */
export function activeCount(messages, atMs) {
  const threads = new Set();
  for (const m of messages) if (m.at <= atMs && atMs - m.at < DOSE_REACH_MS) threads.add(m.thread);
  return threads.size;
}

/**
 * @param {number} count
 * @returns {number} the raw strength of the past: 1 up to DOSE_LOW discussions, 0 from DOSE_HIGH, logarithmic between
 */
export function dosageRaw(count) {
  const x = Math.log(Math.max(count, 1) / DOSE_LOW) / Math.log(DOSE_HIGH / DOSE_LOW);
  return 1 - Math.min(1, Math.max(0, x));
}

/**
 * @param {number | null} target the strength aimed at, null before the first reading
 * @param {number} raw the raw strength just read
 * @returns {number} the strength aimed at now: it moves only by more than DOSE_MOVE, or to 0 or 1
 */
export function nextDosage(target, raw) {
  if (target === null || raw === 0 || raw === 1 || Math.abs(raw - target) > DOSE_MOVE) return raw;
  return target;
}

/**
 * @param {number} lastAtMs the last message of a discussion
 * @param {number} nowMs
 * @returns {boolean} whether the discussion has left the canvas
 */
export function threadLeaves(lastAtMs, nowMs) {
  return nowMs - lastAtMs >= LEAVE_MS;
}
