
import { currentContextFilter } from '../core/context-filter.js';
import { isFiltering, unfilteredPath } from '../core/context-filter-pure.js';
import { $, $$, api, appendAll, clear, h, HUMAN_TYPE, navigate } from '../core/core.js';
import { appEl } from '../shell/state.js';
import { bindDialog } from '../core/dialog.js';
import { registerPoll } from '../core/poll.js';
import { bindPopoverClamp, clampPopover } from '../shell/popover-clamp.js';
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

/** @typedef {{ state: KnownState, text: string, title: string }} ParticipantMark */

/** @typedef {HTMLElement & { __participants?: ThreadParticipant[] | null, __serverWorking?: boolean,
 *   __serverBgJob?: boolean, __bgJobLabel?: string, __workingLabel?: string, __arme?: boolean }} MarkedEl */

const POLL_MS = 4000;

/** @type {ReturnType<typeof registerPoll> | null} */
let timer = null;
let armedAction = false;
/** @type {string | null} */
let revLast = null;
/** @type {ActivityResponse | null} */
let last = null;
/** @type {ReturnType<typeof indexItems>} */
let index = { parId: new Map(), parHandle: new Map() };
/** @type {ActivityResponse | null} */
let lastTop = null;
/** @type {Promise<ActivityResponse | null> | null} */
let inProgress = null; // shared across Sessions and top bar
// Server clock offset (ms) so durations do not depend on browser clock.
let offset = 0;

/** @returns {number} */
function doNow() { return Date.now() + offset; }

/**
 * @param {import('../core/core-pure.js').ReadOptions} [opts]
 * @returns {Promise<ActivityResponse | null>}
 */
export function readActivity(opts) {
  if (inProgress) return inProgress;
  // Session/thread states are never filtered; only the top bar uses the context-filtered read.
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
 * @param {number} id
 * @returns {StateLine | null}
 */
export function activityOf(id) {
  const s = index.parId.get(id);
  return s ? stateLine(s, doNow()) : null;
}

/**
 * @param {number} id
 * @returns {ActivitySession | null}
 */
export function activitySession(id) { return index.parId.get(id) || null; }

/**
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
 * @returns {Set<number> | null}
 */
export function workingOnes() { return last ? workingIds(last, doNow()) : null; }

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
  // Keep wrap visible so phones can open "Activite maintenant" at 0; desktop hides
  // .inconnue via web/css/header-widgets.css.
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
  if (!pop.hidden) { fillPop(pop, r, now); clampPopover(pop); }
}

function armTop() {
  const btn = /** @type {MarkedEl | null} */ ($('#activite-btn'));
  const pop = /** @type {HTMLElement | null} */ ($('#activite-pop'));
  if (!btn || !pop || btn.__arme) return;
  btn.__arme = true;
  const popClamp = bindPopoverClamp(pop);
  popCtrl = bindDialog({
    trigger: btn,
    panel: pop,
    outsideIgnore: '#activite',
    initialFocus: null,
    onOpen: () => { fillPop(pop, topSummary(lastTop, doNow()), doNow()); popClamp.clamp(); },
    onClose: () => { popClamp.reset(); },
  });
}

/**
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
  const nextCls = 'ppl-act' + (m ? ` ${m.state}` : '');
  if (el.className !== nextCls) el.className = nextCls;
  if (el.hidden !== !m) el.hidden = !m;
  const nextText = m ? m.text : '';
  if (el.textContent !== nextText) el.textContent = nextText;
  if (m) {
    if (el.title !== m.title) el.title = m.title;
  } else if (el.title) {
    el.removeAttribute('title');
  }
}

/**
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
 * @param {ThreadParticipant[] | null | undefined} participants
 * @param {number | null} [threadId]
 * @param {boolean} [serverHint]
 * @returns {boolean}
 */
export function threadHasWorking(participants, threadId = null, serverHint = false) {
  if (threadId != null) {
    if (hasAuthoritativeServerWorking) {
      if (serverWorkingMap.has(threadId)) return true;
      // Trust authoritative server working_threads so idle transitions clear before list refetch.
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
 * @param {HTMLElement | null} bgEl
 * @param {boolean} isBgJob
 * @param {number | null} tid
 * @param {MarkedEl} owner
 */
function setBgJobDots(bgEl, isBgJob, tid, owner) {
  if (!bgEl) return;
  if (bgEl.hidden !== !isBgJob) bgEl.hidden = !isBgJob;
  if (isBgJob) {
    const bgInfo = threadBackgroundJobState(tid);
    const bgLabel = bgInfo ? backgroundJobLabel(bgInfo) : (owner.__bgJobLabel || tp('act.thread_bg_job'));
    if (typeof bgEl.getAttribute !== 'function' || bgEl.getAttribute('aria-label') !== bgLabel) {
      bgEl.setAttribute('aria-label', bgLabel);
    }
    if (bgEl.title !== bgLabel) bgEl.title = bgLabel;
  }
}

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

export function markGraph() {
  $$('.glabels .glabel[data-s]').forEach((el) => {
    const label = /** @type {HTMLElement} */ (el);
    const s = index.parId.get(Number(label.dataset.s));
    const e = s ? sessionActivityState(s) : null;
    label.classList.toggle('act-working', e === 'working');
    label.classList.toggle('act-attend', e === 'waiting');
  });
  // Notify network.js / network-update.js to sync working-session cards.
  dispatchEvent(new Event('odea:activite'));
}

const activityGate = createRereadGate({
  run: async () => { await readActivity(); },
  deferred: () => document.hidden || /** @type {HTMLElement} */ (appEl).hidden,
});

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
  document.addEventListener('visibilitychange', () => {
    if (document.hidden || /** @type {HTMLElement} */ (appEl).hidden) return;
    activityGate.noteExternalRun();
    readActivity();
  });
}
