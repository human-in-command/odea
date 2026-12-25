/*
 * Odea v2 — the user's interface, activity.js:
 * session activity on screen:
 * - the top bar: "3 au travail · 1 attend"; clicking opens the list (who, what it is doing,
 *   since when, tokens of the hour);
 * - the thread: a green ring on the icon of the messages of a working session, nothing at
 *   rest; "working", "waiting", "idle" next to the name in Participants; the reminder
 *   in the header;
 * - Sessions reads the same response (`readActivity`, `activityOf`);
 * - Network: a halo around the label of a session in the graph, green if it is working,
 *   amber if it is waiting (`markGraph`).
 * An unknown or stale activity shows nothing. The logic (labels, grouping, tokens) is in
 * activity-pure.js.
 *
 * Data: GET /v2 activity (v3), read again every 20 s while the tab is visible; a failed reread
 * keeps the display.
 *
 * Native ES module, no build tool; started by app.js on unlock (`showApp`), nothing at
 * module load.
 */

import { currentContextFilter } from '../core/context-filter.js';
import { isFiltering, unfilteredPath } from '../core/context-filter-pure.js';
import { $, $$, api, appendAll, clear, h, HUMAN_TYPE, navigate } from '../core/core.js';
import { bindDialog } from '../core/dialog.js';
import { registerPoll } from '../core/poll.js';
import { createRereadGate } from '../core/change-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { tp } from '../i18n/i18n-pure.js';
import { unreadSentence } from '../core/unread-pure.js';
import { duration, agentState, sessionActivityState, sessionWorking, sessionBackgroundJob,
  workingIds, indexItems, kTokens, STATE_LABEL, stateLine,
  activityName, topSummary, carrierSession, stateText, topText, tokensTitle, tokensPerHour } from './activity-pure.js';
import { transitiveBusyThreads, parseServerWorkingThreads, parseServerBackgroundJobThreads,
  workingDiamondLabel, backgroundJobLabel } from './activity-threads-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').SessionActivityResponseJSON} ActivityResponse */
/** @typedef {import('./activity-pure.js').ActivitySession} ActivitySession */
/** @typedef {import('./activity-pure.js').ThreadItem} ThreadItem */
/** @typedef {import('./activity-pure.js').ThreadParticipant} ThreadParticipant */
/** @typedef {import('./activity-pure.js').KnownState} KnownState */
/** @typedef {import('./activity-pure.js').TopSummary} TopSummary */
/** @typedef {import('./activity-pure.js').StateLine} StateLine */
/** @typedef {import('./activity-pure.js').TransitiveEntry} TransitiveEntry */

/** The mark of a participant: its state, the words after its name, and its tooltip. */
/** @typedef {{ state: KnownState, text: string, title: string }} ParticipantMark */

/** An element the thread marks carry their working state on (set by the thread screens). */
/** @typedef {HTMLElement & { __participants?: ThreadParticipant[] | null, __serverWorking?: boolean,
 *   __serverBgJob?: boolean, __bgJobLabel?: string, __workingLabel?: string, __arme?: boolean }} MarkedEl */

const POLL_MS = 4000;

/** @type {ReturnType<typeof registerPoll> | null} */
let timer = null;
let armedAction = false;
/** @type {string | null} */
let revLast = null;       // Last activite_rev fingerprint received through
                              // /api/v3/ui/recent
/** @type {ActivityResponse | null} */
let last = null;          // the last response read
/** @type {ReturnType<typeof indexItems>} */
let index = { parId: new Map(), parHandle: new Map() };
/** @type {ActivityResponse | null} */
let lastTop = null;          // the top bar's read (filtered under a filter)
/** @type {Promise<ActivityResponse | null> | null} */
let inProgress = null;           // the read in flight (Sessions and the bar share it)
let offset = 0;             // server clock minus browser clock (ms)

/**
 * The server time, seen from here: the "depuis" values do not depend on the browser clock.
 * @returns {number}
 */
function doNow() { return Date.now() + offset; }

/**
 * Reads GET /api/v3/activity (a single read at a time), sets the index and redraws the bar and
 * the thread; returns the response, or the last one read.
 * `opts`: the options of `api` (`{delayMs}`, the timeout of a poll), carried by the reread
 * of Sessions at each tick.
 * @param {import('../core/core-pure.js').ReadOptions} [opts]
 * @returns {Promise<ActivityResponse | null>}
 */
export function readActivity(opts) {
  if (inProgress) return inProgress;
  // The states of sessions and threads are never filtered; the top bar is, by its own read
  // under a filter.
  const filtering = isFiltering(currentContextFilter());
  inProgress = Promise.all([
    api('GET', unfilteredPath('/api/v3/activity'), undefined, opts),
    filtering ? api('GET', '/api/v3/activity', undefined, opts).catch(() => null) : null,
  ]).then(([data, top]) => {
    last = data;
    lastTop = filtering ? (top || lastTop) : data;
    index = indexItems(data);
    const parsedServerWorking = parseServerWorkingThreads(data);
    if (parsedServerWorking !== null) {
      serverWorkingMap = parsedServerWorking;
      serverBgJobMap = parseServerBackgroundJobThreads(data) || new Map();
      hasAuthoritativeServerWorking = true;
    }
    const t = data && data.now ? Date.parse(data.now) : NaN;
    if (Number.isFinite(t)) offset = t - Date.now();
    renderTop();
    markThread();
    markGraph();
    return data;
  }, () => last).finally(() => { inProgress = null; });
  return inProgress;
}

/**
 * The known activity of a session: `{state, label, detail, sinceS}` or null.
 * @param {number} id
 * @returns {StateLine | null}
 */
export function activityOf(id) {
  const s = index.parId.get(id);
  return s ? stateLine(s, doNow()) : null;
}

/**
 * The session as the activity serves it (tokens included), or null.
 * @param {number} id
 * @returns {ActivitySession | null}
 */
export function activitySession(id) { return index.parId.get(id) || null; }

/**
 * Triggers an immediate reread as soon as the activity fingerprint served by
 * `/api/v3/ui/recent` (every 2 s on Network) changes.
 * @param {unknown} rev
 */
export function followRevisionActivity(rev) {
  if (typeof rev !== 'string') return;
  if (revLast === null) { revLast = rev; return; }
  if (rev !== revLast) {
    revLast = rev;
    readActivity({ delayMs: 5000 });
  }
}

/**
 * session id → known state, to sort the columns of Sessions.
 * @returns {Map<number, KnownState>}
 */
export function knownStates() {
  /** @type {Map<number, KnownState>} */
  const m = new Map();
  for (const [id, s] of index.parId) {
    const e = sessionActivityState(s);
    if (e) m.set(id, e);
  }
  return m;
}

/**
 * The ids of the working sessions (the single rule, `travaille` of activity-pure.js), from
 * the last read; null before any successful read.
 * @returns {Set<number> | null}
 */
export function workingOnes() { return last ? workingIds(last, doNow()) : null; }

// -- the top bar
// ------------------------------------------------------------------------------

/**
 * @param {string} state
 * @returns {HTMLElement}
 */
function point(state) { return h('i', { class: `act-p ${state}`, 'aria-hidden': 'true' }); }

/**
 * @param {ActivitySession} s
 * @param {number} now
 * @param {string} state
 * @returns {HTMLElement}
 */
function listLine(s, now, state) {
  // A session that is working because of a recent message may have no activity known from
  // the connector.
  const l = stateLine(s, now);
  const what = [s.repo && s.repo !== 'aucun' ? s.repo : null, l ? l.detail : null,
    l && l.sinceS != null ? duration(l.sinceS) : null].filter(Boolean).join(' · ');
  const k = kTokens(tokensPerHour(s));
  return h('li', { class: 'act-l' },
    point(state),
    h('span', { class: 'act-l-t' }, h('b', { text: activityName(s) }),
      what ? h('span', { class: 'act-l-q', text: ` · ${what}` }) : null),
    h('span', { class: 'act-l-k', title: tokensTitle(s), text: k == null ? '—' : k }));
}

/**
 * @param {string} title
 * @param {ActivitySession[]} sessions
 * @param {number} now
 * @param {string} state
 * @returns {HTMLElement | null}
 */
function section(title, sessions, now, state) {
  if (!sessions.length) return null;
  return h('div', { class: 'act-sec' },
    h('div', { class: 'act-sec-t', text: `${title} · ${sessions.length}` }),
    h('ul', { class: 'act-ls' }, sessions.map((s) => listLine(s, now, state))));
}

/** @type {ReturnType<typeof bindDialog> | null} */
let popCtrl = null;

function closePop() {
  if (popCtrl) popCtrl.close({ restoreFocus: false });
}

/**
 * @param {HTMLElement} pop
 * @param {TopSummary} r
 * @param {number} now
 */
function fillPop(pop, r, now) {
  const unreadNote = unreadSentence(lastTop?.unread);
  appendAll(clear(pop), [
    h('div', { class: 'act-pop-h' }, h('b', { text: tr('act.now_title') }),
      h('span', { class: 'act-pop-s', text: tr('act.now_sub') })),
    unreadNote ? h('div', { class: 'error-line', role: 'status', text: unreadNote }) : null,
    section(tr('act.working_many'), r.working, now, 'working') || h('div', { class: 'act-empty', text: tr('act.none') }),
    section(tr('act.waiting'), r.waiting, now, 'waiting'),
    h('button', { class: 'act-all', type: 'button', text: tr('act.see_all'),
      onclick: () => { closePop(); navigate('/sessions'); } })]);
}

function renderTop() {
  const wrap = $('#activite');
  if (!wrap) return;
  const now = doNow();
  const r = topSummary(lastTop, now);
  // Without a known activity, the pill stays on phones with "0 au travail" (access to
  // "Activité maintenant" no longer disappears); on desktop, the class `inconnue` hides it
  // as before (odea.css).
  wrap.hidden = false;
  wrap.classList.toggle('inconnue', !r.known);
  const btn = /** @type {HTMLElement} */ ($('#activite-btn'));
  const pop = /** @type {HTMLElement} */ ($('#activite-pop'));
  appendAll(clear(btn), [
    h('span', { class: 'act-n' + (r.working.length ? ' on' : '') }, point(r.working.length ? 'working' : 'idle'),
      h('b', { text: String(r.working.length) }), h('span', { class: 'act-n-t', text: ' ' + tr(r.working.length > 1 ? 'act.working_many' : 'act.working_one') })),
    r.waiting.length ? h('span', { class: 'act-sep', 'aria-hidden': 'true', text: '·' }) : null,
    r.waiting.length ? h('span', { class: 'act-n attend' }, point('waiting'),
      h('b', { text: String(r.waiting.length) }), h('span', { class: 'act-n-t', text: ' ' + tr('act.waiting') })) : null]);
  btn.setAttribute('aria-label', `${topText(r)} — ${tr('act.see_who')}`);
  if (!pop.hidden) fillPop(pop, r, now);
}

function armTop() {
  const btn = /** @type {MarkedEl | null} */ ($('#activite-btn'));
  const pop = /** @type {HTMLElement | null} */ ($('#activite-pop'));
  if (!btn || !pop || btn.__arme) return;
  btn.__arme = true;
  popCtrl = bindDialog({
    trigger: btn,
    panel: pop,
    outsideIgnore: '#activite',
    initialFocus: null,
    onOpen: () => fillPop(pop, topSummary(lastTop, doNow()), doNow()),
  });
}

// -- the thread
// -------------------------------------------------------------------------------

/**
 * The known state of an agent participant: that of its session if it names one, else that of
 * the whole agent; `{state, s}` or null.
 * @param {number | null} sessionId
 * @param {string | null} handle
 * @returns {{ state: KnownState, s: ActivitySession | null } | null}
 */
function participantState(sessionId, handle) {
  if (sessionId != null) {
    const s = index.parId.get(sessionId);
    const state = s ? sessionActivityState(s) : null;
    return state ? { state, s: s || null } : null;
  }
  const l = handle ? index.parHandle.get(handle) : null;
  const state = l ? agentState(l) : null;
  return state ? { state, s: carrierSession(l) } : null;
}

/**
 * What follows the name of a participant: "travaille", "attend · une autorisation", "en
 * veille"; null without a known activity.
 * @param {string} state
 * @returns {string}
 */
function i18nStateLabel(state) {
  if (state === 'working') return tr('act.working_one');
  if (state === 'waiting') return tr('act.waiting');
  if (state === 'idle') return tr('act.idle');
  return /** @type {Record<string, string | undefined>} */ (STATE_LABEL)[state] || '';
}

/**
 * @param {number | null} sessionId
 * @param {string | null} handle
 * @returns {ParticipantMark | null}
 */
function participantMark(sessionId, handle) {
  const e = participantState(sessionId, handle);
  if (!e) return null;
  const l = e.s ? stateLine(e.s, doNow()) : null;
  const text = e.state === 'waiting' && l && l.detail ? `${tr('act.waiting')} · ${l.detail}` : i18nStateLabel(e.state);
  const title = l && l.state === e.state ? (stateText(l) || '') : i18nStateLabel(e.state);
  return { state: e.state, text, title };
}

/**
 * The element of a participant's mark (empty without a known activity).
 * @param {number | null} sessionId
 * @param {string | null} handle
 * @returns {HTMLElement}
 */
export function participantMarkEl(sessionId, handle) {
  const el = h('span', { class: 'ppl-act' });
  setMark(el, participantMark(sessionId, handle));
  return el;
}

/**
 * @param {HTMLElement} el
 * @param {ParticipantMark | null} m
 */
function setMark(el, m) {
  el.className = 'ppl-act' + (m ? ` ${m.state}` : '');
  el.hidden = !m;
  el.textContent = m ? m.text : '';
  if (m) el.title = m.title; else el.removeAttribute('title');
}

/**
 * The speaking session is working: the icon of its message carries the ring.
 * @param {number | null | undefined} sessionId
 * @returns {boolean}
 */
export function working(sessionId) {
  const s = sessionId != null ? index.parId.get(sessionId) : null;
  return !!s && sessionActivityState(s) === 'working';
}

/** @type {ThreadItem[]} */
let knownThreads = [];
/** @type {Map<number, TransitiveEntry>} */
let transitiveMap = new Map();
/** @type {Map<number, { background_job_agents: string[] }>} */
let transitiveBgJobMap = new Map();
/** @type {Map<number, { direct: boolean, via: string | null, working_agents: string[] }>} */
let serverWorkingMap = new Map();
/** @type {Map<number, { background_job_agents: string[] }>} */
let serverBgJobMap = new Map();
let hasAuthoritativeServerWorking = false;

/**
 * Called by thread-list.js whenever the open thread list updates, so deep transitive working and background-job status stays current.
 * @param {ThreadItem[] | null | undefined} threads
 */
export function setKnownThreads(threads) {
  knownThreads = Array.isArray(threads) ? threads : [];
  if (!hasAuthoritativeServerWorking) {
    /** @type {Map<number, { direct: boolean, via: string | null, working_agents: string[] }>} */
    const nextWorking = new Map();
    /** @type {Map<number, { background_job_agents: string[] }>} */
    const nextBgJob = new Map();
    for (const t of knownThreads) {
      if (!t || t.id == null) continue;
      if (t.has_working_agent) {
        const via = typeof t.working_via === 'string' && t.working_via.trim() ? t.working_via.trim() : null;
        const agents = Array.isArray(t.working_agents) ? t.working_agents : [];
        nextWorking.set(t.id, { direct: !via, via, working_agents: agents });
      }
      if (t.has_background_job) {
        const bgAgents = Array.isArray(t.background_job_agents) ? t.background_job_agents : [];
        nextBgJob.set(t.id, { background_job_agents: bgAgents });
      }
    }
    serverWorkingMap = nextWorking;
    serverBgJobMap = nextBgJob;
  }
  recomputeTransitive();
}

function recomputeTransitive() {
  const busy = transitiveBusyThreads(knownThreads, index.parId);
  transitiveMap = busy.working;
  transitiveBgJobMap = busy.backgroundJob;
}

/**
 * Returns the active working info object for a thread ID, or null if not actively working.
 * @param {number | null | undefined} threadId
 */
export function threadWorkingState(threadId) {
  if (threadId == null) return null;
  if (hasAuthoritativeServerWorking) {
    return serverWorkingMap.get(threadId) || null;
  }
  return serverWorkingMap.get(threadId) || transitiveMap.get(threadId) || null;
}

/**
 * Returns the background-job info object for a thread ID, or null if none.
 * @param {number | null | undefined} threadId
 * @returns {{ background_job_agents: string[] } | null}
 */
export function threadBackgroundJobState(threadId) {
  if (threadId == null) return null;
  if (hasAuthoritativeServerWorking) {
    return serverBgJobMap.get(threadId) || null;
  }
  return serverBgJobMap.get(threadId) || transitiveBgJobMap.get(threadId) || null;
}

/**
 * True if at least one non-human participant is directly performing active LLM work, or transitively via its agent network or spawned sessions.
 * @param {ThreadParticipant[] | null | undefined} participants
 * @param {number | null} [threadId]
 * @param {boolean} [serverHint]
 * @returns {boolean}
 */
export function threadHasWorking(participants, threadId = null, serverHint = false) {
  if (threadId != null) {
    if (hasAuthoritativeServerWorking) {
      if (serverWorkingMap.has(threadId)) return true;
      // When the server provides authoritative working_threads, trust it so idle
      // transitions clear cleanly even before the thread list or For You refetches.
      return false;
    }
    if (serverWorkingMap.has(threadId) || transitiveMap.has(threadId)) return true;
  }
  if (serverHint) return true;
  return (participants || []).some((p) => {
    if (!p || p.agent_type === HUMAN_TYPE || p.departed_at || p.ended_at || p.session_ended_at) return false;
    if (p.session_id == null) return false;
    const s = index.parId.get(p.session_id);
    return !!(s && sessionWorking(s));
  });
}

/**
 * True if at least one non-human participant (directly or transitively) is running a background job.
 * @param {ThreadParticipant[] | null | undefined} participants
 * @param {number | null} [threadId]
 * @param {boolean} [serverHint]
 * @returns {boolean}
 */
export function threadHasBackgroundJob(participants, threadId = null, serverHint = false) {
  if (threadId != null) {
    if (hasAuthoritativeServerWorking) {
      return serverBgJobMap.has(threadId);
    }
    if (serverBgJobMap.has(threadId) || transitiveBgJobMap.has(threadId)) return true;
  }
  if (serverHint) return true;
  return (participants || []).some((p) => {
    if (!p || p.agent_type === HUMAN_TYPE || p.departed_at || p.ended_at || p.session_ended_at) return false;
    if (p.session_id == null) return false;
    const s = index.parId.get(p.session_id);
    return !!(s && sessionBackgroundJob(s));
  });
}

/**
 * Sets the thread's background-job dots (the indicator of a thread row or card) in place.
 * @param {HTMLElement | null} bgEl
 * @param {boolean} isBgJob
 * @param {number | null} tid
 * @param {MarkedEl} owner the thread's element, which may carry the label read before
 */
function setBgJobDots(bgEl, isBgJob, tid, owner) {
  if (!bgEl) return;
  bgEl.hidden = !isBgJob;
  if (isBgJob) {
    const bgInfo = threadBackgroundJobState(tid);
    const bgLabel = bgInfo ? backgroundJobLabel(bgInfo) : (owner.__bgJobLabel || tp('act.thread_bg_job'));
    bgEl.setAttribute('aria-label', bgLabel);
    bgEl.title = bgLabel;
  }
}

/**
 * Sets the marks of the open thread, thread list, and For You thread cards again, in place:
 * icon rings, participant marks, spinning diamonds, and background-job dots.
 */
function markThread() {
  recomputeTransitive();
  $$('#thread-main .msg-av[data-s]').forEach((el) => {
    const av = /** @type {HTMLElement} */ (el);
    av.classList.toggle('act-on', working(Number(av.dataset.s)));
  });
  $$('.thread-people .ppl.agent').forEach((el) => {
    const chip = /** @type {HTMLElement} */ (el);
    const m = participantMark(chip.dataset.s ? Number(chip.dataset.s) : null, chip.dataset.h ?? null);
    const mark = /** @type {HTMLElement | null} */ ($('.ppl-act', chip));
    if (mark) setMark(mark, m);
    chip.classList.toggle('is-working', !!m && m.state === 'working');
  });
  $$('.thread-item').forEach((el) => {
    const row = /** @type {MarkedEl} */ (el);
    const tid = row.dataset && row.dataset.id ? Number(row.dataset.id) : null;
    if (row.__participants || tid != null) {
      const isWorking = threadHasWorking(row.__participants, tid, !!row.__serverWorking);
      const isBgJob = !isWorking && threadHasBackgroundJob(row.__participants, tid, !!row.__serverBgJob);
      row.classList.toggle('is-working', isWorking);
      row.classList.toggle('is-bg-job', isBgJob);
      const bgEl = /** @type {HTMLElement | null} */ ($('.th-bgjob', row));
      setBgJobDots(bgEl, isBgJob, tid, row);
    }
  });
  $$('.pt-thread[data-tid]').forEach((el) => {
    const card = /** @type {MarkedEl} */ (el);
    const tid = Number(card.dataset.tid);
    if (!Number.isInteger(tid) || tid <= 0) return;
    const isWorking = threadHasWorking(null, tid, !!card.__serverWorking);
    const isBgJob = !isWorking && threadHasBackgroundJob(null, tid, !!card.__serverBgJob);
    card.classList.toggle('is-working', isWorking);
    card.classList.toggle('is-bg-job', isBgJob);
    const dz = /** @type {HTMLElement | null} */ ($('.pt-work-dz', card));
    if (dz) {
      dz.hidden = !isWorking;
      if (isWorking) {
        const info = threadWorkingState(tid);
        const label = info ? workingDiamondLabel(info) : (card.__workingLabel || tp('act.thread_working'));
        dz.setAttribute('aria-label', label);
        dz.title = label;
      }
    }
    const bgEl = /** @type {HTMLElement | null} */ ($('.pt-bgjob-dots', card));
    setBgJobDots(bgEl, isBgJob, tid, card);
  });
}

/**
 * The halo of the session labels of the Network graph, in place: green if working, amber if
 * waiting, nothing otherwise.
 */
export function markGraph() {
  $$('.glabels .glabel[data-s]').forEach((el) => {
    const label = /** @type {HTMLElement} */ (el);
    const s = index.parId.get(Number(label.dataset.s));
    const e = s ? sessionActivityState(s) : null;
    label.classList.toggle('act-working', e === 'working');
    label.classList.toggle('act-attend', e === 'waiting');
  });
  // The cards of the working sessions (network-scene.js) follow.
  dispatchEvent(new Event('odea:activite'));
}

/**
 * Started by app.js on unlock (`showApp`): first read, then a reread every 4 s while the tab
 * is visible; hidden, nothing is sent; back in the foreground or after an action in a
 * thread, direct reread.
 */
const activityGate = createRereadGate({ run: async () => { await readActivity(); } });

export function startActivity() {
  armTop();
  if (!armedAction) {
    armedAction = true;
    window.addEventListener('odea:change', (ev) => {
      const d = ev && /** @type {CustomEvent} */ (ev).detail;
      if (!d || (!d.sessions && !d.thread)) return;
      // The stream's signals are coalesced (agora#94); a user's action still rereads twice
      // (at once, then after the server settled).
      activityGate.request(d);
      if (!d.stream) setTimeout(() => { if (!document.hidden) readActivity(); }, 1500);
    });
    window.addEventListener('odea:context-filter', () => { lastTop = null; readActivity(); });
    window.addEventListener('odea:lang', () => { if (lastTop) renderTop(); });
  }
  if (timer) return;
  readActivity();
  timer = registerPoll('activity', () => { readActivity(); }, {
    intervalMs: POLL_MS,
    sse: 'slow',
    respectHidden: true,
  });
  document.addEventListener('visibilitychange', () => { if (!document.hidden) readActivity(); });
}
