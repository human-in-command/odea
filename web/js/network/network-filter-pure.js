// @ts-check

import { armedWakeup, drawnThreadSessions } from './network-pure.js';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.js';

/**
 * @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} FilterThread
 *
 * @typedef {object} FilterLink
 * @property {string} from
 * @property {string} to
 * @property {boolean} [session]
 *
 * @typedef {object} FilterCounts
 * @property {number} all
 * @property {number} working
 * @property {number} job
 * @property {number} scheduled
 * @property {number} hibernated
 */

// Grace period before a session fades out after leaving a filter.
export const HOLD_MS = 5000;

/**
 * @param {Set<string>} chosen
 * @param {string|null} key
 * @returns {Set<string>}
 */
export function pressFilter(chosen, key) {
  const out = new Set(key === null ? [] : chosen);
  if (key !== null && !out.delete(key)) out.add(key);
  return out;
}

/**
 * @param {string[][]} kinds
 * @returns {FilterCounts}
 */
export function filterCounts(kinds) {
  const out = /** @type {Record<string, number>} */ ({
    all: kinds.length, working: 0, job: 0, scheduled: 0, hibernated: 0,
  });
  for (const list of kinds) for (const k of list) out[k] += 1;
  return /** @type {FilterCounts} */ (out);
}

/**
 * @param {FilterThread[]|null|undefined} threads
 * @returns {FilterThread[]}
 */
export function scheduledThreads(threads) {
  return (threads || []).filter((t) => t.state === 'open' && armedWakeup(t));
}

/**
 * @param {FilterThread[]} threads
 * @returns {Set<string>}
 */
export function seatedCodes(threads) {
  const out = new Set();
  for (const t of threads) {
    for (const p of drawnThreadSessions(t)) out.add(p.code);
    for (const c of t.members || []) out.add(c);
  }
  return out;
}

/**
 * @param {string[]} kinds
 * @param {Set<string>} chosen
 * @returns {boolean}
 */
export function keptForState(kinds, chosen) {
  return kinds.some((k) => k !== 'scheduled' && chosen.has(k));
}

/**
 * @param {Map<string, number>} memory
 * @param {Iterable<string>} matching
 * @param {number} nowMs
 * @param {string|null} [hovered]
 * @returns {Set<string>}
 */
export function heldSessions(memory, matching, nowMs, hovered = null) {
  for (const id of matching) memory.set(id, nowMs);
  if (hovered !== null && memory.has(hovered)) memory.set(hovered, nowMs);
  for (const [id, at] of memory) if (nowMs - at >= HOLD_MS) memory.delete(id);
  return new Set(memory.keys());
}

// Seated sessions shown only for an armed wakeup bring just their armed threads.
/**
 * @param {Set<string>} sessions
 * @param {FilterLink[]} links
 * @param {string[]} [anchors]
 * @param {Set<string>} [seated]
 * @param {Set<string>} [armed]
 * @returns {Set<string>}
 */
export function keptNodes(sessions, links, anchors = [], seated = new Set(), armed = new Set()) {
  const threads = new Set();
  for (const l of links) {
    if (l.session && (sessions.has(l.from) || (seated.has(l.from) && armed.has(l.to)))) threads.add(l.to);
  }
  const out = new Set([...sessions, ...seated, ...threads, ...anchors]);
  for (const l of links) if (!l.session && threads.has(l.to)) out.add(l.from);
  return out;
}

/**
 * @param {number} value
 * @param {number} target
 * @param {number} dt
 * @param {number} fadeMs
 * @returns {number}
 */
export function fadeStep(value, target, dt, fadeMs) {
  const step = fadeMs > 0 ? dt / fadeMs : 1;
  return target > value ? Math.min(target, value + step) : Math.max(target, value - step);
}

/**
 * @param {{x: number, z: number}} p
 * @param {{aStart: number, aEnd: number, rIn: number, rOut: number}} q
 * @returns {boolean}
 */
export function inWedge(p, q) {
  const r = Math.hypot(p.x, p.z), turn = Math.PI * 2;
  const a = (((Math.atan2(p.z, p.x) - q.aStart) % turn) + turn) % turn;
  return r >= q.rIn && r <= q.rOut && a <= q.aEnd - q.aStart;
}

/**
 * @param {{x: number, z: number}} p
 * @param {{x: number, z: number, r: number}} s
 * @returns {boolean}
 */
export function inDisc(p, s) {
  return Math.hypot(p.x - s.x, p.z - s.z) <= s.r;
}

/**
 * @param {{ state?: string, hibernated?: boolean, handoff?: { state?: string } | null } | null | undefined} session
 * @param {string} state
 * @returns {boolean}
 */
export function isMonitorUnreachable(session, state) {
  return !!session && session.state !== 'ended' && !isHibernatedSession(session) && state === 'injoignable';
}
