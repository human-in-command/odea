
import { lineKey, memberKeys, sessionBook, sessionKeys } from '../sessions/session-relays-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import {
  $, sessionAddress, ageS, ago, agoView, appendAll, clear, SESSION_STATE, sessionState,
  fmtHM, h, lifeAgeS, now, doSessionName, parse, textPresence,
} from '../core/core.ts';
import { t as tr } from '../i18n/i18n.ts';
import { formatAgentAddress } from '../participants/agent-address-pure.ts';
import { networkWakeupPictogram } from '../wakeups/wakeups-display.ts';
import { dateOrTime } from '../wakeups/wakeups-display-pure.ts';
import {
  shortAge, pulsePath, classifyThreads, lastSlice, live, mainThread, initials, barLevel,
  heatLevel, actorOrder, axisMarkers, actorSeries, timelineSeries, listedSessions,
  replaySlice,
} from './network-pure.ts';
import { workingOnes } from '../activity/activity.ts';
import { createFilterBar, filterKinds, networkFilter } from './network-filter.ts';
import { filterCounts, isMonitorUnreachable, keptForState, scheduledThreads, seatedCodes } from './network-filter-pure.ts';
import { agentColor, colorsHuman, fmtNum, paletteScene, REDUCED } from './network-palette.ts';
import { hibernatedBadge, showsHibernatedBadge } from '../sessions/warm-hibernate-pure.ts';
import { showsHandingOverBadge } from '../sessions/handoff-pure.ts';
import { sessionAnswerLine } from '../sessions/session-answer-pure.ts';
import { momentLabel, replayCut, sliceText } from './network-timeline.ts';
import type { UiOverviewLast3, UiOverviewSession, UiOverviewThread, UiOverviewWindow } from '../../../tests/front/types/api.generated.js';
import type { FilterThread } from './network-filter-pure.ts';
import type { sceneWindow, filteredWindow, threadLiveliness } from './network-view-state.ts';
import type { humLabel } from './network-names.ts';
import type { NodeHuman } from '../../../tests/front/types/network-scene.ts';

const LINES_MONITOR = 6;
const NS_SVG = 'http://www.w3.org/2000/svg';

type OverviewWindow = UiOverviewWindow;
type OverviewSession = UiOverviewSession;
type OverviewThread = UiOverviewThread;

export interface MonitorCtx {
  sceneWindow: typeof sceneWindow;
  filteredWindow: typeof filteredWindow;
  threadLiveliness: typeof threadLiveliness;
  periodLabel: () => string;
  recentMin: () => number;
  recentsText: (n: number) => string | null;
  humLabel: typeof humLabel;
  getShowTerminated: () => boolean;
  terminatedFilter: (hidden: number, shown: boolean, cls: string) => HTMLElement | null;
  openOvSheet: (id: number) => void;
  openOvSessionSheet: (sid: number | null | undefined) => void;
  doOpenDrawer: (what: string) => void;
}

type Kept = { s: OverviewSession; on: string[]; whole: boolean };

interface Actor {
  name: string;
  color: string;
  series: number[] | null;
  human?: boolean;
  occupe?: boolean;
  recents: number;
  messages: number;
  derniere: number;
  sub: string;
  state: string | undefined;
  title: string;
  open?: () => void;
}

let monitorBar: ReturnType<typeof createFilterBar> | null = null;
let wMonitor: OverviewWindow | null = null;
let allUnreachable = false;

function monitorKinds(w: OverviewWindow, ctx: MonitorCtx) {
  const scene = ctx.sceneWindow(w) as OverviewWindow;
  const seated = seatedCodes(scheduledThreads(scene.threads as FilterThread[] | null));
  const drawn = scene.sessions || [];
  return { drawn, kinds: drawn.map((s) => filterKinds(s, seated)) };
}

export function renderMonitor(w: OverviewWindow, ctx: MonitorCtx) {
  const el = $('#ov-moniteur');
  if (!el) return;
  wMonitor = w;
  if (!monitorBar) monitorBar = createFilterBar('mo-filter');
  const { drawn, kinds } = monitorKinds(w, ctx);
  monitorBar.update(filterCounts(kinds), false);
  const chosen = networkFilter();
  if (chosen.size) {
    const shown: Kept[] = [];
    drawn.forEach((s, i) => {
      const on = kinds[i].filter((k) => chosen.has(k));
      if (on.length) shown.push({ s, on, whole: keptForState(on, chosen) });
    });
    const whole = new Set(shown.filter((x) => x.whole).flatMap((x) => sessionKeys(x.s)));
    const armed = chosen.has('scheduled')
      ? (scheduledThreads(w.threads as FilterThread[] | null) as OverviewThread[]) : [];
    const threads = (w.threads || []).filter((t) => t.state === 'open'
      && ((t.sessions || []).some((p) => whole.has(lineKey(p))) || memberKeys(t).some((key) => whole.has(key))
        || (armed.includes(t) && shown.some(({ s }) => sessionKeys(s).some((key) => seatedCodes([t] as unknown as FilterThread[]).has(key))))));
    appendAll(clear(el), [monitorBar.el, filteredMonitor(w, shown, armed, ctx),
      threads.length ? threadsMonitor({ ...w, threads }, ctx) : null]);
    return;
  }
  const threadList = w.threads || [];
  const sessions = w.sessions || [];
  const humans = w.humans || [];
  const min = ctx.recentMin();
  const recentCount = threadList.reduce((n, t) => n + (t.recent || 0), 0);
  const figure = (n: number, text: string, title: string, cls = '') => h('div', { class: 'mo-figure' + (cls ? ` ${cls}` : ''), title: title },
    h('b', { text: fmtNum(n) }), text);
  const head = h('section', { class: 'mo-head' },
    h('h1', { text: tp('net.mon_now') }),
    h('div', { class: 'mo-figures' },
      figure(threadList.filter((t) => t.recent > 0).length, tp('net.mon_hot_threads'),
        tp('net.mon_hot_tip', { min }), 'chaud'),
      figure(recentCount, tp('net.mon_msgs_min', { min }), tp('net.mon_msgs_tip', { min })),
      figure(sessions.filter((s) => s.recent > 0).length + humans.filter((x) => x.recent > 0).length,
        tp('net.mon_writing'), tp('net.mon_writing_tip', { min }))));
  // Put actionable working and unreachable lists first on mobile; summary stats follow below.
  appendAll(clear(el), [monitorBar.el, whoMonitor(w, ctx), unreachableMonitor(w, ctx), head,
    graphMonitor(w, ctx), threadsMonitor(w, ctx), liveMonitor(w, ctx)]);
}

export function onMonitorFilterChange(ctx: MonitorCtx) {
  if (wMonitor) renderMonitor(wMonitor, ctx);
}

export function onMonitorActivityUpdate(isPhoneActive: boolean, ctx: MonitorCtx) {
  if (networkFilter().size && isPhoneActive && wMonitor) { renderMonitor(wMonitor, ctx); return; }
  if (monitorBar && wMonitor) {
    monitorBar.update(filterCounts(monitorKinds(wMonitor, ctx).kinds), false);
  }
  const el = wMonitor && $('#ov-moniteur .mo-travaillent');
  if (el) el.replaceWith(whoMonitor(wMonitor as OverviewWindow, ctx));
}

function filteredMonitor(w: OverviewWindow, sessions: Kept[], armed: OverviewThread[], ctx: MonitorCtx) {
  if (!sessions.length) return null;
  const list = [...sessions].sort(({ s: a }, { s: b }) => (b.recent || 0) - (a.recent || 0) || (b.messages || 0) - (a.messages || 0));
  return h('section', { class: 'mo-sec' }, list.map(({ s, on, whole }) => {
    const thread = whole ? mainThread(w.threads || [], s)
      : mainThread(armed, s) || armed.find((t) => sessionKeys(s).some((key) => seatedCodes([t] as unknown as FilterThread[]).has(key)));
    return h('button', { class: 'mo-who', type: 'button', onclick: () => ctx.openOvSessionSheet(s.session_id),
      title: formatAgentAddress(s, { shortModel: false }) || sessionAddress(s), style: `--sess:${agentColor(s)};--part:0` },
    h('span', { class: 'mo-ring', 'aria-hidden': 'true' }, h('span', { text: initials(doSessionName(s)) })),
    h('span', { class: 'mo-t' }, h('b', { text: doSessionName(s) }),
      h('small', { text: thread ? thread.subject : s.machine || '' })),
    networkFilter().size < 2 ? null
      : h('span', { class: 'mo-state', text: on.map((k) => tp(`net.filter_${k}`)).join(' · ') }));
  }));
}

function unreachableMonitor(w: OverviewWindow, ctx: MonitorCtx) {
  const list = (w.sessions || []).filter((s) => isMonitorUnreachable(s, sessionState(s)))
    .sort((a, b) => lifeAgeS(a) - lifeAgeS(b));
  if (!list.length) return null;
  const seenOnes = allUnreachable ? list : list.slice(0, LINES_MONITOR);
  const remainder = list.length - seenOnes.length;
  return h('section', { class: 'mo-sec mo-inj', id: 'mo-injoignables' },
    h('h2', { class: 'mo-kicker', text: tp('net.mon_unreach', { n: list.length }) }),
    seenOnes.map((s) => h('button', { class: 'mo-who', type: 'button', onclick: () => ctx.openOvSessionSheet(s.session_id),
      title: `${formatAgentAddress(s, { shortModel: false }) || sessionAddress(s)} — ${SESSION_STATE.injoignable}` + (textPresence(s) ? `\n${textPresence(s)}` : ''),
      style: `--sess:${agentColor(s)};--part:0` },
    h('span', { class: 'mo-ring', 'aria-hidden': 'true' }, h('span', { text: initials(doSessionName(s)) })),
    h('span', { class: 'mo-t' }, h('b', { text: doSessionName(s) }),
      h('small', { text: agoView(s) || textPresence(s) || s.machine || '' })))),
    remainder > 0 ? h('button', { class: 'mo-all', type: 'button', text: tp('net.mon_more_others', { n: remainder }),
      onclick: () => { allUnreachable = true; const fw = ctx.filteredWindow() as OverviewWindow | null | undefined; if (fw) renderMonitor(fw, ctx); } }) : null);
}

export function goUnreachable(isPhone: boolean) {
  const sec = isPhone ? $('#mo-injoignables') : null;
  if (!sec) return false;
  sec.scrollIntoView({ behavior: REDUCED ? 'auto' : 'smooth', block: 'start' });
  return true;
}

function graphMonitor(w: OverviewWindow, ctx: MonitorCtx) {
  const seriesEntry = timelineSeries(w);
  const max = Math.max(0, ...seriesEntry);
  const total = seriesEntry.reduce((a, b) => a + b, 0);
  return h('section', { class: 'mo-card mo-graphe' },
    h('div', { class: 'mo-kicker' },
      h('span', { text: tp('net.mon_msgs_period', { periode: ctx.periodLabel() }) }),
      h('span', { class: 'mo-live', title: $('#ov-updated').textContent, text: tp('net.mon_live') })),
    h('div', { class: 'mo-bars', role: 'img',
      'aria-label': tp('net.mon_chart_aria', { msgs: tn('net.n_msgs', total), periode: ctx.periodLabel(), tranche: sliceText(w) }) },
    seriesEntry.map((n) => h('u', { class: `n${barLevel(n, max)}`,
      style: `height:${n && max ? Math.max(6, Math.round((n / max) * 100)) : 0}%` }))),
    h('div', { class: 'mo-axis' },
      axisMarkers(w.buckets).map((i) => h('span', { text: momentLabel(w, i) })),
      h('span', { text: tr('net.now') })));
}

function whoMonitor(w: OverviewWindow, ctx: MonitorCtx) {
  const threadList = w.threads || [];
  const threadOf = (whoItem: { code?: string; session_id?: number; handle?: string }) => { const t = mainThread(threadList, whoItem); return t ? t.subject : null; };
  const { sessions, cachees: hidden } = listedSessions(w, replaySlice(w, replayCut(), now()) as Parameters<typeof listedSessions>[1], ctx.getShowTerminated()) as { sessions: OverviewSession[]; cachees: number };
  const actors: Actor[] = [];
  const ids = workingOnes();
  const people = [...(w.humans || []), ...(w.guests || [])] as NodeHuman[];
  for (const x of people) {
    if (!x.messages && !x.recent) continue;
    const seriesEntry = actorSeries(threadList, w.buckets, { handle: x.handle });
    actors.push({ name: x.guest ? `${x.display_name || ctx.humLabel(x)} · ${tp('net.guest')}` : ctx.humLabel(x),
      color: colorsHuman({ ...x, invite: x.guest }).de, series: seriesEntry, human: true,
      recents: x.recent || 0, messages: x.messages || 0, derniere: lastSlice(seriesEntry),
      sub: threadOf({ handle: x.handle }) || (x.guest ? tp('net.guest') : tp('net.human_one')), state: tp('net.human_one'),
      title: x.guest ? tp('net.guest_handle_tip', { handle: x.handle }) : tp('net.human_handle_tip', { handle: x.handle }) });
  }
  for (const s of sessions) {
    const state = sessionState(s);
    if (!ids || !ids.has(s.session_id)) continue;
    const seriesEntry = actorSeries(threadList, w.buckets, s);
    actors.push({ name: doSessionName(s), color: agentColor(s), series: seriesEntry, occupe: state === 'occupee',
      recents: s.recent || 0, messages: s.messages || 0, derniere: lastSlice(seriesEntry),
      sub: threadOf(s) || textPresence(s) || s.machine || '',
      state: showsHibernatedBadge(s) ? hibernatedBadge(s)?.text : showsHandingOverBadge(s) ? tp('core.st_passation') : s.state === 'ended' ? tp('ss.fin_ended') : SESSION_STATE[state],
      title: `${formatAgentAddress(s, { shortModel: false }) || sessionAddress(s)} — ${showsHibernatedBadge(s) ? hibernatedBadge(s)?.tip : showsHandingOverBadge(s) ? tp('core.st_passation') : SESSION_STATE[state]}` +
        (sessionAnswerLine(s.answer) ? `\n${sessionAnswerLine(s.answer)}` : '') + (textPresence(s) ? `\n${textPresence(s)}` : ''),
      open: () => ctx.openOvSessionSheet(s.session_id) });
  }
  const totalCount = (w.sessions || []).length + (w.humans || []).length;
  const filter = ctx.terminatedFilter(hidden, sessions.some((s) => s.state === 'ended'), 'mo-all');
  const footer = totalCount ? h('button', { class: 'mo-all', type: 'button', onclick: () => ctx.doOpenDrawer('sessions'),
    text: tp('net.mon_all_sessions', { n: totalCount }) }) : null;
  if (!actors.length) {
    return h('section', { class: 'mo-sec mo-travaillent', 'data-n': '0' }, h('h2', { class: 'mo-kicker', text: tp('ss.col_work') }),
      h('div', { class: 'empty', text: tp('net.mon_none_working') }), filter, footer);
  }
  const seenOnes = actors.sort(actorOrder).slice(0, LINES_MONITOR);
  const maxMsg = Math.max(1, ...actors.map((a) => a.messages));
  const pulseMax = Math.max(0, ...seenOnes.flatMap((a) => a.series || []));
  return h('section', { class: 'mo-sec mo-travaillent', 'data-n': String(actors.filter((a) => !a.human).length) },
    h('h2', { class: 'mo-kicker', text: tp('ss.col_work') }),
    seenOnes.map((a) => h(a.open ? 'button' : 'div', {
      class: 'mo-who' + (a.human ? ' humain' : ''), type: a.open ? 'button' : null, onclick: a.open,
      title: `${a.title}\n${tp('net.msgs_on_period', { msgs: tn('net.n_msgs', a.messages), periode: ctx.periodLabel() })}`
        + (a.recents ? `\n${ctx.recentsText(a.recents)}` : ''),
      style: `--sess:${a.color};--part:${Math.max(4, Math.round((a.messages / maxMsg) * 100))}`,
    },
      h('span', { class: 'mo-ring', 'aria-hidden': 'true' }, h('span', { text: initials(a.name) })),
      h('span', { class: 'mo-t' }, h('b', { text: a.name }), h('small', { text: a.sub })),
      pulse(a.series, pulseMax),
      h('span', { class: 'mo-state' + (a.recents ? ' written' : ''),
        text: a.recents ? `+${a.recents}` : a.state }))),
    filter,
    footer);
}

function pulse(seriesEntry: number[] | null, max: number) {
  const svg = document.createElementNS(NS_SVG, 'svg');
  svg.setAttribute('class', 'mo-pulse');
  svg.setAttribute('viewBox', '0 -1 74 27');
  svg.setAttribute('preserveAspectRatio', 'none');
  svg.setAttribute('aria-hidden', 'true');
  if (seriesEntry) {
    const p = document.createElementNS(NS_SVG, 'path');
    p.setAttribute('d', pulsePath(seriesEntry, max, 74, 26));
    if (!seriesEntry.some(Boolean)) p.setAttribute('class', 'flat');
    svg.appendChild(p);
  }
  return svg;
}

function threadsMonitor(w: OverviewWindow, ctx: MonitorCtx) {
  const threadList = w.threads || [];
  const footer = threadList.length ? h('button', { class: 'mo-all', type: 'button', onclick: () => ctx.doOpenDrawer('fils'),
    text: tp('net.mon_all_threads', { n: threadList.length }) }) : null;
  if (!threadList.length) {
    return h('section', { class: 'mo-sec' }, h('h2', { class: 'mo-kicker', text: tp('net.mon_active_threads') }),
      h('div', { class: 'empty', text: tp('net.no_thread_period', { periode: ctx.periodLabel() }) }));
  }
  const ramp = paletteScene().chaleur;
  const heat = (t: OverviewThread) => ctx.threadLiveliness(t, w);
  const seenOnes = (classifyThreads(threadList, heat) as OverviewThread[]).slice(0, LINES_MONITOR);
  const hotMore = Math.max(1e-6, ...seenOnes.map(heat));
  return h('section', { class: 'mo-sec' },
    h('h2', { class: 'mo-kicker', text: tp('net.mon_active_threads') }),
    seenOnes.map((t) => {
      const T = heat(t);
      const level = heatLevel(T);
      return h('button', { class: 'mo-thread', type: 'button', onclick: () => ctx.openOvSheet(t.id),
        title: `${t.subject} · ${tp('net.msgs_on_period', { msgs: tn('net.n_msgs', t.messages), periode: ctx.periodLabel() })}`
          + (t.recent ? ` · ${ctx.recentsText(t.recent)}` : '') + ` · ${tp('net.last_msg_ago', { ago: ago(t.last_activity_at) })}` },
        h('b', { text: t.subject }),
        t.next_wakeup && t.next_wakeup.at ? h('span', { class: 'mo-wakeup' },
          networkWakeupPictogram(t.next_wakeup), dateOrTime(t.next_wakeup.at)) : null,
        h('span', { class: `mo-gauge n${level}`, style: `--chaleur:${ramp[Math.max(1, level)]}` },
          h('i', { style: `width:${Math.max(4, Math.round((T / hotMore) * 100))}%` })),
        h('span', { class: 'mo-n' + (t.recent ? ' vif' : ''),
          text: t.recent ? `+${t.recent}` : shortAge(ageS(t.last_activity_at)) }));
    }),
    footer);
}

function liveMonitor(w: OverviewWindow, ctx: MonitorCtx) {
  const book = sessionBook(w.sessions || []);
  const items = live(w.threads, LINES_MONITOR);
  if (!items.length) return null;
  return h('section', { class: 'mo-sec' },
    h('h2', { class: 'mo-kicker', text: tp('net.mon_live_feed') }),
    items.map(({ m, fil: thread }: { m: UiOverviewLast3; fil: OverviewThread }) => {
      const s = m.author_code ? book.find(m.author_session_id, m.author_code) : null;
      const name = s ? doSessionName(s)
        : m.author_name ? m.author_name.charAt(0).toUpperCase() + m.author_name.slice(1) : (m.author_code || '—');
      const d = parse(m.created_at);
      return h('button', { class: 'mo-ev', type: 'button', onclick: () => ctx.openOvSheet(thread.id),
        title: m.summary || m.excerpt || '' },
        h('span', { class: 'mo-time', text: d ? fmtHM.format(d) : '' }),
        h('span', { class: 'mo-e', 'aria-hidden': 'true' }),
        h('span', { class: 'mo-ev-t' },
          h('b', { text: name, style: s ? `color:${agentColor(s)}` : null }),
          h('span', { class: 'mo-to', text: `→ ${thread.subject}` })));
    }));
}
