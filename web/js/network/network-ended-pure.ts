import type {
  UiOverviewSession as UiSession,
  UiOverviewThread as UiThread,
  UiOverviewThreadSession as UiThreadSession,
  UiOverviewHuman as UiHuman,
} from '../../../tests/front/types/api.generated.js';
import { MIN_MS, moment, sinceWindow } from './network-strip-pure.ts';
import { keptMembers, lineKey, memberKeys, sessionKeys } from '../sessions/session-relays-pure.ts';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.ts';

export type SceneWindow = { sessions?: UiSession[] | null; threads?: UiThread[] | null; humans?: UiHuman[] | null; since?: string | null; bucket_min?: number };
export type ReadWindow = SceneWindow & { bucket_min?: number; buckets?: number };
export type ReadSession = UiSession;
export type HumanLike = { handle?: string; threads?: Array<{ thread_id?: number; member?: boolean }> | null };
export type Slice = { debutMs: number; finMs: number };



// Keep if end date is missing (older server).
function aliveDuring(s: UiSession, { debutMs: startMs, finMs: endMs }: Slice): boolean {
  const start = moment(s.started_at), end = moment(s.ended_at);
  if (!end) return true;
  return end > startMs && (!start || start < endMs);
}

// Live: drop ended non-hibernated sessions; replay: keep those alive during slice.
export function withoutTerminated<W extends SceneWindow>(w: W|null|undefined, slice: Slice|null = null): W|null|undefined {
  if (!w) return w;
  const sessions = w.sessions || [];
  const hidden = (s: UiSession) => s.state === 'ended' && !isHibernatedSession(s) && (!slice || !aliveDuring(s, slice));
  const shown = sessions.filter((s) => !hidden(s));
  if (shown.length === sessions.length) return w;
  const parts = new Set(sessions.filter(hidden).flatMap(sessionKeys));
  for (const key of shown.flatMap(sessionKeys)) parts.delete(key);
    const threads: UiThread[] = [];
  for (const t of w.threads || []) {
    const ts = (t.sessions || []).filter((p) => !parts.has(lineKey(p)));
    const kept = keptMembers(t, (key) => !parts.has(key)), members = kept.members;
    const lost = ts.length < (t.sessions || []).length || members.length < (t.members || []).length;
    if (lost && !ts.length && !members.length && !(t.humans || []).length && !(t.human_members || []).length) continue;
    threads.push(lost ? { ...t, sessions: ts, ...kept } : t);
  }
  const guards = new Set(threads.map((t) => t.id));
  const humans = (w.humans || []).map((x) => ({ ...x,
    threads: (x.threads || []).filter((p) => guards.has(p.thread_id)) }));
  return { ...w, sessions: shown, threads: threads, humans: humans } as unknown as W;
}

// Live only: drop closed threads and sessions holding only closed threads unless working; replay keeps history.
export function withoutClosedThreads<W extends SceneWindow>(w: W|null|undefined, workingOnes: Set<string> = new Set(), slice: Slice|null = null): W|null|undefined {
  if (!w || slice) return w;
  const closed = (t: UiThread) => t.state !== 'open';
  const wires = w.threads || [];
  if (!wires.some(closed)) return w;
  const openOnes = new Set<string>(), closedOnes = new Set<string>();
  for (const t of wires) {
    const target = closed(t) ? closedOnes : openOnes;
    for (const p of t.sessions || []) target.add(lineKey(p));
    for (const key of memberKeys(t)) target.add(key);
  }
  const parts = new Set([...closedOnes].filter((c) => !openOnes.has(c) && !workingOnes.has(c)));
    const threads: UiThread[] = [];
  for (const t of wires) {
    if (closed(t)) continue;
    const ts = (t.sessions || []).filter((p) => !parts.has(lineKey(p)));
    const kept = keptMembers(t, (key) => !parts.has(key)), members = kept.members;
    const lost = ts.length < (t.sessions || []).length || members.length < (t.members || []).length;
    threads.push(lost ? { ...t, sessions: ts, ...kept } : t);
  }
  const guards = new Set(threads.map((t) => t.id));
  const humans = (w.humans || []).map((x) => ({ ...x,
    threads: (x.threads || []).filter((p) => guards.has(p.thread_id)) }));
  return { ...w, sessions: (w.sessions || []).filter((s) => !sessionKeys(s).some((key) => parts.has(key))), threads: threads, humans: humans } as unknown as W;
}

// Live excludes left sessions (member === false) while keeping legacy payloads without member; replay keeps all.
export function drawnThreadSessions(thread: UiThread|null|undefined, isReplay: boolean = false): UiThreadSession[] {
  const raw = (thread && thread.sessions) || [];
  if (isReplay) return raw;
  return raw.filter((p) => p && p.member !== false);
}

export function drawnSessionThreadCount(session: UiSession|null|undefined, threads: UiThread[]|null|undefined, isReplay: boolean = false): number {
  if (!session) return 0;
  if (!Array.isArray(threads)) return (session.threads || []).length;
  return session.code ? countedThreads(drawnThreadCounts(threads, isReplay), session) : 0;
}

export function countedThreads(counts: Map<string, number>, session: UiSession): number {
  return sessionKeys(session).reduce((found, key) => found || counts.get(key) || 0, 0);
}

export function drawnThreadCounts(threads: (UiThread | null | undefined)[], isReplay: boolean = false): Map<string, number> {
  const counts: Map<string, number> = new Map();
  for (const t of threads) {
    if (!t) continue;
    for (const key of new Set([...drawnThreadSessions(t, isReplay).map(lineKey), ...memberKeys(t)])) counts.set(key, (counts.get(key) || 0) + 1);
  }
  return counts;
}

export function drawnHumanThreads<E extends { member?: boolean }>(human: { threads?: E[] | null } | null | undefined, isReplay: boolean = false): E[] {
  const raw = (human && human.threads) || [];
  if (isReplay) return raw;
  return raw.filter((p) => p && p.member !== false);
}

export function drawnHumanThreadCount(human: HumanLike|null|undefined, threads: UiThread[]|null|undefined, isReplay: boolean = false): number {
  if (!human) return 0;
  const written = drawnHumanThreads(human, isReplay).filter((p) => p && p.thread_id != null);
  if (!Array.isArray(threads)) return written.length;
  const writtenIDs = new Set(written.map((p) => p.thread_id));
  let count = 0;
  for (const t of threads) {
    if (!t) continue;
    const muteMember = (t.human_members || []).some((hm) => hm && hm.handle === human.handle);
    if (writtenIDs.has(t.id) || muteMember) count += 1;
  }
  return count;
}

// Reconstruct grid start via sinceWindow when server omits since.
export function replaySlice(w: ReadWindow|null|undefined, cut: number|null|undefined, nowStampMs: number = NaN): Slice|null {
  if (!w || cut === null || cut === undefined) return null;
  const since = w.since ? moment(w.since) : sinceWindow((w as ReadWindow & { bucket_min: number, buckets: number }), nowStampMs);
  if (!Number.isFinite(since) || !since || !w.bucket_min) return null;
  const startMs = since + cut * w.bucket_min * MIN_MS;
  return { debutMs: startMs, finMs: startMs + w.bucket_min * MIN_MS };
}

// Exclude ended non-hibernated sessions unless alive at replay slice or everyOne is set.
export function listedSessions(w: ReadWindow|null|undefined, slice: Slice|null = null, everyOne: boolean = false): { sessions: ReadSession[], cachees: number } {
  const allOnes = (w && w.sessions) || [];
  if (everyOne) return { sessions: allOnes, cachees: 0 };
  const aliveOne = (s: UiSession) => s.state !== 'ended' || isHibernatedSession(s) || (slice ? aliveDuring(s, slice) : false);
  if (allOnes.every(aliveOne)) return { sessions: allOnes, cachees: 0 };
  const sessions = allOnes.filter(aliveOne);
  return { sessions, cachees: allOnes.length - sessions.length };
}
