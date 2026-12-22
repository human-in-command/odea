// @ts-check
/*
 * Odea v2 — activity-threads-pure.js: the thread side of session activity: which open threads
 * are busy (directly, or through explicit parent links), the working threads the server serves,
 * and the words of the thread marks (working agents, background jobs).
 *
 * Pure logic, no DOM, no network, no import of a screen module: unit tests in
 * tests/front/activity/transitive-working.test.mjs.
 */

import { tp } from '../i18n/i18n-pure.js';
import { activityName, sessionBackgroundJob, sessionWorking } from './activity-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').SessionActivityResponseJSON} ActivityResponse */
/** @typedef {import('./activity-pure.js').ActivitySession} ActivitySession */
/** @typedef {import('./activity-pure.js').ThreadItem} ThreadItem */
/** @typedef {import('./activity-pure.js').ThreadParticipant} ThreadParticipant */
/** @typedef {import('./activity-pure.js').TransitiveEntry} TransitiveEntry */

/**
 * Unlimited-depth cycle-safe walk over open threads and active agent participants:
 * returns a Map<threadId, { direct: boolean, via: string | null }> for every open thread
 * where at least one participant is currently busy (working or running a background job),
 * plus every thread reachable upward through explicit parent links (parent_thread_id,
 * parent_id, refers_to), however deep.
 *
 * The busy state never spreads sideways: two agents sharing an open thread without a human
 * do not light each other's threads unless an explicit parent link connects them.
 * @param {ThreadItem[] | null | undefined} threads
 * @param {Iterable<number> | null | undefined} busySessionIds
 * @param {Iterable<string>} [busyHandles]
 * @param {Map<number, string>} [sessionNames]
 * @returns {Map<number, TransitiveEntry>}
 */
export function transitiveWorkingThreads(threads, busySessionIds, busyHandles = new Set(), sessionNames = new Map()) {
  const openThreads = (threads || []).filter((t) => t && t.state === 'open');
  /** @type {Map<string, ThreadItem[]>} */
  const threadsByAgent = new Map();
  /** @type {Map<number, ThreadItem>} */
  const threadById = new Map();

  /** @param {ThreadParticipant | null | undefined} p */
  const isHuman = (p) => !!p && p.agent_type === 'human';
  /** @param {ThreadParticipant} p */
  const agentKey = (p) => (p.session_id != null ? `s:${p.session_id}` : null);
  /** @param {ThreadParticipant | null | undefined} p */
  const isActiveAgent = (p) => p && !isHuman(p) && p.session_id != null && !p.departed_at && !p.ended_at && !p.session_ended_at;
  /** @param {ThreadItem} t */
  const parentOf = (t) => t.parent_thread_id ?? t.parent_id ?? t.refers_to ?? null;

  for (const t of openThreads) {
    threadById.set(t.id, t);
    for (const p of (t.participants || [])) {
      if (!isActiveAgent(p)) continue;
      const k = agentKey(p);
      if (!k) continue;
      const list = threadsByAgent.get(k) || [];
      list.push(t);
      threadsByAgent.set(k, list);
    }
  }

  /** @type {Map<number, TransitiveEntry>} */
  const result = new Map();
  /**
   * @param {number} tid
   * @param {boolean} direct
   * @param {string | null} sourceName
   */
  const merge = (tid, direct, sourceName) => {
    const prev = result.get(tid);
    if (!prev) {
      result.set(tid, { direct, via: direct ? null : sourceName, agents: sourceName ? [sourceName] : [] });
      return;
    }
    if (direct && !prev.direct) {
      prev.direct = true;
      prev.via = null;
    }
    if (sourceName && !prev.agents.includes(sourceName)) {
      prev.agents.push(sourceName);
    }
  };
  // Mark a thread and walk its explicit parent chain upward, cycle-safe; every ancestor
  // is marked indirect.
  /**
   * @param {ThreadItem} t
   * @param {boolean} direct
   * @param {string | null} sourceName
   */
  const markWithParents = (t, direct, sourceName) => {
    const seen = new Set();
    /** @type {ThreadItem | null} */
    let cur = t;
    let curDirect = direct;
    while (cur && !seen.has(cur.id)) {
      seen.add(cur.id);
      merge(cur.id, curDirect, sourceName);
      const parentId = parentOf(cur);
      cur = parentId != null && !seen.has(parentId) ? threadById.get(parentId) || null : null;
      curDirect = false;
    }
  };

  const visitedAgents = new Set();
  /** @type {{ key: string, direct: boolean, sourceName: string | null }[]} */
  const queue = [];

  for (const sid of (busySessionIds || [])) {
    const k = `s:${sid}`;
    visitedAgents.add(k);
    queue.push({ key: k, direct: true, sourceName: sessionNames.get(sid) || null });
  }
  for (const h of (busyHandles || [])) {
    const k = `h:${h}`;
    if (!visitedAgents.has(k)) {
      visitedAgents.add(k);
      queue.push({ key: k, direct: true, sourceName: h });
    }
  }

  let head = 0;
  while (head < queue.length) {
    const { key, direct, sourceName } = queue[head++];
    // Direct participation only: peers sharing the thread are never re-enqueued.
    for (const t of (threadsByAgent.get(key) || [])) {
      markWithParents(t, direct, sourceName);
    }
  }
  return result;
}

/**
 * Parses server-computed `working_threads` from GET /api/v3/activity into a
 * Map<threadId, { direct: boolean, via: string | null, working_agents: string[] }>.
 * Returns null when the field is absent (e.g. legacy backend) so callers can fall back
 * cleanly to client-side transitive calculation.
 * @param {ActivityResponse | null | undefined} data
 * @returns {Map<number, { direct: boolean, via: string | null, working_agents: string[] }> | null}
 */
export function parseServerWorkingThreads(data) {
  if (!data || typeof data !== 'object' || !data.working_threads || typeof data.working_threads !== 'object') {
    return null;
  }
  /** @type {Map<number, { direct: boolean, via: string | null, working_agents: string[] }>} */
  const out = new Map();
  for (const [rawId, entry] of Object.entries(data.working_threads)) {
    const tid = Number(rawId);
    if (!Number.isInteger(tid) || tid <= 0 || !entry || !entry.has_working_agent) continue;
    const agents = Array.isArray(entry.working_agents)
      ? entry.working_agents.filter((x) => typeof x === 'string' && x.trim())
      : [];
    out.set(tid, {
      direct: !!entry.direct,
      via: typeof entry.via === 'string' && entry.via.trim() ? entry.via.trim() : null,
      working_agents: agents,
    });
  }
  return out;
}

/**
 * Parses server-computed `working_threads` from GET /api/v3/activity into a
 * Map<threadId, { background_job_agents: string[] }> for threads with an active
 * background job. Returns null when `working_threads` is absent.
 * @param {ActivityResponse | null | undefined} data
 * @returns {Map<number, { background_job_agents: string[] }> | null}
 */
export function parseServerBackgroundJobThreads(data) {
  if (!data || typeof data !== 'object' || !data.working_threads || typeof data.working_threads !== 'object') {
    return null;
  }
  /** @type {Map<number, { background_job_agents: string[] }>} */
  const out = new Map();
  for (const [rawId, entry] of Object.entries(data.working_threads)) {
    const tid = Number(rawId);
    if (!Number.isInteger(tid) || tid <= 0 || !entry || !entry.has_background_job) continue;
    const agents = Array.isArray(entry.background_job_agents)
      ? entry.background_job_agents.filter((x) => typeof x === 'string' && x.trim())
      : [];
    out.set(tid, { background_job_agents: agents });
  }
  return out;
}

/**
 * Accessible tooltip / aria-label for a thread background-job pulsing dots indicator.
 * @param {{ background_job_agents?: string[] | null } | null | undefined} info
 * @returns {string}
 */
export function backgroundJobLabel(info) {
  const raw = info ? info.background_job_agents : null;
  const agents = Array.isArray(raw)
    ? raw.filter((x) => typeof x === 'string' && x.trim())
    : [];
  if (agents.length) return tp('act.thread_bg_job_agents', { agents: agents.join(', ') });
  return tp('act.thread_bg_job');
}

/**
 * Extracts normalized background-job info from a thread object served by
 * GET /api/v3/threads or GET /api/v3/ui/for-you.
 * @param {Partial<Pick<ThreadItem, 'has_background_job' | 'background_job_agents'>> | null | undefined} thread
 * @returns {{ active: boolean, background_job_agents: string[], label: string }}
 */
export function threadBackgroundJobInfo(thread) {
  if (!thread || !thread.has_background_job) {
    return { active: false, background_job_agents: [], label: '' };
  }
  const agents = Array.isArray(thread.background_job_agents)
    ? thread.background_job_agents.filter((x) => typeof x === 'string' && x.trim())
    : [];
  const info = { active: true, background_job_agents: agents };
  return { ...info, label: backgroundJobLabel(info) };
}

/**
 * Accessible tooltip / aria-label for a thread spinning-diamond activity indicator.
 * @param {{ direct?: boolean, via?: string | null, working_agents?: string[] } | null | undefined} info
 * @returns {string}
 */
export function workingDiamondLabel(info) {
  if (!info) return tp('act.thread_working');
  if (!info.direct && info.via) return tp('act.thread_working_via', { via: info.via });
  const agents = Array.isArray(info.working_agents)
    ? info.working_agents.filter((x) => typeof x === 'string' && x.trim())
    : [];
  if (agents.length) return tp('act.thread_working_agents', { agents: agents.join(', ') });
  if (info.via) return tp('act.thread_working_via', { via: info.via });
  return tp('act.thread_working');
}

/**
 * Extracts normalized working-agent info from a thread object served by
 * GET /api/v3/threads or GET /api/v3/ui/for-you.
 * @param {Partial<Pick<ThreadItem, 'has_working_agent' | 'working_via' | 'working_agents'>> | null | undefined} thread
 * @returns {{ active: boolean, direct: boolean, via: string | null, working_agents: string[], label: string }}
 */
export function threadWorkingInfo(thread) {
  if (!thread || !thread.has_working_agent) {
    return { active: false, direct: false, via: null, working_agents: [], label: '' };
  }
  const via = typeof thread.working_via === 'string' && thread.working_via.trim()
    ? thread.working_via.trim()
    : null;
  const agents = Array.isArray(thread.working_agents)
    ? thread.working_agents.filter((x) => typeof x === 'string' && x.trim())
    : [];
  const direct = !via;
  const info = { active: true, direct, via, working_agents: agents };
  return { ...info, label: workingDiamondLabel(info) };
}

/**
 * The threads made busy by the sessions of the index: the threads of the working sessions, and
 * the threads of the sessions on a background job (each session named as the walk shows it).
 * @param {ThreadItem[]} threads
 * @param {Map<number, ActivitySession>} parId
 * @returns {{ working: Map<number, TransitiveEntry>,
 *   backgroundJob: Map<number, { background_job_agents: string[] }> }}
 */
export function transitiveBusyThreads(threads, parId) {
  /** @type {Set<number>} */
  const workingSids = new Set();
  /** @type {Set<number>} */
  const bgJobSids = new Set();
  /** @type {Map<number, string>} */
  const names = new Map();
  for (const [id, s] of parId) {
    if (sessionWorking(s)) {
      workingSids.add(id);
      names.set(id, activityName(s));
    } else if (sessionBackgroundJob(s)) {
      bgJobSids.add(id);
      names.set(id, activityName(s));
    }
  }
  // Match strictly by exact session_id (never by shared tool handle like claude-code@host)
  // so unrelated sessions running the same tool never light up other threads.
  const working = transitiveWorkingThreads(threads, workingSids, new Set(), names);
  const rawBg = transitiveWorkingThreads(threads, bgJobSids, new Set(), names);
  /** @type {Map<number, { background_job_agents: string[] }>} */
  const backgroundJob = new Map();
  for (const [tid, entry] of rawBg) {
    backgroundJob.set(tid, { background_job_agents: entry.agents || (entry.via ? [entry.via] : []) });
  }
  return { working, backgroundJob };
}
