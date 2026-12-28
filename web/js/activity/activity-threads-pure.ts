import { tp } from '../i18n/i18n-pure.ts';
import { activityName, sessionBackgroundJob, sessionWorking } from './activity-pure.ts';

import type { SessionActivityResponseJSON as ActivityResponse } from '../../../tests/front/types/api.generated.js';
import type { ActivitySession, ThreadItem, ThreadParticipant, TransitiveEntry } from './activity-pure.ts';

/** Walks upward via explicit parent links only; never propagates sideways to peer threads. */
export function transitiveWorkingThreads(threads: ThreadItem[] | null | undefined, busySessionIds: Iterable<number> | null | undefined, busyHandles: Iterable<string> = new Set(), sessionNames: Map<number, string> = new Map()): Map<number, TransitiveEntry> {
  const openThreads = (threads || []).filter((t) => t && t.state === 'open');
  const threadsByAgent: Map<string, ThreadItem[]> = new Map();
  const threadById: Map<number, ThreadItem> = new Map();

  const isHuman = (p: ThreadParticipant | null | undefined) => !!p && p.agent_type === 'human';
  const agentKey = (p: ThreadParticipant) => (p.session_id != null ? `s:${p.session_id}` : null);
  const isActiveAgent = (p: ThreadParticipant | null | undefined) => p && !isHuman(p) && p.session_id != null && !p.departed_at && !p.ended_at && !p.session_ended_at;
  const parentOf = (t: ThreadItem) => t.parent_thread_id ?? t.parent_id ?? t.refers_to ?? null;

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

  const result: Map<number, TransitiveEntry> = new Map();
  const merge = (tid: number, direct: boolean, sourceName: string | null) => {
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
  const markWithParents = (t: ThreadItem, direct: boolean, sourceName: string | null) => {
    const seen = new Set();
    let cur: ThreadItem | null = t;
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
  const queue: { key: string, direct: boolean, sourceName: string | null }[] = [];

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
    for (const t of (threadsByAgent.get(key) || [])) {
      markWithParents(t, direct, sourceName);
    }
  }
  return result;
}

/** Returns null when working_threads is absent (legacy backend) for client fallback. */
export function parseServerWorkingThreads(data: ActivityResponse | null | undefined): Map<number, { direct: boolean, via: string | null, working_agents: string[] }> | null {
  if (!data || typeof data !== 'object' || !data.working_threads || typeof data.working_threads !== 'object') {
    return null;
  }
  const out: Map<number, { direct: boolean, via: string | null, working_agents: string[] }> = new Map();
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

export function parseServerBackgroundJobThreads(data: ActivityResponse | null | undefined): Map<number, { background_job_agents: string[] }> | null {
  if (!data || typeof data !== 'object' || !data.working_threads || typeof data.working_threads !== 'object') {
    return null;
  }
  const out: Map<number, { background_job_agents: string[] }> = new Map();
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

export function backgroundJobLabel(info: { background_job_agents?: string[] | null } | null | undefined): string {
  const raw = info ? info.background_job_agents : null;
  const agents = Array.isArray(raw)
    ? raw.filter((x) => typeof x === 'string' && x.trim())
    : [];
  if (agents.length) return tp('act.thread_bg_job_agents', { agents: agents.join(', ') });
  return tp('act.thread_bg_job');
}

export function threadBackgroundJobInfo(thread: Partial<Pick<ThreadItem, 'has_background_job' | 'background_job_agents'>> | null | undefined): { active: boolean, background_job_agents: string[], label: string } {
  if (!thread || !thread.has_background_job) {
    return { active: false, background_job_agents: [], label: '' };
  }
  const agents = Array.isArray(thread.background_job_agents)
    ? thread.background_job_agents.filter((x) => typeof x === 'string' && x.trim())
    : [];
  const info = { active: true, background_job_agents: agents };
  return { ...info, label: backgroundJobLabel(info) };
}

export function workingDiamondLabel(info: { direct?: boolean, via?: string | null, working_agents?: string[] } | null | undefined): string {
  if (!info) return tp('act.thread_working');
  if (!info.direct && info.via) return tp('act.thread_working_via', { via: info.via });
  const agents = Array.isArray(info.working_agents)
    ? info.working_agents.filter((x) => typeof x === 'string' && x.trim())
    : [];
  if (agents.length) return tp('act.thread_working_agents', { agents: agents.join(', ') });
  if (info.via) return tp('act.thread_working_via', { via: info.via });
  return tp('act.thread_working');
}

export function threadWorkingInfo(thread: Partial<Pick<ThreadItem, 'has_working_agent' | 'working_via' | 'working_agents'>> | null | undefined): { active: boolean, direct: boolean, via: string | null, working_agents: string[], label: string } {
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

export function transitiveBusyThreads(threads: ThreadItem[], parId: Map<number, ActivitySession>): { working: Map<number, TransitiveEntry>, backgroundJob: Map<number, { background_job_agents: string[] }> } {
  const workingSids: Set<number> = new Set();
  const bgJobSids: Set<number> = new Set();
  const names: Map<number, string> = new Map();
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
  const backgroundJob: Map<number, { background_job_agents: string[] }> = new Map();
  for (const [tid, entry] of rawBg) {
    backgroundJob.set(tid, { background_job_agents: entry.agents || (entry.via ? [entry.via] : []) });
  }
  return { working, backgroundJob };
}
