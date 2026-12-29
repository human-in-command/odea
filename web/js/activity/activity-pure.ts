import { tn, tp } from '../i18n/i18n-pure.ts';
import { compareText, decimalMark } from '../core/formats-pure.ts';
import { TOOLS } from '../core/tools.ts';

import type {
  SessionActivityResponseJSON as ActivityResponse,
  SessionActivitySessionJSON as ActivitySessionJSON,
  SessionActivityView as ActivityView,
  SessionActivityLastHourJSON as LastHour,
  WorkingThreadStateJSON as WorkingThreadState,
  Apiv3ThreadListItem as ThreadListItem,
  Apiv3ThreadListParticipant as ThreadListParticipant,
} from '../../../tests/front/types/api.generated.js';

export type ActivitySession = ActivitySessionJSON & { machine: string | null, handle: string | null };

export type ThreadParticipant = ThreadListParticipant & { departed_at?: string | null, ended_at?: string | null, session_ended_at?: string | null };

export type ThreadItem = Omit<ThreadListItem, 'participants'> & { participants?: ThreadParticipant[] | null, parent_thread_id?: number | null, parent_id?: number | null, background_job_agents?: string[] | null };

export type KnownState = 'working' | 'waiting' | 'idle';

export type StateLine = { state: KnownState, label: string, detail: string | null, sinceS: number | null };

export type TopSummary = { working: ActivitySession[], waiting: ActivitySession[], known: boolean };

export type TransitiveEntry = { direct: boolean, via: string | null, agents: string[] };

const KNOWN_STATES = (['working', 'waiting', 'idle'] as string[]);

export const STATE_LABEL: Record<KnownState, string> = {
  get working() { return tp('act.working_one'); },
  get waiting() { return tp('act.waiting'); },
  get idle() { return tp('act.resting'); },
};

// Unmapped connector detail keys pass through verbatim as short technical tokens.
const WORKING_DETAIL: Record<string, string> = { tour: 'act.det_turn', commande: 'act.det_cmd', outil: 'act.det_tool' };
const WAITING_DETAIL: Record<string, string> = { 'dialog open': 'act.det_dialog', 'input needed': 'act.det_input',
  'sandbox request': 'act.det_sandbox' };

export function shortTool(t: string | null | undefined): string | null {
  if (!t) return null;
  const tools = (TOOLS as Record<string, { name?: string } | undefined>);
  return (Object.hasOwn(tools, t) && tools[t] && tools[t].name) || t;
}

const SHOWN_STATE: Record<ActivitySessionJSON['work_state'], KnownState | null> = { working: 'working', waiting: 'waiting', background: 'idle', idle: 'idle', unknown: null };

/** The server decides what a session is doing; a background task alone is at rest. */
export function sessionActivityState(s: ActivitySession | null | undefined): KnownState | null {
  return (s && SHOWN_STATE[s.work_state]) || null;
}

export function detailText(state: string | null | undefined, detail: string | null | undefined): string | null {
  if (!detail) return null;
  if (state === 'working') return WORKING_DETAIL[detail] ? tp(WORKING_DETAIL[detail]) : detail;
  if (state === 'waiting') return WAITING_DETAIL[detail] ? tp(WAITING_DETAIL[detail]) : detail;
  return null;
}

export function secondsSince(since: string | null | undefined, nowMs: number): number | null {
  const t = since ? Date.parse(since) : NaN;
  return Number.isFinite(t) ? Math.max(0, (nowMs - t) / 1000) : null;
}

export function duration(s: number): string {
  const x = Math.max(0, Math.round(s));
  if (x < 60) return `${x} s`;
  const m = Math.floor(x / 60);
  if (m < 120) return `${m} min`;
  const hrs = Math.floor(m / 60);
  if (hrs < 48) return `${hrs} h`;
  return `${Math.floor(hrs / 24)} ${tp('time.days_suffix')}`;
}

export function stateLine(s: ActivitySession | null | undefined, nowMs: number): StateLine | null {
  const state = sessionActivityState(s);
  if (!s || !state) return null;
  // A measure that says something else than the state does not date or detail it.
  const background = sessionBackgroundJob(s);
  const a = s.activity && !s.activity.stale && (background || s.activity.state === state) ? s.activity : null;
  let detail = null;
  if (background) detail = tp('act.bg_job');
  else if (a) detail = detailText(state, a.detail);
  else if (state === 'working') detail = tp(WORKING_DETAIL.tour);
  return { state, label: STATE_LABEL[state], detail, sinceS: a ? secondsSince(a.since, nowMs) : null };
}

export function stateText(l: StateLine | null | undefined, withDuration: boolean = true): string | null {
  if (!l) return null;
  return [l.label, l.detail, withDuration && l.sinceS != null ? tp('act.for_dur', { d: duration(l.sinceS) }) : null]
    .filter(Boolean).join(' · ');
}

const comma = decimalMark;

export function kTokens(n: number | null | undefined): string | null {
  if (n == null || !Number.isFinite(n)) return null;
  const v = Math.max(0, Math.round(n));
  if (v < 1000) return String(v);
  if (v < 10000) return `${comma((Math.floor(v / 100) / 10).toFixed(1)).replace(',0', '')} k`;
  if (v < 1e6) return `${Math.round(v / 1000)} k`;
  if (v < 1e7) return `${comma((Math.floor(v / 1e5) / 10).toFixed(1)).replace(',0', '')} M`;
  return `${Math.round(v / 1e6)} M`;
}

/** Output tokens only: cache reads would dwarf the rate. */
export function tokensPerHour(s: ActivitySession | null | undefined): number | null {
  const d = s && s.last_hour;
  return d && Number.isFinite(d.output) ? d.output : null;
}

export function tokensPerHourText(s: ActivitySession | null | undefined): string {
  const k = kTokens(tokensPerHour(s));
  return k == null ? '—' : `${k} / h`;
}

/** Counters stay separate because cache and I/O tokens do not add up. */
export function tokensTitle(s: ActivitySession | null | undefined): string {
  const d = s && s.last_hour;
  if (!d) {
    const pq = s && s.why_not && s.why_not.tokens;
    return pq ? tp('act.tokens_unmeasured_why', { pq }) : tp('act.tokens_unmeasured');
  }
  const l: string[] = [tp('act.tokens_out', { k: kTokens(d.output) }),
    tp('act.tokens_in', { k: kTokens(d.input) }), tp('act.tokens_cache_read', { k: kTokens(d.cache_read) }),
    tp('act.tokens_cache_write', { k: kTokens(d.cache_write) })];
  if (d.requests != null) l.push(tn('act.requests', d.requests));
  if (d.working_seconds != null) l.push(tp('act.worked_hour', { d: duration(d.working_seconds) }));
  return l.join('\n');
}

export function timePart(s: ActivitySession | null | undefined): number | null {
  const d = s && s.last_hour;
  if (!d || !Number.isFinite(d.working_seconds)) return null;
  return Math.max(0, Math.min(1, d.working_seconds / 3600));
}

export function flatten(data: ActivityResponse | null | undefined): ActivitySession[] {
  const out: ActivitySession[] = [];
  for (const p of (data && data.machines) || []) {
    for (const s of p.sessions || []) {
      out.push({ ...s, machine: p.machine, handle: s.agent && p.machine ? `${s.agent}@${p.machine}` : null });
    }
  }
  return out;
}

export function indexItems(data: ActivityResponse | null | undefined): { parId: Map<number, ActivitySession>, parHandle: Map<string, ActivitySession[]> } {
  const byId: Map<number, ActivitySession> = new Map();
  const byHandle: Map<string, ActivitySession[]> = new Map();
  for (const s of flatten(data)) {
    byId.set(s.id, s);
    if (s.handle) {
      const list = byHandle.get(s.handle) || [];
      list.push(s);
      byHandle.set(s.handle, list);
    }
  }
  return { parId: byId, parHandle: byHandle };
}

export function agentState(sessions: ActivitySession[] | null | undefined): KnownState | null {
  const states = (sessions || []).map((s) => sessionActivityState(s));
  if (states.includes('working')) return 'working';
  if (states.includes('waiting')) return 'waiting';
  return states.length && states.every((e) => e === 'idle') ? 'idle' : null;
}

export function carrierSession(sessions: ActivitySession[] | null | undefined): ActivitySession | null {
  const l = sessions || [];
  return l.find((s) => sessionActivityState(s) === 'working')
    || l.find((s) => sessionActivityState(s) === 'waiting') || l[0] || null;
}

const nameOf = (s: ActivitySession): string => s.role || (s.repo && s.repo !== 'aucun' ? `${s.repo} · ${s.code}` : s.code) || s.agent || '—';

export function activityName(s: ActivitySession): string { return nameOf(s); }

export function sessionWorking(s: ActivitySession | null | undefined): boolean {
  if (!s) return false;
  return sessionActivityState(s) === 'working';
}

export function sessionBackgroundJob(s: ActivitySession | null | undefined): boolean {
  return !!s && s.work_state === 'background';
}

export function workingIds(data: ActivityResponse | null | undefined): Set<number> {
  return new Set(flatten(data).filter(sessionWorking).map((s) => s.id));
}

export function topSummary(data: ActivityResponse | null | undefined, nowMs: number): TopSummary {
  const l = flatten(data);
  const since = (s: ActivitySession) => secondsSince(s.activity && s.activity.since, nowMs) ?? -1;
  const sortBy = (a: ActivitySession, b: ActivitySession) => (tokensPerHour(b) ?? -1) - (tokensPerHour(a) ?? -1)
    || since(b) - since(a) || compareText(nameOf(a), nameOf(b));
  return {
    working: l.filter(sessionWorking).sort(sortBy),
    waiting: l.filter((s) => sessionActivityState(s) === 'waiting').sort(sortBy),
    known: l.some((s) => sessionActivityState(s) !== null),
  };
}

export function topText(r: { working: ActivitySession[], waiting: ActivitySession[] }): string {
  const n = r.working.length; const m = r.waiting.length;
  const a = tn('act.top_working', n);
  return m ? `${a} · ${tp('act.top_waiting', { m })}` : a;
}

export function totalTokensPerHour(sessions: ActivitySession[] | null | undefined): number | null {
  const v = (sessions || []).map(tokensPerHour).filter((x) => x != null);
  return v.length ? v.reduce((a, b) => a + b, 0) : null;
}
