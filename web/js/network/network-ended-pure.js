// @ts-check

import { MIN_MS, moment, sinceWindow } from './network-strip-pure.js';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.ts';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThreadSession} UiThreadSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewHuman} UiHuman */
/** @typedef {SceneWindow & { bucket_min?: number, buckets?: number }} ReadWindow */
/** @typedef {UiSession} ReadSession */

/**
 * @typedef {{ sessions?: UiSession[] | null, threads?: UiThread[] | null, humans?: UiHuman[] | null, since?: string | null, bucket_min?: number }} SceneWindow
 */
/**
 * @typedef {{ handle?: string, threads?: Array<{ thread_id?: number, member?: boolean }> | null }} HumanLike
 */
/** @typedef {{ debutMs: number, finMs: number }} Slice */

// Keep if end date is missing (older server).
/**
 * @param {UiSession} s
 * @param {Slice} slice
 * @returns {boolean}
 */
function aliveDuring(s, { debutMs: startMs, finMs: endMs }) {
  const start = moment(s.started_at), end = moment(s.ended_at);
  if (!end) return true;
  return end > startMs && (!start || start < endMs);
}

// Live: drop ended non-hibernated sessions; replay: keep those alive during slice.
/**
 * @param {SceneWindow|null|undefined} w
 * @param {Slice|null} [slice]
 * @returns {SceneWindow|null|undefined}
 */
export function withoutTerminated(w, slice = null) {
  if (!w) return w;
  const sessions = w.sessions || [];
  const hidden = (/** @type {UiSession} */ s) => s.state === 'ended' && !isHibernatedSession(s) && (!slice || !aliveDuring(s, slice));
  const parts = new Set(sessions.filter(hidden).map((s) => s.code));
  if (!parts.size) return w;
  /** @type {UiThread[]} */
  const threads = [];
  for (const t of w.threads || []) {
    const ts = (t.sessions || []).filter((p) => !parts.has(p.code));
    const members = (t.members || []).filter((c) => !parts.has(c));
    const lost = ts.length < (t.sessions || []).length || members.length < (t.members || []).length;
    if (lost && !ts.length && !members.length && !(t.humans || []).length && !(t.human_members || []).length) continue;
    threads.push(lost ? { ...t, sessions: ts, members: members } : t);
  }
  const guards = new Set(threads.map((t) => t.id));
  const humans = (w.humans || []).map((x) => ({ ...x,
    threads: (x.threads || []).filter((p) => guards.has(p.thread_id)) }));
  return { ...w, sessions: sessions.filter((s) => !parts.has(s.code)), threads: threads, humans: humans };
}

// Live only: drop closed threads and sessions holding only closed threads unless working; replay keeps history.
/**
 * @param {SceneWindow|null|undefined} w
 * @param {Set<string>} [workingOnes]
 * @param {Slice|null} [slice]
 * @returns {SceneWindow|null|undefined}
 */
export function withoutClosedThreads(w, workingOnes = new Set(), slice = null) {
  if (!w || slice) return w;
  const closed = (/** @type {UiThread} */ t) => t.state !== 'open';
  const wires = w.threads || [];
  if (!wires.some(closed)) return w;
  const openOnes = new Set(), closedOnes = new Set();
  for (const t of wires) {
    const target = closed(t) ? closedOnes : openOnes;
    for (const p of t.sessions || []) target.add(p.code);
    for (const c of t.members || []) target.add(c);
  }
  const parts = new Set([...closedOnes].filter((c) => !openOnes.has(c) && !workingOnes.has(c)));
  /** @type {UiThread[]} */
  const threads = [];
  for (const t of wires) {
    if (closed(t)) continue;
    const ts = (t.sessions || []).filter((p) => !parts.has(p.code));
    const members = (t.members || []).filter((c) => !parts.has(c));
    const lost = ts.length < (t.sessions || []).length || members.length < (t.members || []).length;
    threads.push(lost ? { ...t, sessions: ts, members: members } : t);
  }
  const guards = new Set(threads.map((t) => t.id));
  const humans = (w.humans || []).map((x) => ({ ...x,
    threads: (x.threads || []).filter((p) => guards.has(p.thread_id)) }));
  return { ...w, sessions: (w.sessions || []).filter((s) => !parts.has(s.code)), threads: threads, humans: humans };
}

// Live excludes left sessions (member === false) while keeping legacy payloads without member; replay keeps all.
/**
 * @param {UiThread|null|undefined} thread
 * @param {boolean} [isReplay]
 * @returns {UiThreadSession[]}
 */
export function drawnThreadSessions(thread, isReplay = false) {
  const raw = (thread && thread.sessions) || [];
  if (isReplay) return raw;
  return raw.filter((p) => p && p.member !== false);
}

/**
 * @param {UiSession|null|undefined} session
 * @param {UiThread[]|null|undefined} threads
 * @param {boolean} [isReplay]
 * @returns {number}
 */
export function drawnSessionThreadCount(session, threads, isReplay = false) {
  if (!session) return 0;
  if (!Array.isArray(threads)) return (session.threads || []).length;
  return session.code ? drawnThreadCounts(threads, isReplay).get(session.code) || 0 : 0;
}

/**
 * @param {any[]} threads @param {boolean} [isReplay]
 * @returns {Map<string, number>}
 */
export function drawnThreadCounts(threads, isReplay = false) {
  /** @type {Map<string, number>} */ const counts = new Map();
  for (const t of threads) {
    if (!t) continue;
    for (const code of new Set([...drawnThreadSessions(t, isReplay).map((p) => p.code), ...(t.members || [])])) counts.set(code, (counts.get(code) || 0) + 1);
  }
  return counts;
}

/**
 * @template {{ thread_id?: number, member?: boolean, messages?: number, series?: number[] | null }} E
 * @param {{ threads?: E[] | null } | null | undefined} human
 * @param {boolean} [isReplay]
 * @returns {E[]}
 */
export function drawnHumanThreads(human, isReplay = false) {
  const raw = (human && human.threads) || [];
  if (isReplay) return raw;
  return raw.filter((p) => p && p.member !== false);
}

/**
 * @param {HumanLike|null|undefined} human
 * @param {UiThread[]|null|undefined} threads
 * @param {boolean} [isReplay]
 * @returns {number}
 */
export function drawnHumanThreadCount(human, threads, isReplay = false) {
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
/**
 * @param {ReadWindow|null|undefined} w
 * @param {number|null|undefined} cut
 * @param {number} [nowStampMs]
 * @returns {Slice|null}
 */
export function replaySlice(w, cut, nowStampMs = NaN) {
  if (!w || cut === null || cut === undefined) return null;
  const since = w.since ? moment(w.since) : sinceWindow(/** @type {ReadWindow & { bucket_min: number, buckets: number }} */ (w), nowStampMs);
  if (!Number.isFinite(since) || !since || !w.bucket_min) return null;
  const startMs = since + cut * w.bucket_min * MIN_MS;
  return { debutMs: startMs, finMs: startMs + w.bucket_min * MIN_MS };
}

// Exclude ended non-hibernated sessions unless alive at replay slice or everyOne is set.
/**
 * @param {ReadWindow|null|undefined} w
 * @param {Slice|null} [slice]
 * @param {boolean} [everyOne]
 * @returns {{ sessions: ReadSession[], cachees: number }}
 */
export function listedSessions(w, slice = null, everyOne = false) {
  const allOnes = (w && w.sessions) || [];
  if (everyOne) return { sessions: allOnes, cachees: 0 };
  const aliveOne = (/** @type {UiSession} */ s) => s.state !== 'ended' || isHibernatedSession(s) || (slice ? aliveDuring(s, slice) : false);
  if (allOnes.every(aliveOne)) return { sessions: allOnes, cachees: 0 };
  const sessions = allOnes.filter(aliveOne);
  return { sessions, cachees: allOnes.length - sessions.length };
}
