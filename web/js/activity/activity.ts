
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
  activityName, topSummary, carrierSession, stateText, topText, tokensTitle, tokensPerHour } from './activity-pure.ts';
import { transitiveBusyThreads, parseServerWorkingThreads, parseServerBackgroundJobThreads,
  workingDiamondLabel, backgroundJobLabel } from './activity-threads-pure.ts';

import type { SessionActivityResponseJSON as ActivityResponse } from '../../../tests/front/types/api.generated.js';
import type {
  ActivitySession,
  ThreadItem,
  ThreadParticipant,
  KnownState,
  TopSummary,
  StateLine,
  TransitiveEntry,
} from './activity-pure.ts';

type ParticipantMark = { state: KnownState, text: string, title: string };

type MarkedEl = HTMLElement & { __participants?: ThreadParticipant[] | null, __serverWorking?: boolean, __serverBgJob?: boolean, __bgJobLabel?: string, __workingLabel?: string, __arme?: boolean };

const POLL_MS = 4000;

let timer: ReturnType<typeof registerPoll> | null = null;
let armedAction = false;
let revLast: string | null = null;
let last: ActivityResponse | null = null;
let index: ReturnType<typeof indexItems> = { parId: new Map(), parHandle: new Map() };
let lastTop: ActivityResponse | null = null;
let inProgress: Promise<ActivityResponse | null> | null = null; // shared across Sessions and top bar
// Server clock offset (ms) so durations do not depend on browser clock.
let offset = 0;

function doNow(): number { return Date.now() + offset; }

export function readActivity(opts?: import('../core/core-pure.js').ReadOptions): Promise<ActivityResponse | null> {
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

export function activityOf(id: number): StateLine | null {
  const s = index.parId.get(id);
  return s ? stateLine(s, doNow()) : null;
}

export function activitySession(id: number): ActivitySession | null { return index.parId.get(id) || null; }

export function followRevisionActivity(rev: unknown) {
  if (typeof rev !== 'string') return;
  if (revLast === null) { revLast = rev; return; }
  if (rev !== revLast) {
    revLast = rev;
    readActivity({ delayMs: 5000 });
  }
}

export function knownStates(): Map<number, KnownState> {
  const m: Map<number, KnownState> = new Map();
  for (const [id, s] of index.parId) {
    const e = sessionActivityState(s);
    if (e) m.set(id, e);
  }
  return m;
}

export function workingOnes(): Set<number> | null { return last ? workingIds(last) : null; }

function point(state: string): HTMLElement { return h('i', { class: `act-p ${state}`, 'aria-hidden': 'true' }); }

function listLine(s: ActivitySession, now: number, state: string): HTMLElement {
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

function section(title: string, sessions: ActivitySession[], now: number, state: string): HTMLElement | null {
  if (!sessions.length) return null;
  return h('div', { class: 'act-sec' },
    h('div', { class: 'act-sec-t', text: `${title} · ${sessions.length}` }),
    h('ul', { class: 'act-ls' }, sessions.map((s) => listLine(s, now, state))));
}

let popCtrl: ReturnType<typeof bindDialog> | null = null;

function closePop() {
  if (popCtrl) popCtrl.close({ restoreFocus: false });
}

function fillPop(pop: HTMLElement, r: TopSummary, now: number) {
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
  const btn = ($('#activite-btn') as HTMLElement);
  const pop = ($('#activite-pop') as HTMLElement);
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
  const btn = ($('#activite-btn') as MarkedEl | null);
  const pop = ($('#activite-pop') as HTMLElement | null);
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

function participantState(sessionId: number | null, handle: string | null): { state: KnownState, s: ActivitySession | null } | null {
  if (sessionId != null) {
    const s = index.parId.get(sessionId);
    const state = s ? sessionActivityState(s) : null;
    return state ? { state, s: s || null } : null;
  }
  const l = handle ? index.parHandle.get(handle) : null;
  const state = l ? agentState(l) : null;
  return state ? { state, s: carrierSession(l) } : null;
}

function i18nStateLabel(state: string): string {
  if (state === 'working') return tr('act.working_one');
  if (state === 'waiting') return tr('act.waiting');
  if (state === 'idle') return tr('act.idle');
  return (STATE_LABEL as Record<string, string | undefined>)[state] || '';
}

function participantMark(sessionId: number | null, handle: string | null): ParticipantMark | null {
  const e = participantState(sessionId, handle);
  if (!e) return null;
  const l = e.s ? stateLine(e.s, doNow()) : null;
  const text = e.state === 'waiting' && l && l.detail ? `${tr('act.waiting')} · ${l.detail}` : i18nStateLabel(e.state);
  const title = l && l.state === e.state ? (stateText(l) || '') : i18nStateLabel(e.state);
  return { state: e.state, text, title };
}

export function participantMarkEl(sessionId: number | null, handle: string | null): HTMLElement {
  const el = h('span', { class: 'ppl-act' });
  setMark(el, participantMark(sessionId, handle));
  return el;
}

function setMark(el: HTMLElement, m: ParticipantMark | null) {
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

export function working(sessionId: number | null | undefined): boolean {
  const s = sessionId != null ? index.parId.get(sessionId) : null;
  return !!s && sessionActivityState(s) === 'working';
}

let knownThreads: ThreadItem[] = [];
let transitiveMap: Map<number, TransitiveEntry> = new Map();
let transitiveBgJobMap: Map<number, { background_job_agents: string[] }> = new Map();
let serverWorkingMap: Map<number, { direct: boolean, via: string | null, working_agents: string[] }> = new Map();
let serverBgJobMap: Map<number, { background_job_agents: string[] }> = new Map();
let hasAuthoritativeServerWorking = false;

export function setKnownThreads(threads: ThreadItem[] | null | undefined) {
  knownThreads = Array.isArray(threads) ? threads : [];
  if (!hasAuthoritativeServerWorking) {
    const nextWorking: Map<number, { direct: boolean, via: string | null, working_agents: string[] }> = new Map();
    const nextBgJob: Map<number, { background_job_agents: string[] }> = new Map();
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

export function threadWorkingState(threadId: number | null | undefined) {
  if (threadId == null) return null;
  if (hasAuthoritativeServerWorking) {
    return serverWorkingMap.get(threadId) || null;
  }
  return serverWorkingMap.get(threadId) || transitiveMap.get(threadId) || null;
}

export function threadBackgroundJobState(threadId: number | null | undefined): { background_job_agents: string[] } | null {
  if (threadId == null) return null;
  if (hasAuthoritativeServerWorking) {
    return serverBgJobMap.get(threadId) || null;
  }
  return serverBgJobMap.get(threadId) || transitiveBgJobMap.get(threadId) || null;
}

export function threadHasWorking(participants: ThreadParticipant[] | null | undefined, threadId: number | null = null, serverHint: boolean = false): boolean {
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

export function threadHasBackgroundJob(participants: ThreadParticipant[] | null | undefined, threadId: number | null = null, serverHint: boolean = false): boolean {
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

function setBgJobDots(bgEl: HTMLElement | null, isBgJob: boolean, tid: number | null, owner: MarkedEl) {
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
    const av = (el as HTMLElement);
    av.classList.toggle('act-on', working(Number(av.dataset.s)));
  });
  $$('.thread-people .ppl.agent').forEach((el) => {
    const chip = (el as HTMLElement);
    const m = participantMark(chip.dataset.s ? Number(chip.dataset.s) : null, chip.dataset.h ?? null);
    const mark = ($('.ppl-act', chip) as HTMLElement | null);
    if (mark) setMark(mark, m);
    chip.classList.toggle('is-working', !!m && m.state === 'working');
  });
  $$('.thread-item').forEach((el) => {
    const row = (el as MarkedEl);
    const tid = row.dataset && row.dataset.id ? Number(row.dataset.id) : null;
    if (row.__participants || tid != null) {
      const isWorking = threadHasWorking(row.__participants, tid, !!row.__serverWorking);
      const isBgJob = !isWorking && threadHasBackgroundJob(row.__participants, tid, !!row.__serverBgJob);
      row.classList.toggle('is-working', isWorking);
      row.classList.toggle('is-bg-job', isBgJob);
      const bgEl = ($('.th-bgjob', row) as HTMLElement | null);
      setBgJobDots(bgEl, isBgJob, tid, row);
    }
  });
  $$('.pt-thread[data-tid]').forEach((el) => {
    const card = (el as MarkedEl);
    const tid = Number(card.dataset.tid);
    if (!Number.isInteger(tid) || tid <= 0) return;
    const isWorking = threadHasWorking(null, tid, !!card.__serverWorking);
    const isBgJob = !isWorking && threadHasBackgroundJob(null, tid, !!card.__serverBgJob);
    card.classList.toggle('is-working', isWorking);
    card.classList.toggle('is-bg-job', isBgJob);
    const dz = ($('.pt-work-dz', card) as HTMLElement | null);
    if (dz) {
      dz.hidden = !isWorking;
      if (isWorking) {
        const info = threadWorkingState(tid);
        const label = info ? workingDiamondLabel(info) : (card.__workingLabel || tp('act.thread_working'));
        dz.setAttribute('aria-label', label);
        dz.title = label;
      }
    }
    const bgEl = ($('.pt-bgjob-dots', card) as HTMLElement | null);
    setBgJobDots(bgEl, isBgJob, tid, card);
  });
}

export function markGraph() {
  $$('.glabels .glabel[data-s]').forEach((el) => {
    const label = (el as HTMLElement);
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
  deferred: () => document.hidden || (appEl as HTMLElement).hidden,
});

export function startActivity() {
  armTop();
  if (!armedAction) {
    armedAction = true;
    window.addEventListener('odea:change', (ev) => {
      const d = ev && (ev as CustomEvent).detail;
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
    if (document.hidden || (appEl as HTMLElement).hidden) return;
    activityGate.noteExternalRun();
    readActivity();
  });
}
