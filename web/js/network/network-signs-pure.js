// @ts-check

/**
 * @typedef {'hibernated' | 'note' | 'working' | 'warm' | 'cold'} SessionSign
 */

/**
 * @typedef {object} SignFacts
 * @property {boolean} [hibernated] the session is hibernated
 * @property {boolean} [working] the session is measured at work
 * @property {boolean} [handoffAwaitingNote] a handoff waits for its note (not read by the overview yet, #2393)
 * @property {string | null} [lastCallAt] the last call to the tool, ISO, or unknown
 */

/**
 * @param {SignFacts | null | undefined} session
 * @param {number | null | undefined} lifetimeMin the lifetime the tool declares for its cache, in minutes
 * @param {number} now the instant, in milliseconds
 * @returns {SessionSign}
 */
export function sessionSign(session, lifetimeMin, now) {
  const s = session || {};
  if (s.hibernated) return 'hibernated';
  if (s.working && s.handoffAwaitingNote) return 'note';
  if (s.working) return 'working';
  const last = Date.parse(s.lastCallAt || '');
  if (!Number.isFinite(lifetimeMin) || !(/** @type {number} */ (lifetimeMin) > 0) || Number.isNaN(last)) return 'cold';
  return now < last + /** @type {number} */ (lifetimeMin) * 60_000 ? 'warm' : 'cold';
}
