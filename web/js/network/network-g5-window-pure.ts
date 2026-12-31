import { G5, NO_REPOSITORY, cmp } from './network-g5-measures-pure.ts';
import type { Entry, Session, Settings } from './network-g5-measures-pure.ts';
import { lentTeamOf } from './network-g5-perimeter-pure.ts';

export function g5Model(entry: Entry, settings: Partial<Settings>) {
  const r: Settings = { ...G5, ...settings };
  const b2Active = Boolean(entry && entry.sharing);
  const mem = r.memory && r.memory.islands && r.memory.sessions ? r.memory : null;
  const allSessions = (entry.sessions || []).map((s) => ({
    id: s.id, started: s.started ?? null, chain: s.chain || null,
    repo: s.repo || NO_REPOSITORY, working: !!s.working, pct: s.pct,
    isMine: s.isMine !== false, ownerName: s.ownerName || null,
    lentTeam: lentTeamOf(s, entry.sharing, b2Active),
    code: s.code || null, handoffCodes: s.handoffCodes || null, launcher: s.launcher || null,
    number: s.number, formerNumbers: s.formerNumbers, launcherNumber: s.launcherNumber,
  }));
  // Lent agents sit in their team quarter rather than on a repository island.
  const sessions = b2Active ? allSessions.filter((s) => s.isMine && s.lentTeam == null) : allSessions;
  const extSessions = b2Active ? allSessions.filter((s) => !s.isMine) : [];
  const lentSessions = b2Active ? allSessions.filter((s) => s.isMine && s.lentTeam != null) : [];
  const byId = new Map(allSessions.map((n) => [n.id, n]));
  const ownById = new Map(sessions.map((n) => [n.id, n]));
  // Sort threads by id so placement is independent of input order.
  const threads = [...(entry.threads || [])].sort((a, b) => cmp(a.id, b.id)).map((f) => {
    const allPs = ([...new Set(f.members || [])].map((id) => byId.get(id)).filter(Boolean)) as Session[];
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

  const byRepository: Map<string, Session[]> = new Map();
  for (const n of sessions) {
    if (!byRepository.has(n.repo)) byRepository.set(n.repo, []);
    (byRepository.get(n.repo) as Session[]).push(n);
  }
  const lentShares: Map<string, number> = new Map();
  const lentTeams: Map<string, Array<number | null>> = new Map();
  for (const ls of lentSessions) {
    if (!lentTeams.has(ls.repo)) lentTeams.set(ls.repo, []);
    (lentTeams.get(ls.repo) as Array<number | null>).push(ls.lentTeam);
  }
  for (const s of b2Active && !r.replay ? entry.unseen || [] : []) {
    const team = lentTeamOf(s, entry.sharing, b2Active), repo = s.repo || NO_REPOSITORY;
    if (team !== null) lentTeams.set(repo, [...lentTeams.get(repo) || [], team]);
  }
  for (const [repo, list] of lentTeams) {
    const n = (byRepository.get(repo) || []).length;
    if (n && new Set(list).size === 1) lentShares.set(repo, Math.min(0.5, Math.max(0.25, list.length / (n + list.length))));
  }
  const now = Number.isFinite(r.now) ? (r.now as number) : null;
  return { entry, r, b2Active, mem, sessions, extSessions, lentSessions, threads,
    byRepository, lentTeams, lentShares, now };
}

export type Model = ReturnType<typeof g5Model>;
