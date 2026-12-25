/*
 * Odea v2 — the user's interface, network.js:
 * the Network view orchestrator: period & overview polling, banner counters, drawer state,
 * shared scene<->list hover, heat/liveliness helpers, and unified public exports.
 *
 * Sub-modules:
 *  - `network-palette.js`: `--scene-*` CSS token palette and color resolvers
 *  - `network-timeline.js`: replayable bottom time strip and playback timer
 *  - `network-monitor.js`: below-900 px mobile activity monitor
 *  - `network-panels.js`: right drawer panels, sharing cockpit, detail sheets, presence table
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import {
  $, $$, api, afterAction, appendAll, clear, SESSION_STATE, PL_SESSION_STATE,
  fmtHM, fmtHMS, h, now, statePoint,
} from '../core/core.js';
import { appEl, current, lockVisible, notePulseClock, POLL_MS } from '../shell/state.js';
import {
  graph as sharedGraph, setSceneCtx,
  updateGraph, noteOverviewMode, stepReplay,
} from './network-scene.js';
import { recentMin, relayedText } from './network-facts.js';
import { humLabel } from './network-names.js';
import { resumeScene, sceneHidden } from './network-bundle.js';
import { hoverHighlight, onNodeHover } from './network-pointer.js';
import { keepHead } from './network-city-heads.js';
import { oneProposeForOne } from './network-one-to-one.js';
import { t as tr } from '../i18n/i18n.js';
import { missedTick } from '../core/core-pure.js';
import { collapseCockpit, createCockpitState, readCockpitTab } from './network-cockpit-pure.js';
import {
  longPeriod, matchingTokensRead, queryTokens, drawnText, tokensCacheKey,
} from './network-pure.js';
import {
  createNetworkUnread, networkUnreadSentence, updateNetworkUnread,
} from './network-unread-pure.js';
import { createRereadGate } from '../core/change-pure.js';
import { contextMode } from '../core/context-filter-pure.js';
import { currentContextFilter } from '../core/context-filter.js';
import { readSessions } from '../sessions/session-actions.js';
import { fmtNum } from './network-palette.js';
import {
  boundReplay, createTimeline, renderTimeline, replayCut, replayPlaying,
  resetReplay, stopReading,
} from './network-timeline.js';
import {
  WINDOW_HS, WINDOW_LABEL, filteredOverview, filteredWindow, getNetworkLayers,
  getWindowHours, periodLabel, sceneWindow, setNetworkLayerState, setOverviewData,
  setWindowHours, threadLiveliness,
} from './network-view-state.js';
import {
  goUnreachable, onMonitorActivityUpdate, onMonitorFilterChange, renderMonitor,
} from './network-monitor.js';
import {
  loadSessionsPane, renderOvSessions, renderOvThreads, renderSharingDock,
} from './network-panels.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewWindow} OverviewWindow */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} OverviewThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/overview'>} OverviewReply */
/** @typedef {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/activity/history'>} HistoryReply */
/** @import {SceneNode} from '../../../tests/front/types/network-scene.js' */
/** @import {PanelsCtx, StripSheet, UiSession} from '../../../tests/front/types/network-panels.js' */
/**
 * What the view reads and writes in the scene state. `any`: the 3D graph of the vendored
 * bundle has no types.
 * @typedef {{G: any, thr: OverviewWindow['thresholds']|{}|null, nodes: Map<string, SceneNode>,
 *   byCode?: Map<string, {node?: SceneNode}>, byHum?: Map<string, {node?: SceneNode}>}} ViewGraph
 */

// `network-graph.js` starts `G` and `thr` at `null` and the node maps untyped
const graph = /** @type {ViewGraph} */ (/** @type {unknown} */ (sharedGraph));

/**
 * The window of the last read. `network-view-state.js` keeps it as an open record.
 * @returns {OverviewWindow|null|undefined}
 */
function shownWindow() { return /** @type {OverviewWindow|null|undefined} */ (filteredWindow()); }

// -- the overview --------------------------------------------------------------------------

let seqClean = 0;               // a more recent read cancels the rendering of the old one

/** @type {number|null} */
let ovThreadSel = null; // thread whose sheet replaces the Threads panel
/** @type {number|null} */
let ovSessSel = null;
/** @type {UiSession|null} */
let ovSessUi = null;
/** @type {StripSheet|null} */
let stripSheet = null;  // {sid, el}

const TERMINATED_STORE = 'odea.reseau_terminees';
let showTerminated = false;
try { showTerminated = localStorage.getItem(TERMINATED_STORE) === '1'; } catch (e) { /* without ended ones */ }

let cockpitState = createCockpitState(readCockpitTab(typeof localStorage === 'undefined' ? null : localStorage));

// Note: the 899 px threshold is intentional, aligned with `@media (max-width: 899px)` in
// `odea.css` and `network-scene.js` to switch between 3D scene and monitor.
const PHONE = window.matchMedia('(max-width: 899px)');

/** During a playback, how often the list of sessions follows; when it last did, and will. */
const LIST_MS = 1000;
let listedAt = 0, listLater = /** @type {ReturnType<typeof setTimeout>|undefined} */ (undefined);

const timelineCtx = {
  filteredWindow,
  isNetworkActive: () => current === 'reseau',
  onReplayChange: (/** @type {OverviewWindow|null} */ w) => {
    const ov = filteredOverview();
    if (ov && current === 'reseau') {
      // a playback goes by too fast to read the list: it follows from time to time
      const list = () => {
        clearTimeout(listLater);
        const since = performance.now() - listedAt, draw = () => { listedAt = performance.now(); if (w) renderOvSessions(w, panelsCtx); };
        if (!replayPlaying() || since > LIST_MS) draw(); else listLater = setTimeout(draw, LIST_MS - since);
      };
      if (!stepReplay(ov, list)) { updateGraph(ov); list(); }
    }
  },
};

function collapseSharingCockpit(focusHandle = false) {
  if (!cockpitState.open) return;
  cockpitState = collapseCockpit(cockpitState);
  if (filteredOverview() && current === 'reseau') renderSharingDock(filteredOverview(), panelsCtx);
  if (focusHandle) {
    const btn = $('#ov-sharing-dock .ov-cockpit-handle');
    if (btn && !btn.hidden) btn.focus();
  }
}

addEventListener('odea:network-one2one', () => collapseSharingCockpit(false));

function setNetworkLayer(/** @type {string} */ key, /** @type {boolean} */ value) {
  if (!setNetworkLayerState(key, value)) return;
  const ov = filteredOverview();
  if (ov && current === 'reseau') {
    if (!sceneHidden()) updateGraph(ov);
    renderSharingDock(ov, panelsCtx);
  }
}

// The Work / Personal filter of the header: reread the view, the server filters it.
addEventListener('odea:context-filter', () => {
  if (current === 'reseau') loadNetwork();
});

function toggleTerminated() {
  showTerminated = !showTerminated;
  try {
    if (showTerminated) localStorage.setItem(TERMINATED_STORE, '1');
    else localStorage.removeItem(TERMINATED_STORE);
  } catch (e) { /* same */ }
  if (!filteredOverview() || current !== 'reseau') return;
  const w = shownWindow();
  if (!w) return;
  renderOvSessions(w, panelsCtx);
  if (PHONE.matches) renderMonitor(w, monitorCtx);
}

function terminatedFilter(/** @type {number} */ hidden, /** @type {boolean} */ shown, /** @type {string} */ cls) {
  if (!hidden && !shown) return null;
  return h('button', { class: cls, type: 'button', onclick: toggleTerminated,
    text: hidden ? tp('net.show_ended', { n: hidden }) : tp('net.hide_ended') });
}

function initOvPeriods() {
  const box = $('#ov-periods');
  box.hidden = WINDOW_HS.length < 2;
  if (box.hidden) return;
  if (box.firstChild) { syncOvPeriods(); return; }
  for (const hours of WINDOW_HS) {
    const b = h('button', { type: 'button', text: WINDOW_LABEL[/** @type {keyof typeof WINDOW_LABEL} */ (hours)],
      title: hours ? tp('net.win_tip', { label: WINDOW_LABEL[/** @type {keyof typeof WINDOW_LABEL} */ (hours)] })
                    : tp('net.since_first_msg') });
    b.addEventListener('click', () => setWindow(hours));
    box.appendChild(b);
  }
  syncOvPeriods();
}

function syncOvPeriods() {
  const cur = getWindowHours();
  $$('#ov-periods button').forEach((b, i) => {
    b.classList.toggle('on', WINDOW_HS[i] === cur);
    b.setAttribute('aria-pressed', WINDOW_HS[i] === cur ? 'true' : 'false');
  });
}

function setWindow(/** @type {number} */ hours) {
  if (!setWindowHours(hours)) return;
  syncOvPeriods();
  stopReading(timelineCtx);
  resetReplay();
  loadNetwork();
}

const unreadState = createNetworkUnread();

function renderOvUnread() {
  const el = $('#ov-unread');
  if (!el) return;
  const text = networkUnreadSentence(unreadState);
  el.textContent = text || '';
  el.hidden = !text;
}

/** @param {readonly string[] | null | undefined} parts */
function noteRecentUnread(parts) {
  updateNetworkUnread(unreadState, 'recent', parts);
  renderOvUnread();
}

/** @param {{body?: {why?: string}, message?: string}|null} err */
function noteOvFresh(err) {
  const el = $('#ov-updated');
  if (err) {
    const why = (err.body && err.body.why) || err.message || tp('net.unknown_err');
    el.className = 'ov-updated bad';
    el.textContent = filteredOverview() ? tp('net.upd_fail', { heure: fmtHMS.format(new Date()) }) : tp('net.upd_err', { why });
    el.title = why;
    return;
  }
  el.className = 'ov-updated';
  el.title = '';
  el.textContent = tp('net.upd_ok', { heure: fmtHM.format(new Date()), s: POLL_MS / 1000 });
}

const rereadGate = createRereadGate({ run: () => (current === 'reseau' ? loadNetwork() : undefined) });
afterAction('reseau', (scope) => { if (current === 'reseau') rereadGate.request(scope); });

/** @param {import('../core/core-pure.js').ReadOptions} [opts] */
export async function loadNetwork(opts) {
  const seq = ++seqClean;
  initOvPeriods();
  const mode = contextMode(currentContextFilter());
  /** @type {OverviewReply} */
  let ov;
  try {
    ov = await api('GET', `/api/v3/ui/overview?window_h=${getWindowHours()}`, undefined, opts);
  } catch (err) {
    // `api` throws its own error type, which carries the status and the server body
    const e = /** @type {{status?: number, body?: {error?: string, why?: string}, message?: string}} */ (err);
    if (e.status === 401 || seq !== seqClean) return;
    if (missedTick(e)) return;
    noteOvFresh(e);
    return;
  }
  if (seq !== seqClean) return;
  notePulseClock(ov);
  updateNetworkUnread(unreadState, 'overview', ov.unread);
  renderOvUnread();
  setOverviewData(ov);
  noteOverviewMode(ov, mode);
  noteOvFresh(null);
  if (current === 'reseau') renderNetwork();
  readTokens(ov, opts);
}

const REREAD_TOKENS_MS = 60000;
/** @type {{key: string, readAt: number, hist: HistoryReply, truncated: boolean}|null} */
let readTokensValue = null;     // {key, readAt, hist, truncated}
let flightInTokens = false;

/** What a token read is valid for: the period, and the Work / Personal mode it is filtered under. */
function tokensKey() { return tokensCacheKey(getWindowHours(), contextMode(currentContextFilter())); }

function currentTokensRead() {
  return matchingTokensRead(readTokensValue, tokensKey());
}

/** @param {{window?: any}} ov `any`: the window is an open record in the view state
 * @param {import('../core/core-pure.js').ReadOptions} [opts] */
async function readTokens(ov, opts) {
  const key = tokensKey();
  if (flightInTokens || (readTokensValue && readTokensValue.key === key && Date.now() - readTokensValue.readAt < REREAD_TOKENS_MS)) return;
  const nowMs = now();
  const req = queryTokens(ov.window, Number.isFinite(nowMs) ? nowMs : Date.now());
  if (!req) return;
  flightInTokens = true;
  try {
    /** @type {HistoryReply} */
    const hist = await api('GET', `/api/v3/activity/history?since=${req.since}&step=${req.step}`, undefined, opts);
    readTokensValue = { key, readAt: Date.now(), hist, truncated: req.tronquee };
  } catch (e) {
    return;
  } finally {
    flightInTokens = false;
  }
  const curOv = filteredOverview();
  if (current !== 'reseau' || !curOv || !filteredWindow()) return;
  if (tokensKey() === key) renderTimeline(shownWindow(), currentTokensRead(), periodLabel);
  else readTokens(curOv, opts);
}

export function renderNetwork() {
  const ov = filteredOverview();
  if (!ov) return;
  const w = /** @type {OverviewWindow|undefined} */ (ov && ov.window);
  if (!w) return;
  initView();
  boundReplay(w.buckets);
  renderOvCounts(w);
  renderOvSessions(w, panelsCtx);
  renderOvThreads(w, panelsCtx);
  renderSharingDock(ov, panelsCtx);
  renderTimeline(w, currentTokensRead(), periodLabel);
  syncDrawer();
  if (PHONE.matches) {
    graph.thr = w.thresholds || {};
    if (graph.G && sceneHidden()) graph.G.pauseAnimation();
    renderMonitor(w, monitorCtx);
  }
  $('#ov-grid').classList.toggle('phone-scene', !sceneHidden());
  if (!sceneHidden()) updateGraph(ov);
  if (!$('#ov-drawer').hidden) loadSessionsPane(notePulseClock);
}

function recentsText(/** @type {number} */ n) {
  return n ? tp('net.n_in_min', { n, min: recentMin() }) : null;
}

function recentsMark(/** @type {number} */ n) {
  return n ? h('span', { class: 'cd', text: `+${n}`,
    title: tp('net.recent_msgs_tip', { msgs: tn('net.n_msgs', n), min: recentMin() }) }) : null;
}

function renderOvCounts(/** @type {OverviewWindow} */ w) {
  const c = /** @type {Partial<OverviewWindow['counts']>} */ (w.counts || {});
  const count = (/** @type {number|undefined} */ n) => n ?? 0;
  const counter = (/** @type {keyof typeof PL_SESSION_STATE} */ state, /** @type {number} */ n, /** @type {string} */ title, plural = false) => h('button', { class: `ct link ct-state ct-${state}`, type: 'button',
    title: tp('net.open_table_tip', { titre: title }),
    onclick: state === 'injoignable' ? () => { if (!goUnreachable(PHONE.matches)) openDrawer(); } : openDrawer },
    statePoint(state), h('b', { text: String(n) }),
    ` ${plural && n > 1 ? PL_SESSION_STATE[state] : SESSION_STATE[state]}`);
  const summary = [
    `${count(c.busy)} ${SESSION_STATE.occupee}`,
    `${count(c.silent)} ${count(c.silent) > 1 ? PL_SESSION_STATE.injoignable : SESSION_STATE.injoignable}`,
    tn('net.n_humans', count(c.humans)),
  ].join(' · ');
  const listening = counter('ecoute', count(c.listening), tp('net.cnt_listening_tip'));
  listening.title = `${tp('net.cnt_listening_tip')}\n${summary}\n`
    + tp('net.click_open_table', { upd: $('#ov-updated').textContent });
  appendAll(clear($('#net-stats')), [
    listening,
    count(c.busy) > 0 ? counter('occupee', count(c.busy), tp('net.cnt_busy_tip'), true) : null,
    counter('injoignable', count(c.silent), tp('net.cnt_silent_tip'), true),
    count(c.humans) > 0 ? h('span', { class: 'ct ct-state', title: tp('net.cnt_humans_tip') },
      h('span', { class: 'hm-glyph', 'aria-hidden': 'true', text: '⊙' }),
      h('b', { text: String(count(c.humans)) }),
      ` ${tp(count(c.humans) > 1 ? 'net.human_many' : 'net.human_one')}`) : null,
    h('span', { class: 'ct ct-period', title: tp('net.threads_spoke_tip', { periode: periodLabel() }) },
      h('b', { text: String(count(c.threads)) }),
      ` ${tp(count(c.threads) > 1 ? 'net.active_thread_many' : 'net.active_thread_one')}`),
    h('span', { class: 'ct ct-period', title: tp('net.msgs_period_sub', { periode: periodLabel() }) },
      h('b', { text: fmtNum(count(c.messages)) }),
      ` ${tp(count(c.messages) > 1 ? 'net.msg_many' : 'net.msg_one')}`)]);
  const drawn = drawnText(count(c.threads), (/** @type {OverviewWindow} */ (sceneWindow(w)).threads || []).length);
  const openList = (w.threads || []).filter((t) => t.state !== 'closed').length;
  const closedList = Math.max(0, count(c.threads) - openList);
  const partsAccount = [tr(openList > 1 ? 'net.open_many' : 'net.open_one', { n: openList })];
  if (closedList) partsAccount.push(tr(closedList > 1 ? 'net.closed_many' : 'net.closed_one', { n: closedList }));
  const account = partsAccount.join(' · ');
  appendAll(clear($('#ov-stats')), [
    h('button', { class: 'ov-stat', type: 'button',
      title: tp('net.threads_spoke_tip', { periode: periodLabel() })
        + (drawn ? tp('net.scene_draws_tip', { n: drawn.split(' ')[0] })
          + (longPeriod(w) ? tp('net.scene_draws_long') : '') : '')
        + tp('net.click_list'),
      onclick: () => doOpenDrawer('fils') },
      h('b', { text: String(count(c.threads)) }),
      tr(count(c.threads) > 1 ? 'net.thread_many' : 'net.thread_one'),
      h('span', { class: 'faint', text: ` · ${account}` })),
    h('button', { class: 'ov-stat', type: 'button',
      title: tp('net.msgs_by_sess_tip', { periode: periodLabel() }),
      onclick: () => doOpenDrawer('sessions') },
      h('b', { text: fmtNum(count(c.messages)) }),
      tp(count(c.messages) > 1 ? 'net.msg_many' : 'net.msg_one'))]);
}

// -- the graph drawer & view initialization ------------------------------------------------

/** @type {string|null} */
let drawer = null; // 'fils' | 'sessions' | null (closed)

function syncDrawer() {
  const grid = $('#ov-grid');
  if (!grid) return;
  const view = (ovThreadSel !== null || ovSessSel !== null) ? 'fiche' : (drawer || '');
  grid.dataset.tiroir = view;
  $$('.ov-drawer-head [data-tab]').forEach((b) => {
    const on = b.dataset.tab === (view === 'fiche' ? 'fils' : view);
    b.classList.toggle('on', on);
    b.setAttribute('aria-pressed', on ? 'true' : 'false');
  });
}

export function doOpenDrawer(/** @type {string} */ what) {
  if (ovThreadSel !== null || ovSessSel !== null) {
    ovThreadSel = null; ovSessSel = null; stripSheet = null;
    if (filteredWindow()) renderOvThreads(/** @type {OverviewWindow} */ (shownWindow()), panelsCtx);
  }
  drawer = what;
  syncDrawer();
}

function doCloseDrawer() {
  ovThreadSel = null; ovSessSel = null; stripSheet = null;
  keepHead(null);
  onNodeHover(null);   // closing gives the view back: a finger never leaves a column
  drawer = null;
  if (filteredWindow()) renderOvThreads(/** @type {OverviewWindow} */ (shownWindow()), panelsCtx);
  syncDrawer();
}

function initView() {
  const grid = $('#ov-grid');
  if (!grid || $('#ov-frise')) return;
  const tab = (/** @type {string} */ what, /** @type {string} */ text) => h('button', { class: 'ov-tab', type: 'button', text: text,
    dataset: { tab: what }, onclick: () => doOpenDrawer(what) });
  $('.ov-side', grid).prepend(h('div', { class: 'ov-drawer-head' },
    tab('fils', tp('nav.threads')), tab('sessions', tp('nav.sessions')),
    h('button', { class: 'ov-drawer-close', type: 'button', 'aria-label': tp('visio.close'), text: '✕',
      onclick: doCloseDrawer })));
  grid.append(
    h('aside', { class: 'ov-sharing-dock', id: 'ov-sharing-dock', hidden: true }),
    h('div', { class: 'ov-stats', id: 'ov-stats' }),
    createTimeline(timelineCtx));
  grid.after(h('div', { class: 'ov-monitor', id: 'ov-moniteur' }));
  syncDrawer();
}

export function openOvSheet(/** @type {number} */ id) {
  keepHead(null);
  ovThreadSel = id;
  ovSessSel = null; stripSheet = null;
  if (filteredWindow()) renderOvThreads(/** @type {OverviewWindow} */ (shownWindow()), panelsCtx);
  syncDrawer();
}

function closeOvSheet() {
  keepHead(null);
  ovThreadSel = null;
  ovSessSel = null; stripSheet = null;
  if (filteredWindow()) renderOvThreads(/** @type {OverviewWindow} */ (shownWindow()), panelsCtx);
  syncDrawer();
}

export function openOvSessionSheet(/** @type {number|null|undefined} */ sid) {
  if (sid === null || sid === undefined) { closeOvSheet(); return; }
  if (ovSessSel !== sid) stripSheet = null;
  ovSessSel = sid;
  keepHead(sid);
  ovThreadSel = null;
  if (filteredWindow()) renderOvThreads(/** @type {OverviewWindow} */ (shownWindow()), panelsCtx);
  syncDrawer();
  readSessions().then((r) => {
    if (ovSessSel !== sid) return;
    ovSessUi = r.parId.get(sid) || null;
    if (filteredWindow() && !stripSheet) renderOvThreads(/** @type {OverviewWindow} */ (shownWindow()), panelsCtx);
  }).catch(() => { /* the sheet stays on the Network view */ });
}

// -- shared hover (scene <-> lists) & presence drawer --------------------------------------

function hlSession(/** @type {string|null} */ code) {
  if (!graph.G) return;
  hoverHighlight((code && graph.byCode && graph.byCode.get(code)) ? graph.byCode.get(code)?.node || null : null);
}

function humanHl(/** @type {string|null} */ handle) {
  if (!graph.G) return;
  const e = handle && graph.byHum ? graph.byHum.get(handle) : null;
  hoverHighlight(e ? e.node || null : null);
}

function hlThread(/** @type {number|null} */ id) {
  if (!graph.G) return;
  hoverHighlight(id !== null && id !== undefined ? graph.nodes.get('t:' + id) : null);
}

export function hlRow(/** @type {SceneNode|null|undefined} */ node) {
  const code = node && node.sess ? node.sess.code : null;
  const tid = node && node.fil ? String(node.fil.id) : null;
  const hum = node && node.humain ? node.humain.handle : null;
  $$('.ov-srow', $('#ov-sess-list')).forEach((r) =>
    r.classList.toggle('hl', (!!code && r.dataset.code === code) ||
                             (!!hum && r.dataset.hum === hum)));
  $$('.ov-trow', $('#ov-threads-panel')).forEach((r) =>
    r.classList.toggle('hl', !!tid && r.dataset.id === tid));
}

function openDrawer() {
  $('#ov-drawer').hidden = false;
  loadSessionsPane(notePulseClock);
}

function closeDrawer() { $('#ov-drawer').hidden = true; }

$('#ov-drawer-close').addEventListener('click', closeDrawer);

document.addEventListener('keydown', (ev) => {
  if (ev.key !== 'Escape' || /** @type {HTMLElement} */ (appEl).hidden || lockVisible()) return;
  if (!$('#ov-drawer').hidden) { ev.preventDefault(); closeDrawer(); return; }
  if (current !== 'reseau') return;
  if (ovThreadSel !== null || ovSessSel !== null) { ev.preventDefault(); closeOvSheet(); }
  else if (drawer !== null) { ev.preventDefault(); doCloseDrawer(); }
});

// -- scene, monitor and panel contexts ---------------------------------------------------

/** @type {import('./network-graph.js').NetworkSceneCtx} */
const sceneCtx = {
  // the scene context types the options and the node as `unknown`
  loadNetwork: /** @type {(opts?: unknown) => Promise<void>} */ (loadNetwork),
  renderNetwork,
  hlRow: /** @type {(node: unknown) => void} */ (hlRow),
  openOvSheet,
  openOvSessionSheet,
  doOpenDrawer,
  noteRecentUnread,
};
setSceneCtx(sceneCtx);

/** @type {import('./network-monitor.js').MonitorCtx} */
const monitorCtx = {
  sceneWindow,
  periodLabel,
  recentMin,
  recentsText,
  humLabel,
  getShowTerminated: () => showTerminated,
  terminatedFilter,
  openOvSheet,
  openOvSessionSheet,
  doOpenDrawer,
  threadLiveliness,
  filteredWindow,
};

/** @type {PanelsCtx} */
const panelsCtx = {
  periodLabel,
  getShowTerminated: () => showTerminated,
  terminatedFilter,
  recentsText,
  recentsMark,
  humLabel,
  relayedText,
  humanHl,
  hlSession,
  hlThread,
  openOvSheet,
  openOvSessionSheet,
  doOpenDrawer,
  threadLiveliness,
  filteredOverview,
  getCockpitState: () => cockpitState,
  setCockpitState: (next) => { cockpitState = next; },
  getNetworkLayers,
  setNetworkLayer,
  collapseSharingCockpit,
  getOvSessSel: () => ovSessSel,
  clearSessSel: () => { ovSessSel = null; stripSheet = null; },
  getOvThreadSel: () => ovThreadSel,
  clearThreadSel: () => { ovThreadSel = null; },
  getOvSessUi: () => ovSessUi,
  getStripSheet: () => stripSheet,
  setStripSheet: (next) => { stripSheet = next; },
  redrawThreadsPanel: () => { if (filteredWindow()) renderOvThreads(/** @type {OverviewWindow} */ (shownWindow()), panelsCtx); },
  oneProposeForOne,
};

PHONE.addEventListener('change', () => {
  if (PHONE.matches) {
    stopReading(timelineCtx);
    resetReplay();
  }
  if (!sceneHidden() && current === 'reseau') resumeScene();
  if (current === 'reseau' && filteredOverview()) renderNetwork();
});

addEventListener('odea:network-filter', () => {
  if (PHONE.matches && current === 'reseau') onMonitorFilterChange(monitorCtx);
});

addEventListener('odea:lang', renderOvUnread);

addEventListener('odea:activite', () => {
  onMonitorActivityUpdate(PHONE.matches && current === 'reseau', monitorCtx);
});
