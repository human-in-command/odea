/*
 * Odea v2 — the user's interface, network-monitor.js:
 * below 900 px mobile activity monitor replacing the 3D scene: quick filter bar, "Working"
 * actor list with activity pulses, unreachable sessions list, slice histogram, liveliest
 * threads, and live feed.
 *
 * Imports `network-palette.js` and `network-timeline.js`; never imports `network.js`,
 * `network-scene.js` or `network-panels.js`.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import {
  $, sessionAddress, ageS, ago, agoView, appendAll, clear, SESSION_STATE, sessionState,
  fmtHM, h, lifeAgeS, now, doSessionName, parse, textPresence,
} from '../core/core.js';
import { t as tr } from '../i18n/i18n.js';
import { formatAgentAddress } from '../participants/agent-address-pure.js';
import { networkWakeupPictogram } from '../wakeups/wakeups-display.js';
import { dateOrTime } from '../wakeups/wakeups-display-pure.js';
import {
  shortAge, pulsePath, classifyThreads, lastSlice, live, mainThread, initials, barLevel,
  heatLevel, actorOrder, axisMarkers, actorSeries, timelineSeries, listedSessions,
  replaySlice,
} from './network-pure.js';
import { workingOnes } from '../activity/activity.js';
import { createFilterBar, filterKinds, networkFilter } from './network-filter.js';
import { goneFromBar } from './network-filter-counts.js';
import { filterCounts, isMonitorUnreachable, keptForState, scheduledThreads, seatedCodes } from './network-filter-pure.js';
import { agentColor, colorsHuman, fmtNum, paletteScene, REDUCED } from './network-palette.js';
import { hibernatedBadge, showsHibernatedBadge } from '../sessions/warm-hibernate-pure.js';
import { sessionAnswerLine } from '../sessions/session-answer-pure.js';
import { momentLabel, replayCut, sliceText } from './network-timeline.js';

const LINES_MONITOR = 6;
const NS_SVG = 'http://www.w3.org/2000/svg';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewWindow} OverviewWindow */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} OverviewSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} OverviewThread */
/**
 * What the monitor asks of the view (`network.js`).
 * @typedef {{sceneWindow: typeof import('./network-view-state.js').sceneWindow,
 *   filteredWindow: typeof import('./network-view-state.js').filteredWindow,
 *   threadLiveliness: typeof import('./network-view-state.js').threadLiveliness,
 *   periodLabel: () => string, recentMin: () => number,
 *   recentsText: (n: number) => string|null,
 *   humLabel: typeof import('./network-names.js').humLabel,
 *   getShowTerminated: () => boolean,
 *   terminatedFilter: (hidden: number, shown: boolean, cls: string) => HTMLElement|null,
 *   openOvSheet: (id: number) => void,
 *   openOvSessionSheet: (sid: number|null|undefined) => void,
 *   doOpenDrawer: (what: string) => void}} MonitorCtx
 */
// the quick filter types a thread's `members` without `null`; it reads them as `|| []`
/** @typedef {import('./network-filter-pure.js').FilterThread} FilterThread */
/** A session the quick filter keeps: the filters it answers to. @typedef {{s: OverviewSession, on: string[], whole: boolean}} Kept */
/**
 * A line of "Working".
 * @typedef {{nom: string, couleur: string, serie: number[]|null, humain?: boolean, occupe?: boolean,
 *   recents: number, messages: number, derniere: number, sous: string, etat: string|undefined,
 *   titre: string, ouvrir?: () => void}} Actor
 */

/** @type {ReturnType<typeof createFilterBar>|null} */
let monitorBar = null;   // the quick filters, on top of the monitor
/** @type {OverviewWindow|null} */
let wMonitor = null;     // the monitor window, for "Working" at each activity read
let allUnreachable = false;

/** The sessions of the scene and the filters each answers to, for the bar of the monitor. */
function monitorKinds(/** @type {OverviewWindow} */ w, /** @type {MonitorCtx} */ ctx) {
  // the scene window is the served one, filtered: same shape, kept as an open record by the view
  const scene = /** @type {OverviewWindow} */ (ctx.sceneWindow(w));
  const seated = seatedCodes(scheduledThreads(/** @type {FilterThread[]|null} */ (scene.threads)));
  const drawn = (scene.sessions || []).filter((s) => !goneFromBar(s, replayCut() !== null));
  return { drawn, kinds: drawn.map((s) => /** @type {string[]} */ (filterKinds(s, seated))) };
}

export function renderMonitor(/** @type {OverviewWindow} */ w, /** @type {MonitorCtx} */ ctx) {
  const el = $('#ov-moniteur');
  if (!el) return;
  wMonitor = w;
  if (!monitorBar) monitorBar = createFilterBar('mo-filter');
  const { drawn, kinds } = monitorKinds(w, ctx); // those of the scene, like its numbers
  monitorBar.update(filterCounts(kinds), false);
  const chosen = networkFilter();
  if (chosen.size) {
    /** @type {Kept[]} */
    const shown = [];
    drawn.forEach((s, i) => {
      const on = kinds[i].filter((k) => chosen.has(k));
      if (on.length) shown.push({ s, on, whole: keptForState(on, chosen) });
    });
    const codes = new Set(shown.filter((x) => x.whole).map((x) => x.s.code));
    const armed = chosen.has('scheduled')
      ? /** @type {OverviewThread[]} */ (scheduledThreads(/** @type {FilterThread[]|null} */ (w.threads))) : [];
    const threads = (w.threads || []).filter((t) => t.state === 'open'
      && ((t.sessions || []).some((p) => codes.has(p.code)) || (t.members || []).some((c) => codes.has(c))
        || (armed.includes(t) && shown.some(({ s }) => seatedCodes(/** @type {FilterThread[]} */ ([t])).has(s.code)))));
    appendAll(clear(el), [monitorBar.el, filteredMonitor(w, shown, armed, ctx),
      threads.length ? threadsMonitor({ ...w, threads }, ctx) : null]);
    return;
  }
  const threadList = w.threads || [];
  const sessions = w.sessions || [];
  const humans = w.humans || [];
  const min = ctx.recentMin();
  const recentCount = threadList.reduce((n, t) => n + (t.recent || 0), 0);
  const figure = (/** @type {number} */ n, /** @type {string} */ text, /** @type {string} */ title, /** @type {string} */ cls = '') => h('div', { class: 'mo-figure' + (cls ? ` ${cls}` : ''), title: title },
    h('b', { text: fmtNum(n) }), text);
  const head = h('section', { class: 'mo-head' },
    h('h1', { text: tp('net.mon_now') }),
    h('div', { class: 'mo-figures' },
      figure(threadList.filter((t) => t.recent > 0).length, tp('net.mon_hot_threads'),
        tp('net.mon_hot_tip', { min }), 'chaud'),
      figure(recentCount, tp('net.mon_msgs_min', { min }), tp('net.mon_msgs_tip', { min })),
      figure(sessions.filter((s) => s.recent > 0).length + humans.filter((x) => x.recent > 0).length,
        tp('net.mon_writing'), tp('net.mon_writing_tip', { min }))));
  // act first: "Who is working" and the unreachable on top, each line opens the session
  // sheet; "Right now" and the histogram move below.
  appendAll(clear(el), [monitorBar.el, whoMonitor(w, ctx), unreachableMonitor(w, ctx), head,
    graphMonitor(w, ctx), threadsMonitor(w, ctx), liveMonitor(w, ctx)]);
}

export function onMonitorFilterChange(/** @type {MonitorCtx} */ ctx) {
  if (wMonitor) renderMonitor(wMonitor, ctx);
}

export function onMonitorActivityUpdate(/** @type {boolean} */ isPhoneActive, /** @type {MonitorCtx} */ ctx) {
  if (networkFilter().size && isPhoneActive && wMonitor) { renderMonitor(wMonitor, ctx); return; }
  if (monitorBar && wMonitor) {
    monitorBar.update(filterCounts(monitorKinds(wMonitor, ctx).kinds), false);
  }
  const el = wMonitor && $('#ov-moniteur .mo-travaillent');
  // `el` is looked up only with a window
  if (el) el.replaceWith(whoMonitor(/** @type {OverviewWindow} */ (wMonitor), ctx));
}

/**
 * The sessions the quick filter keeps, the latest to speak first; each line opens its sheet.
 * One kept for a wake-up only names a thread that has one (`armed`).
 *
 * @param {OverviewWindow} w @param {Kept[]} sessions @param {OverviewThread[]} armed
 * @param {MonitorCtx} ctx
 */
function filteredMonitor(w, sessions, armed, ctx) {
  if (!sessions.length) return null;
  const list = [...sessions].sort(({ s: a }, { s: b }) => (b.recent || 0) - (a.recent || 0) || (b.messages || 0) - (a.messages || 0));
  return h('section', { class: 'mo-sec' }, list.map(({ s, on, whole }) => {
    const thread = whole ? mainThread(w.threads || [], { code: s.code })
      : mainThread(armed, { code: s.code }) || armed.find((t) => seatedCodes(/** @type {FilterThread[]} */ ([t])).has(s.code));
    return h('button', { class: 'mo-who', type: 'button', onclick: () => ctx.openOvSessionSheet(s.session_id),
      title: formatAgentAddress(s, { shortModel: false }) || sessionAddress(s), style: `--sess:${agentColor(s)};--part:0` },
    h('span', { class: 'mo-ring', 'aria-hidden': 'true' }, h('span', { text: initials(doSessionName(s)) })),
    h('span', { class: 'mo-t' }, h('b', { text: doSessionName(s) }),
      h('small', { text: thread ? thread.subject : s.machine || '' })),
    networkFilter().size < 2 ? null
      : h('span', { class: 'mo-state', text: on.map((k) => tp(`net.filter_${k}`)).join(' · ') }));
  }));
}

/**
 * the live unreachable sessions of the period, freshest first (the table order); each line
 * opens its sheet (its threads, "End"). Six at first, "the N others" unfolds the list here.
 *
 * @param {OverviewWindow} w @param {MonitorCtx} ctx
 */
function unreachableMonitor(w, ctx) {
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
      onclick: () => { allUnreachable = true; const fw = /** @type {OverviewWindow|null|undefined} */ (ctx.filteredWindow()); if (fw) renderMonitor(fw, ctx); } }) : null);
}

/**
 * On phones, brings the list of unreachable ones on screen; false if the monitor is not
 * there (desktop) or the list is empty: the table opens.
 */
export function goUnreachable(/** @type {boolean} */ isPhone) {
  const sec = isPhone ? $('#mo-injoignables') : null;
  if (!sec) return false;
  sec.scrollIntoView({ behavior: REDUCED ? 'auto' : 'smooth', block: 'start' });
  return true;
}

/**
 * The period messages, slice by slice (like the strip).
 * @param {OverviewWindow} w @param {MonitorCtx} ctx
 */
function graphMonitor(w, ctx) {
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

/**
 * "Working": the period's humans, and the sessions that are working (the single rule of
 * activity-pure.js: a turn in progress, or a message less than 3 min old, that of the header
 * and Sessions), who wrote in the last minutes first.
 *
 * @param {OverviewWindow} w @param {MonitorCtx} ctx
 */
function whoMonitor(w, ctx) {
  const threadList = w.threads || [];
  const threadOf = (/** @type {{code?: string, handle?: string}} */ whoItem) => { const t = mainThread(threadList, whoItem); return t ? t.subject : null; };
  // `network-ended-pure.js` does not type its answer
  const { sessions, cachees: hidden } = /** @type {{sessions: OverviewSession[], cachees: number}} */ (
    // `any`: it also types `slice` from its `null` default
    listedSessions(w, /** @type {any} */ (replaySlice(w, replayCut(), now())), ctx.getShowTerminated()));
  /** @type {Actor[]} */
  const actors = [];
  const ids = workingOnes();
  // gateway guests, like humans, in amber.
  const people = /** @type {import('../../../tests/front/types/network-scene.js').NodeHuman[]} */ ([...(w.humans || []), ...(w.guests || [])]);
  for (const x of people) {
    if (!x.messages && !x.recent) continue;
    const seriesEntry = actorSeries(threadList, w.buckets, { handle: x.handle });
    actors.push({ nom: x.guest ? `${x.display_name || ctx.humLabel(x)} · ${tp('net.guest')}` : ctx.humLabel(x),
      couleur: colorsHuman({ ...x, invite: x.guest }).de, serie: seriesEntry, humain: true,
      recents: x.recent || 0, messages: x.messages || 0, derniere: lastSlice(seriesEntry),
      sous: threadOf({ handle: x.handle }) || (x.guest ? tp('net.guest') : tp('net.human_one')), etat: tp('net.human_one'),
      titre: x.guest ? tp('net.guest_handle_tip', { handle: x.handle }) : tp('net.human_handle_tip', { handle: x.handle }) });
  }
  for (const s of sessions) {
    const state = sessionState(s);
    if (!ids || !ids.has(s.session_id)) continue;
    const seriesEntry = actorSeries(threadList, w.buckets, { code: s.code });
    actors.push({ nom: doSessionName(s), couleur: agentColor(s), serie: seriesEntry, occupe: state === 'occupee',
      recents: s.recent || 0, messages: s.messages || 0, derniere: lastSlice(seriesEntry),
      sous: threadOf({ code: s.code }) || textPresence(s) || s.machine || '',
      etat: showsHibernatedBadge(s) ? hibernatedBadge(s)?.text : s.state === 'ended' ? tp('ss.fin_ended') : SESSION_STATE[state],
      titre: `${formatAgentAddress(s, { shortModel: false }) || sessionAddress(s)} — ${showsHibernatedBadge(s) ? hibernatedBadge(s)?.tip : SESSION_STATE[state]}` +
        (sessionAnswerLine(s.answer) ? `\n${sessionAnswerLine(s.answer)}` : '') + (textPresence(s) ? `\n${textPresence(s)}` : ''),
      ouvrir: () => ctx.openOvSessionSheet(s.session_id) });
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
  const pulseMax = Math.max(0, ...seenOnes.flatMap((a) => a.serie || []));
  // `data-n`: working sessions, beyond the lines shown.
  return h('section', { class: 'mo-sec mo-travaillent', 'data-n': String(actors.filter((a) => !a.humain).length) },
    h('h2', { class: 'mo-kicker', text: tp('ss.col_work') }),
    seenOnes.map((a) => h(a.ouvrir ? 'button' : 'div', {
      class: 'mo-who' + (a.humain ? ' humain' : ''), type: a.ouvrir ? 'button' : null, onclick: a.ouvrir,
      title: `${a.titre}\n${tp('net.msgs_on_period', { msgs: tn('net.n_msgs', a.messages), periode: ctx.periodLabel() })}`
        + (a.recents ? `\n${ctx.recentsText(a.recents)}` : ''),
      style: `--sess:${a.couleur};--part:${Math.max(4, Math.round((a.messages / maxMsg) * 100))}`,
    },
      h('span', { class: 'mo-ring', 'aria-hidden': 'true' }, h('span', { text: initials(a.nom) })),
      h('span', { class: 'mo-t' }, h('b', { text: a.nom }), h('small', { text: a.sous })),
      pulse(a.serie, pulseMax),
      h('span', { class: 'mo-state' + (a.recents ? ' written' : ''),
        text: a.recents ? `+${a.recents}` : a.etat }))),
    filter,
    footer);
}

function pulse(/** @type {number[]|null} */ seriesEntry, /** @type {number} */ max) {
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

/**
 * "Where it heats up": threads from the liveliest to the most dead; the gauge is their
 * liveliness, that of the diamonds and lines of the scene (same notches, same colors).
 *
 * @param {OverviewWindow} w @param {MonitorCtx} ctx
 */
function threadsMonitor(w, ctx) {
  const threadList = w.threads || [];
  const footer = threadList.length ? h('button', { class: 'mo-all', type: 'button', onclick: () => ctx.doOpenDrawer('fils'),
    text: tp('net.mon_all_threads', { n: threadList.length }) }) : null;
  if (!threadList.length) {
    return h('section', { class: 'mo-sec' }, h('h2', { class: 'mo-kicker', text: tp('net.mon_active_threads') }),
      h('div', { class: 'empty', text: tp('net.no_thread_period', { periode: ctx.periodLabel() }) }));
  }
  const ramp = paletteScene().chaleur;
  const heat = (/** @type {OverviewThread} */ t) => ctx.threadLiveliness(t, w);
  const seenOnes = /** @type {OverviewThread[]} */ (classifyThreads(threadList, heat)).slice(0, LINES_MONITOR);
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

/**
 * "Live": the last messages of the period threads (the last three of each), most recent
 * first; a message opens the thread sheet.
 *
 * @param {OverviewWindow} w @param {MonitorCtx} ctx
 */
function liveMonitor(w, ctx) {
  const byCode = new Map((w.sessions || []).map((s) => [s.code, s]));
  const items = live(w.threads, LINES_MONITOR);
  if (!items.length) return null;
  return h('section', { class: 'mo-sec' },
    h('h2', { class: 'mo-kicker', text: tp('net.mon_live_feed') }),
    items.map((/** @type {{m: import('../../../tests/front/types/api.generated.js').UiOverviewLast3, fil: OverviewThread}} */ { m, fil: thread }) => {
      const s = m.author_code ? byCode.get(m.author_code) : null;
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
