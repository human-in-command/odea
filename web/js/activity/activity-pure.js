// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';
import { decimalMark } from '../core/formats-pure.js';
import { TOOLS } from '../core/tools.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').SessionActivityResponseJSON} ActivityResponse */
/** @typedef {import('../../../tests/front/types/api.generated.js').SessionActivitySessionJSON} ActivitySessionJSON */
/** @typedef {import('../../../tests/front/types/api.generated.js').SessionActivityView} ActivityView */
/** @typedef {import('../../../tests/front/types/api.generated.js').SessionActivityLastHourJSON} LastHour */
/** @typedef {import('../../../tests/front/types/api.generated.js').WorkingThreadStateJSON} WorkingThreadState */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3ThreadListItem} ThreadListItem */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3ThreadListParticipant} ThreadListParticipant */

/** @typedef {ActivitySessionJSON & { machine: string | null, handle: string | null }} ActivitySession */

/** @typedef {ThreadListParticipant & { departed_at?: string | null, ended_at?: string | null,
 *   session_ended_at?: string | null }} ThreadParticipant */

/** @typedef {Omit<ThreadListItem, 'participants'> & { participants?: ThreadParticipant[] | null,
 *   parent_thread_id?: number | null, parent_id?: number | null,
 *   background_job_agents?: string[] | null }} ThreadItem */

/** @typedef {'working' | 'waiting' | 'idle'} KnownState */

/**
 * @typedef {{ state: KnownState, label: string, detail: string | null,
 *   sinceS: number | null }} StateLine
 */

/** @typedef {{ working: ActivitySession[], waiting: ActivitySession[], known: boolean }} TopSummary */

/** @typedef {{ direct: boolean, via: string | null, agents: string[] }} TransitiveEntry */

const KNOWN_STATES = /** @type {string[]} */ (['working', 'waiting', 'idle']);

/** @type {Record<KnownState, string>} */
export const STATE_LABEL = {
  get working() { return tp('act.working_one'); },
  get waiting() { return tp('act.waiting'); },
  get idle() { return tp('act.resting'); },
};

// Unmapped connector detail keys pass through verbatim as short technical tokens.
/** @type {Record<string, string>} */
const WORKING_DETAIL = { tour: 'act.det_turn', commande: 'act.det_cmd', outil: 'act.det_tool' };
/** @type {Record<string, string>} */
const WAITING_DETAIL = { 'dialog open': 'act.det_dialog', 'input needed': 'act.det_input',
  'sandbox request': 'act.det_sandbox' };

/**
 * @param {string | null | undefined} t
 * @returns {string | null}
 */
export function shortTool(t) {
  if (!t) return null;
  const tools = /** @type {Record<string, { name?: string } | undefined>} */ (TOOLS);
  return (Object.hasOwn(tools, t) && tools[t] && tools[t].name) || t;
}

/** @type {Record<ActivitySessionJSON['work_state'], KnownState | null>} */
const SHOWN_STATE = { working: 'working', waiting: 'waiting', background: 'idle', idle: 'idle', unknown: null };

/**
 * The server decides what a session is doing; a background task alone is at rest.
 * @param {ActivitySession | null | undefined} s
 * @returns {KnownState | null}
 */
export function sessionActivityState(s) {
  return (s && SHOWN_STATE[s.work_state]) || null;
}

/**
 * @param {string | null | undefined} state
 * @param {string | null | undefined} detail
 * @returns {string | null}
 */
export function detailText(state, detail) {
  if (!detail) return null;
  if (state === 'working') return WORKING_DETAIL[detail] ? tp(WORKING_DETAIL[detail]) : detail;
  if (state === 'waiting') return WAITING_DETAIL[detail] ? tp(WAITING_DETAIL[detail]) : detail;
  return null;
}

/**
 * @param {string | null | undefined} since
 * @param {number} nowMs
 * @returns {number | null}
 */
export function secondsSince(since, nowMs) {
  const t = since ? Date.parse(since) : NaN;
  return Number.isFinite(t) ? Math.max(0, (nowMs - t) / 1000) : null;
}

/**
 * @param {number} s
 * @returns {string}
 */
export function duration(s) {
  const x = Math.max(0, Math.round(s));
  if (x < 60) return `${x} s`;
  const m = Math.floor(x / 60);
  if (m < 120) return `${m} min`;
  const hrs = Math.floor(m / 60);
  if (hrs < 48) return `${hrs} h`;
  return `${Math.floor(hrs / 24)} ${tp('time.days_suffix')}`;
}

/**
 * @param {ActivitySession | null | undefined} s
 * @param {number} nowMs
 * @returns {StateLine | null}
 */
export function stateLine(s, nowMs) {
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

/**
 * @param {StateLine | null | undefined} l
 * @param {boolean} [withDuration]
 * @returns {string | null}
 */
export function stateText(l, withDuration = true) {
  if (!l) return null;
  return [l.label, l.detail, withDuration && l.sinceS != null ? tp('act.for_dur', { d: duration(l.sinceS) }) : null]
    .filter(Boolean).join(' · ');
}

const comma = decimalMark;

/**
 * @param {number | null | undefined} n
 * @returns {string | null}
 */
export function kTokens(n) {
  if (n == null || !Number.isFinite(n)) return null;
  const v = Math.max(0, Math.round(n));
  if (v < 1000) return String(v);
  if (v < 10000) return `${comma((Math.floor(v / 100) / 10).toFixed(1)).replace(',0', '')} k`;
  if (v < 1e6) return `${Math.round(v / 1000)} k`;
  if (v < 1e7) return `${comma((Math.floor(v / 1e5) / 10).toFixed(1)).replace(',0', '')} M`;
  return `${Math.round(v / 1e6)} M`;
}

/**
 * Output tokens only: cache reads would dwarf the rate.
 * @param {ActivitySession | null | undefined} s
 * @returns {number | null}
 */
export function tokensPerHour(s) {
  const d = s && s.last_hour;
  return d && Number.isFinite(d.output) ? d.output : null;
}

/**
 * @param {ActivitySession | null | undefined} s
 * @returns {string}
 */
export function tokensPerHourText(s) {
  const k = kTokens(tokensPerHour(s));
  return k == null ? '—' : `${k} / h`;
}

/**
 * Counters stay separate because cache and I/O tokens do not add up.
 * @param {ActivitySession | null | undefined} s
 * @returns {string}
 */
export function tokensTitle(s) {
  const d = s && s.last_hour;
  if (!d) {
    const pq = s && s.why_not && s.why_not.tokens;
    return pq ? tp('act.tokens_unmeasured_why', { pq }) : tp('act.tokens_unmeasured');
  }
  /** @type {string[]} */
  const l = [tp('act.tokens_out', { k: kTokens(d.output) }),
    tp('act.tokens_in', { k: kTokens(d.input) }), tp('act.tokens_cache_read', { k: kTokens(d.cache_read) }),
    tp('act.tokens_cache_write', { k: kTokens(d.cache_write) })];
  if (d.requests != null) l.push(tn('act.requests', d.requests));
  if (d.working_seconds != null) l.push(tp('act.worked_hour', { d: duration(d.working_seconds) }));
  return l.join('\n');
}

/**
 * @param {ActivitySession | null | undefined} s
 * @returns {number | null}
 */
export function timePart(s) {
  const d = s && s.last_hour;
  if (!d || !Number.isFinite(d.working_seconds)) return null;
  return Math.max(0, Math.min(1, d.working_seconds / 3600));
}

/**
 * @param {ActivityResponse | null | undefined} data
 * @returns {ActivitySession[]}
 */
export function flatten(data) {
  /** @type {ActivitySession[]} */
  const out = [];
  for (const p of (data && data.machines) || []) {
    for (const s of p.sessions || []) {
      out.push({ ...s, machine: p.machine, handle: s.agent && p.machine ? `${s.agent}@${p.machine}` : null });
    }
  }
  return out;
}

/**
 * @param {ActivityResponse | null | undefined} data
 * @returns {{ parId: Map<number, ActivitySession>, parHandle: Map<string, ActivitySession[]> }}
 */
export function indexItems(data) {
  /** @type {Map<number, ActivitySession>} */
  const byId = new Map();
  /** @type {Map<string, ActivitySession[]>} */
  const byHandle = new Map();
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

/**
 * @param {ActivitySession[] | null | undefined} sessions
 * @returns {KnownState | null}
 */
export function agentState(sessions) {
  const states = (sessions || []).map((s) => sessionActivityState(s));
  if (states.includes('working')) return 'working';
  if (states.includes('waiting')) return 'waiting';
  return states.length && states.every((e) => e === 'idle') ? 'idle' : null;
}

/**
 * @param {ActivitySession[] | null | undefined} sessions
 * @returns {ActivitySession | null}
 */
export function carrierSession(sessions) {
  const l = sessions || [];
  return l.find((s) => sessionActivityState(s) === 'working')
    || l.find((s) => sessionActivityState(s) === 'waiting') || l[0] || null;
}

/**
 * @param {ActivitySession} s
 * @returns {string}
 */
const nameOf = (s) => s.role || (s.repo && s.repo !== 'aucun' ? `${s.repo} · ${s.code}` : s.code) || s.agent || '—';

/**
 * @param {ActivitySession} s
 * @returns {string}
 */
export function activityName(s) { return nameOf(s); }

/**
 * @param {ActivitySession | null | undefined} s
 * @returns {boolean}
 */
export function sessionWorking(s) {
  if (!s) return false;
  return sessionActivityState(s) === 'working';
}

/**
 * @param {ActivitySession | null | undefined} s
 * @returns {boolean}
 */
export function sessionBackgroundJob(s) {
  return !!s && s.work_state === 'background';
}

/**
 * @param {ActivityResponse | null | undefined} data
 * @returns {Set<number>}
 */
export function workingIds(data) {
  return new Set(flatten(data).filter(sessionWorking).map((s) => s.id));
}

/**
 * @param {ActivityResponse | null | undefined} data
 * @param {number} nowMs
 * @returns {TopSummary}
 */
export function topSummary(data, nowMs) {
  const l = flatten(data);
  /** @param {ActivitySession} s */
  const since = (s) => secondsSince(s.activity && s.activity.since, nowMs) ?? -1;
  /**
   * @param {ActivitySession} a
   * @param {ActivitySession} b
   */
  const sortBy = (a, b) => (tokensPerHour(b) ?? -1) - (tokensPerHour(a) ?? -1)
    || since(b) - since(a) || nameOf(a).localeCompare(nameOf(b), 'fr');
  return {
    working: l.filter(sessionWorking).sort(sortBy),
    waiting: l.filter((s) => sessionActivityState(s) === 'waiting').sort(sortBy),
    known: l.some((s) => sessionActivityState(s) !== null),
  };
}

/**
 * @param {{ working: ActivitySession[], waiting: ActivitySession[] }} r
 * @returns {string}
 */
export function topText(r) {
  const n = r.working.length; const m = r.waiting.length;
  const a = tn('act.top_working', n);
  return m ? `${a} · ${tp('act.top_waiting', { m })}` : a;
}

/**
 * @param {ActivitySession[] | null | undefined} sessions
 * @returns {number | null}
 */
export function totalTokensPerHour(sessions) {
  const v = (sessions || []).map(tokensPerHour).filter((x) => x != null);
  return v.length ? v.reduce((a, b) => a + b, 0) : null;
}
