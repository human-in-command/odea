// @ts-check
/*
 * Odea v2 — the user's interface, activity-pure.js:
 * the logic of session activity: what the top bar says ("3 au travail · 1 attend"), the
 * thread (ring on the icon, "travaille" / "au repos" in Participants) and the "Au travail"
 * column of Sessions.
 *
 * Data: GET /v2 activity (v3): `{now, machines: [{machine, sessions: [{id, code, role, agent,
 * tool, repo, activity, tokens, last_hour}]}]}`. Activity comes from the connector:
 * `working`, `waiting`, `idle` or `unknown`; when too old, the server serves it as
 * `unknown` with `stale`. Nothing is assumed: an unknown or stale activity is not shown.
 * "au repos" is only a label for `idle`.
 *
 * Tokens of the hour: the OUTPUT (cache reads would dwarf everything); the other counters on
 * hover.
 *
 * Pure logic, no imports (neither DOM nor network): unit tests in
 * tests/front/activite-661.test.mjs.
 */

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

/** A session of the response, with the `machine` it runs on and its `handle` (`agent@machine`). */
/** @typedef {ActivitySessionJSON & { machine: string | null, handle: string | null }} ActivitySession */

/** A participant as the thread list serves it, plus the end markers the activity rules read
 * (the list contract does not serve them today: such a participant is never ended here). */
/** @typedef {ThreadListParticipant & { departed_at?: string | null, ended_at?: string | null,
 *   session_ended_at?: string | null }} ThreadParticipant */

/** A thread as the thread list serves it, plus the parent links and the background-job agents
 * the activity rules read (not in the list contract today). */
/** @typedef {Omit<ThreadListItem, 'participants'> & { participants?: ThreadParticipant[] | null,
 *   parent_thread_id?: number | null, parent_id?: number | null,
 *   background_job_agents?: string[] | null }} ThreadItem */

/** The states an activity can be known with. */
/** @typedef {'working' | 'waiting' | 'idle'} KnownState */

/**
 * What a session says: its state, label, detail, and the seconds since its state began
 * (null when unknown).
 * @typedef {{ state: KnownState, label: string, detail: string | null,
 *   sinceS: number | null }} StateLine
 */

/** The working sessions and the waiting ones of the top bar, and whether an activity is known. */
/** @typedef {{ working: ActivitySession[], waiting: ActivitySession[], known: boolean }} TopSummary */

/** A thread's working state, as the activity read gives it: direct, or via a linked thread. */
/** @typedef {{ direct: boolean, via: string | null, agents: string[] }} TransitiveEntry */

const KNOWN_STATES = /** @type {string[]} */ (['working', 'waiting', 'idle']);

/** @type {Record<KnownState, string>} */
export const STATE_LABEL = {
  get working() { return tp('act.working_one'); },
  get waiting() { return tp('act.waiting'); },
  get idle() { return tp('act.resting'); },
};

// The connector's detail is a short technical word (`tour`, `commande`…), never content; a
// word that is not listed here is displayed as is.
/** @type {Record<string, string>} */
const WORKING_DETAIL = { tour: 'act.det_turn', commande: 'act.det_cmd', outil: 'act.det_tool' };
/** @type {Record<string, string>} */
const WAITING_DETAIL = { 'dialog open': 'act.det_dialog', 'input needed': 'act.det_input',
  'sandbox request': 'act.det_sandbox' };

/** The tool in plain words ("Cursor" for `cursor-agent`); unknown, as is. */
/**
 * @param {string | null | undefined} t
 * @returns {string | null}
 */
export function shortTool(t) {
  if (!t) return null;
  const tools = /** @type {Record<string, { name?: string } | undefined>} */ (TOOLS);
  return (Object.hasOwn(tools, t) && tools[t] && tools[t].name) || t;
}

/**
 * The known state of an activity (`working`, `waiting`, `idle`), or null (missing,
 * `unknown`, stale).
 * @param {ActivityView | null | undefined} a
 * @returns {KnownState | null}
 */
export function knownState(a) {
  if (!a || a.stale) return null;
  return KNOWN_STATES.includes(a.state) ? /** @type {KnownState} */ (a.state) : null;
}

/**
 * The effective state of a session: its activity known from the connector, or `working` as
 * a fallback when the activity is `unknown`/missing but the session has a fresh turn in
 * progress (`in_turn === true`). Aligns Participants and Network with the top counter.
 * @param {ActivitySession | null | undefined} s
 * @returns {KnownState | null}
 */
export function sessionActivityState(s) {
  if (!s) return null;
  const e = knownState(s.activity);
  return e || (s.in_turn === true ? 'working' : null);
}

/**
 * The detail in words, according to the state; null without a detail.
 * @param {string | null | undefined} state
 * @param {string | null | undefined} detail
 * @returns {string | null}
 */
export function detailText(state, detail) {
  if (!detail) return null;
  if (state === 'working') return WORKING_DETAIL[detail] ? tp(WORKING_DETAIL[detail]) : detail;
  if (state === 'waiting') return WAITING_DETAIL[detail] ? tp(WAITING_DETAIL[detail]) : detail;
  // The turn is over but a job still runs in the background: this is not work.
  if (state === 'idle' && isBackgroundJobDetail(detail)) return tp('act.bg_job');
  return null;
}

/**
 * The detail of a session on standby with a background job running (Claude Code `shell`,
 * normalized by the server).
 */
export const BACKGROUND_JOB = 'job de fond';
export const BACKGROUND_JOB_EN = 'background job';

/**
 * True when an activity detail represents a background job (FR or EN).
 * @param {unknown} detail
 * @returns {boolean}
 */
export function isBackgroundJobDetail(detail) {
  if (typeof detail !== 'string') return false;
  const d = detail.trim().toLowerCase();
  return d === BACKGROUND_JOB || d === BACKGROUND_JOB_EN;
}

/**
 * The seconds elapsed since `since` (ISO), at `nowMs`; null without a readable date.
 * @param {string | null | undefined} since
 * @param {number} nowMs
 * @returns {number | null}
 */
export function secondsSince(since, nowMs) {
  const t = since ? Date.parse(since) : NaN;
  return Number.isFinite(t) ? Math.max(0, (nowMs - t) / 1000) : null;
}

/**
 * "45 s", "12 min", "3 h", "2 j" (the same scale as `span` of core.js).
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
 * What a session says: `{state, label, detail, sinceS}` or null if its activity is not known.
 * @param {ActivitySession | null | undefined} s
 * @param {number} nowMs
 * @returns {StateLine | null}
 */
export function stateLine(s, nowMs) {
  const a = s && s.activity;
  const state = knownState(a);
  if (state) {
    return { state, label: STATE_LABEL[state], detail: detailText(state, a && a.detail),
      sinceS: secondsSince(a && a.since, nowMs) };
  }
  if (s && s.in_turn === true) {
    return { state: 'working', label: STATE_LABEL.working, detail: tp(WORKING_DETAIL.tour), sinceS: null };
  }
  return null;
}

/**
 * "travaille · lance une commande · depuis 12 min"; without a known duration, without
 * "depuis". `withDuration` false: the state and the detail only.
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
 * "812", "9,4 k", "38 k", "9,9 M"; null without a value.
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
 * Output tokens of the last hour; null if the session measures none.
 * @param {ActivitySession | null | undefined} s
 * @returns {number | null}
 */
export function tokensPerHour(s) {
  const d = s && s.last_hour;
  return d && Number.isFinite(d.output) ? d.output : null;
}

/**
 * "38 k / h", "—" without a measure.
 * @param {ActivitySession | null | undefined} s
 * @returns {string}
 */
export function tokensPerHourText(s) {
  const k = kTokens(tokensPerHour(s));
  return k == null ? '—' : `${k} / h`;
}

/**
 * The hover of the tokens: all the counters of the hour, kept separate (they do not add up);
 * the server's reason without a measure.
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
 * The share of the last hour spent working, between 0 and 1; null without a measure.
 * @param {ActivitySession | null | undefined} s
 * @returns {number | null}
 */
export function timePart(s) {
  const d = s && s.last_hour;
  if (!d || !Number.isFinite(d.working_seconds)) return null;
  return Math.max(0, Math.min(1, d.working_seconds / 3600));
}

/**
 * The sessions of the response, flattened, each with its `machine` and its `handle`
 * (`agent@machine`, the one of a thread's participants).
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
 * The index of the response: `parId` (session id → session) and `parHandle` (handle → its
 * sessions).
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
 * The state of a whole agent, from its sessions: `working` if one is working, else
 * `waiting` if one is waiting, else `idle` if all are known and inactive; null otherwise
 * (unknown).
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
 * The session of an agent that carries its state: the first working one, else a waiting one,
 * else the first; null without a session.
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
 * The name of a session in the activity: its role, else "repository · code" (the rule of
 * `displayName`, sessions-pure.js).
 * @param {ActivitySession} s
 * @returns {string}
 */
export function activityName(s) { return nameOf(s); }

/**
 * The user's rule: a session is working if it wrote a message less than 3 min ago.
 */
const WORKING_MESSAGE_S = 180;

/**
 * The single rule of "working" (header, Sessions, Network): a turn in progress (`in_turn`,
 * said by the activity endpoint: connector `working` or a fresh "mid-turn" measure), or a
 * message written less than `WORKING_MESSAGE_S` ago (`last_message_at`).
 * @param {{ in_turn?: boolean, last_message_at?: string | null } | null | undefined} s
 * @param {number} nowMs
 * @returns {boolean}
 */
export function working(s, nowMs) {
  if (!s) return false;
  if (s.in_turn === true) return true;
  const age = secondsSince(s.last_message_at, nowMs);
  return age != null && age < WORKING_MESSAGE_S;
}

/**
 * True only if a session is performing real active LLM work (not an idle background job).
 * @param {ActivitySession | null | undefined} s
 * @returns {boolean}
 */
export function sessionWorking(s) {
  if (!s) return false;
  return sessionActivityState(s) === 'working';
}

/**
 * True if a session has a fresh background-job detail ("job de fond" / "background job")
 * while not actively performing LLM work.
 * @param {ActivitySession | null | undefined} s
 * @returns {boolean}
 */
export function sessionBackgroundJob(s) {
  if (!s || sessionWorking(s)) return false;
  const a = s.activity;
  return !!(a && !a.stale && isBackgroundJobDetail(a.detail));
}

/**
 * The ids of the working sessions (`working`), in the activity response.
 * @param {ActivityResponse | null | undefined} data
 * @param {number} nowMs
 * @returns {Set<number>}
 */
export function workingIds(data, nowMs) {
  return new Set(flatten(data).filter((s) => working(s, nowMs)).map((s) => s.id));
}

/**
 * The top bar: `{working, waiting, known}`: the working sessions (`working`) and those waiting
 * without working, the biggest consumer of the hour first, then the oldest in its state;
 * `known`: at least one known activity.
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
  const deck = l.filter((s) => working(s, nowMs));
  return {
    working: deck.sort(sortBy),
    waiting: l.filter((s) => !deck.includes(s) && knownState(s.activity) === 'waiting').sort(sortBy),
    known: l.some((s) => knownState(s.activity) !== null || working(s, nowMs)),
  };
}

/**
 * "3 travaillent · 1 attend"; the "attend" part is omitted when zero.
 * @param {{ working: ActivitySession[], waiting: ActivitySession[] }} r
 * @returns {string}
 */
export function topText(r) {
  const n = r.working.length; const m = r.waiting.length;
  const a = tn('act.top_working', n);
  return m ? `${a} · ${tp('act.top_waiting', { m })}` : a;
}

/**
 * The "Au travail" column: the total tokens of the hour of `sessions` (null if none measures
 * any).
 * @param {ActivitySession[] | null | undefined} sessions
 * @returns {number | null}
 */
export function totalTokensPerHour(sessions) {
  const v = (sessions || []).map(tokensPerHour).filter((x) => x != null);
  return v.length ? v.reduce((a, b) => a + b, 0) : null;
}
