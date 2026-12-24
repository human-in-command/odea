// @ts-check

export const TALK_MS = 35 * 60000;
export const LEAVE_MS = 3 * 3600000;
export const DOSE_REACH_MS = 8 * 3600000;
export const DOSE_LOW = 20;
export const DOSE_HIGH = 140;
export const DOSE_MOVE = 0.15;
export const THREAD_OFFSET = 34;

/**
 * @typedef {object} Message
 * @property {number} thread
 * @property {number} at
 * @property {boolean} human
 * @property {string[] | null} readers
 * @property {string | null} code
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

/**
 * @param {string[]} codes the sessions of a message: its author and its readers
 * @param {(code: string) => { startMs: number, endMs: number } | undefined} spanOf the life of each session
 * @param {number} atMs the instant of the message
 * @returns {string[]} those who took part then: alive at that instant, the others are not linked
 */
export function participantsAt(codes, spanOf, atMs) {
  return codes.filter((code) => {
    const span = spanOf(code);
    return !!span && span.startMs <= atMs && atMs < span.endMs;
  });
}

/**
 * @param {string} thread the discussion, by its id
 * @returns {number} the angle where its node is set off from the people who speak in it
 */
export function threadAngle(thread) {
  let h = 0;
  for (let i = 0; i < thread.length; i++) h = (h * 31 + thread.charCodeAt(i)) % 3600;
  return h * 0.0017453;
}

/**
 * @param {{ x: number, z: number }[]} places the places of the people who took part
 * @param {string} thread the discussion, by its id
 * @returns {{ x: number, z: number } | null} the node of the discussion: their centre, set off by its angle, null without a place
 */
export function threadNode(places, thread) {
  if (!places.length) return null;
  const cx = places.reduce((a, p) => a + p.x, 0) / places.length;
  const cz = places.reduce((a, p) => a + p.z, 0) / places.length;
  const an = threadAngle(thread);
  return { x: cx + Math.cos(an) * THREAD_OFFSET, z: cz + Math.sin(an) * THREAD_OFFSET };
}

/**
 * @param {{ human: boolean, at: number }} message
 * @param {number} nowMs
 * @returns {'present' | 'past' | null} the gold of a link: full for the human's present links, pale for his past, null for others
 */
export function goldKind(message, nowMs) {
  if (!message.human) return null;
  return nowMs - message.at < TALK_MS ? 'present' : 'past';
}
