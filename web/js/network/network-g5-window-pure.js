// @ts-check

import { G5, NO_REPOSITORY, cmp } from './network-g5-measures-pure.js';
import { lentTeamOf } from './network-g5-perimeter-pure.js';

/**
 * @typedef {import('./network-g5-measures-pure.js').Session} Session
 * @param {import('./network-g5-measures-pure.js').Entry} entry @param {Partial<import('./network-g5-measures-pure.js').Settings>} settings
 */
export function g5Model(entry, settings) {
  /** @type {import('./network-g5-measures-pure.js').Settings} */
  const r = { ...G5, ...settings };
  const b2Active = Boolean(entry && entry.sharing);
  const mem = r.memory && r.memory.islands && r.memory.sessions ? r.memory : null;
  const allSessions = (entry.sessions || []).map((s) => ({
    id: s.id, started: s.started ?? null, chain: s.chain || null,
    repo: s.repo || NO_REPOSITORY, working: !!s.working, pct: s.pct,
    isMine: s.isMine !== false, ownerName: s.ownerName || null,
    lentTeam: lentTeamOf(s, entry.sharing, b2Active),
    code: s.code || null, handoffCodes: s.handoffCodes || null, launcher: s.launcher || null,
  }));
  // Lent agents sit in their team quarter rather than on a repository island.
  const sessions = b2Active ? allSessions.filter((s) => s.isMine && s.lentTeam == null) : allSessions;
  const extSessions = b2Active ? allSessions.filter((s) => !s.isMine) : [];
  const lentSessions = b2Active ? allSessions.filter((s) => s.isMine && s.lentTeam != null) : [];
  const byId = new Map(allSessions.map((n) => [n.id, n]));
  const ownById = new Map(sessions.map((n) => [n.id, n]));
  // Sort threads by id so placement is independent of input order.
  const threads = [...(entry.threads || [])].sort((a, b) => cmp(a.id, b.id)).map((f) => {
    const allPs = /** @type {Session[]} */ ([...new Set(f.members || [])].map((id) => byId.get(id)).filter(Boolean));
    const ownPs = b2Active ? allPs.filter((p) => ownById.has(p.id)) : allPs;
    // Only external sessions mark a thread shared; lent mine remain mine.
    const extPs = b2Active ? allPs.filter((p) => !p.isMine) : [];
    return {
      id: f.id, msgs: f.msgs || 0, human: !!f.human,
      shared: Boolean(f.shared || extPs.length > 0),
      teamId: f.teamId ?? null,
      ps: ownPs,
      mine: b2Active ? allPs.filter((p) => p.isMine) : allPs,
      extPs,
    };
  });

  /** @type {Map<string, Session[]>} */
  const byRepository = new Map();
  for (const n of sessions) {
    if (!byRepository.has(n.repo)) byRepository.set(n.repo, []);
    /** @type {Session[]} */ (byRepository.get(n.repo)).push(n);
  }
  /** @type {Map<string, number>} */ const lentShares = new Map();
  /** @type {Map<string, Array<number|null>>} */ const lentTeams = new Map();
  for (const ls of lentSessions) {
    if (!lentTeams.has(ls.repo)) lentTeams.set(ls.repo, []);
    /** @type {Array<number|null>} */ (lentTeams.get(ls.repo)).push(ls.lentTeam);
  }
  for (const [repo, list] of lentTeams) {
    const n = (byRepository.get(repo) || []).length;
    if (n && new Set(list).size === 1) lentShares.set(repo, Math.min(0.5, Math.max(0.25, list.length / (n + list.length))));
  }
  const now = Number.isFinite(r.now) ? /** @type {number} */ (r.now) : null;
  return { entry, r, b2Active, mem, sessions, extSessions, lentSessions, threads,
    byRepository, lentTeams, lentShares, now };
}

/**
 * @typedef {ReturnType<typeof g5Model>} Model
 */
