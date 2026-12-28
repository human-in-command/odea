// @ts-check

import { isHibernatedSession } from '../sessions/warm-hibernate-pure.ts';
import { isHandingOverSession } from '../sessions/handoff-pure.ts';
import { TOOLS } from '../core/tools.ts';

/**
 * @typedef {'hibernated' | 'note' | 'working' | 'warm' | 'cold'} SessionSign
 */

/**
 * @typedef {object} SignFacts
 * @property {boolean} [hibernated] the session is hibernated
 * @property {boolean} [working] the session is measured at work
 * @property {boolean} [handoffAwaitingNote] a handoff waits for its note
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
  if (!Number.isFinite(lifetimeMin) || !(/** @type {number} */ (lifetimeMin) > 0) || Number.isNaN(last)) return 'warm';
  return now < last + /** @type {number} */ (lifetimeMin) * 60_000 ? 'warm' : 'cold';
}

/**
 * @typedef {object} ServerSession
 * @property {string} state
 * @property {boolean} [hibernated]
 * @property {boolean} [handing_over]
 * @property {{ state?: string } | null} [handoff]
 * @property {{ measured_at?: string | null, measured_for?: string | null } | null} [metrics]
 */

/**
 * @param {ServerSession | null | undefined} session
 * @param {boolean} working
 * @returns {SignFacts}
 */
export function signFactsOf(session, working) {
  if (!session) return { working, hibernated: false, handoffAwaitingNote: false, lastCallAt: null };
  const m = session.metrics;
  return {
    working,
    hibernated: isHibernatedSession(session) || session.state === 'hibernated',
    handoffAwaitingNote: isHandingOverSession(session),
    lastCallAt: m ? (m.measured_for || m.measured_at || null) : null,
  };
}

/**
 * @param {string | null | undefined} agentType
 * @returns {number | null}
 */
export function cacheLifetimeMinutes(agentType) {
  const m = agentType != null ? TOOLS[agentType]?.promptCache?.lifetime_minutes : undefined;
  return typeof m === 'number' ? m : null;
}
