// @ts-check
/*
 * Odea v2 — network-g5-window-pure.js: the window of the G5 layout, normalized: every session with its lent team, the threads with their members, the islands by repository, and the lent shares. It reads the measures and the lent plan: layer 3.
 *
 * Pure logic: neither DOM nor network.
 */

import { G5, NO_REPOSITORY, cmp } from './network-g5-measures-pure.js';
import { lentTeamOf } from './network-g5-perimeter-pure.js';

/**
 * The window, normalized: every session with its lent team, the threads with their members,
 * the islands by repository, the lent shares and the threads owned by my agents. Every step
 * of the layout reads from here; nothing else reads the raw entry.
 *
 * @typedef {import('./network-g5-measures-pure.js').Session} Session
 * @param {import('./network-g5-measures-pure.js').Entry} entry @param {Partial<import('./network-g5-measures-pure.js').Settings>} settings
 */
export function g5Model(entry, settings) {
  /** @type {import('./network-g5-measures-pure.js').Settings} */
  const r = { ...G5, ...settings };
  const b2Active = Boolean(entry && entry.sharing);
  const mem = r.memoire && r.memoire.iles && r.memoire.sessions ? r.memoire : null;
  const allSessions = (entry.sessions || []).map((s) => ({
    id: s.id, started: s.started ?? null, chain: s.chain || null,
    repo: s.repo || NO_REPOSITORY, travaille: !!s.travaille, pct: s.pct,
    isMine: s.isMine !== false, ownerName: s.ownerName || null,
    lentTeam: lentTeamOf(s, entry.sharing, b2Active),
    code: s.code || null, launcher: s.launcher || null,
  }));
  // my agents lent to one team sit in that team's quarter, not on a repository island
  const sessions = b2Active ? allSessions.filter((s) => s.isMine && s.lentTeam == null) : allSessions;
  const extSessions = b2Active ? allSessions.filter((s) => !s.isMine) : [];
  const lentSessions = b2Active ? allSessions.filter((s) => s.isMine && s.lentTeam != null) : [];
  const byId = new Map(allSessions.map((n) => [n.id, n]));
  const ownById = new Map(sessions.map((n) => [n.id, n]));
  // in id order: the separation of the threads does not depend on the order of the read
  const threads = [...(entry.fils || [])].sort((a, b) => cmp(a.id, b.id)).map((f) => {
    // `filter(Boolean)` leaves the sessions found
    const allPs = /** @type {Session[]} */ ([...new Set(f.membres || [])].map((id) => byId.get(id)).filter(Boolean));
    const ownPs = b2Active ? allPs.filter((p) => ownById.has(p.id)) : allPs;
    // only someone else's sessions share a thread: mine lent to a team are on no island, yet
    // they remain mine
    const extPs = b2Active ? allPs.filter((p) => !p.isMine) : [];
    return {
      id: f.id, msgs: f.msgs || 0, humain: !!f.humain,
      shared: Boolean(f.shared || extPs.length > 0),
      teamId: f.teamId ?? null,
      ps: ownPs,   // on my islands: they arrange them
      mine: b2Active ? allPs.filter((p) => p.isMine) : allPs,   // the lent ones too: they place the thread
      extPs,
    };
  });

  // the islands
  /** @type {Map<string, Session[]>} */
  const byRepository = new Map();
  for (const n of sessions) {
    if (!byRepository.has(n.repo)) byRepository.set(n.repo, []);
    /** @type {Session[]} */ (byRepository.get(n.repo)).push(n);   // set just above
  }
  // repositories whose agents are lent to ONE team: their island straddles the circle
  /** @type {Map<string, number>} */ const lentShares = new Map();
  /** @type {Map<string, Array<number|null>>} */ const lentTeams = new Map();
  for (const ls of lentSessions) {
    if (!lentTeams.has(ls.repo)) lentTeams.set(ls.repo, []);
    /** @type {Array<number|null>} */ (lentTeams.get(ls.repo)).push(ls.lentTeam);   // set just above
  }
  for (const [repo, list] of lentTeams) {
    const n = (byRepository.get(repo) || []).length;
    if (n && new Set(list).size === 1) lentShares.set(repo, Math.min(0.5, Math.max(0.25, list.length / (n + list.length))));
  }
  const now = Number.isFinite(r.now) ? /** @type {number} */ (r.now) : null;   // finite: a number
  return { entry, r, b2Active, mem, sessions, extSessions, lentSessions, threads,
    byRepository, lentTeams, lentShares, now };
}

/**
 * The normalized window every step of the G5 layout reads: what `g5Model` returns.
 * @typedef {ReturnType<typeof g5Model>} Model
 */
