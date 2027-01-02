
import { lineKey } from '../sessions/session-relays-pure.ts';
import { currentAppLanguage, tn, tp } from '../i18n/i18n-pure.ts';
import { countsBarSig } from './network-panel-diff-pure.ts';
import {
  $, $$, api, afterAction, appendAll, clear, SESSION_STATE, PL_SESSION_STATE,
  fmtHM, fmtHMS, h, now, statePoint,
} from '../core/core.ts';
import { appEl, current, lockVisible, notePulseClock, POLL_MS } from '../shell/state.ts';
import {
  graph as sharedGraph, setSceneCtx,
  updateGraph, noteOverviewMode, stepReplay,
} from './network-scene.ts';
import { recentMin, relayedText } from './network-facts.ts';
import { humLabel } from './network-names.ts';
import { clearReturnVeil, noteRead, resumeScene } from './network-bundle.ts';
import { beginNetworkOpen, markNetworkOpenStep } from './network-open-telemetry.ts';
import { consumeNetworkTabReturn, enterNetworkRedraw, noteNetworkTabReturn } from './network-redraw-telemetry.ts';
import { hoverHighlight, onNodeHover } from './network-pointer.ts';
import { keepHead } from './network-circuit-heads.ts';
import { oneProposeForOne } from './network-one-to-one.ts';
import { t as tr } from '../i18n/i18n.ts';
import { missedTick } from '../core/core-pure.ts';
import { collapseCockpit, createCockpitState, readCockpitTab } from './network-cockpit-pure.ts';
import {
  longPeriod, matchingTokensRead, queryTokens, drawnText, tokensCacheKey,
} from './network-pure.ts';
import {
  createNetworkUnread, networkUnreadSentence, updateNetworkUnread,
} from './network-unread-pure.ts';
import {
  createNetworkHiddenState, networkIsBackground, planNetworkLoad, takeNetworkCatchUp,
} from './network-hidden-pure.ts';
import { createRereadGate } from '../core/change-pure.ts';
import { contextMode } from '../core/context-filter-pure.ts';
import { currentContextFilter } from '../core/context-filter.ts';
import { readSessions } from '../sessions/session-actions.ts';
import { fmtNum } from './network-palette.ts';
import {
  boundReplay, createTimeline, renderTimeline, replayCut, replayPlaying,
  resetReplay, stopReading,
} from './network-timeline.ts';
import {
  WINDOW_HS, WINDOW_LABEL, filteredOverview, filteredWindow, getNetworkLayers,
  getWindowHours, periodLabel, sceneWindow, setNetworkLayerState, setOverviewData,
  setWindowHours, threadLiveliness,
} from './network-view-state.ts';
import {
  goUnreachable, onMonitorActivityUpdate, onMonitorFilterChange, renderMonitor,
} from './network-monitor.ts';
import {
  loadSessionsPane, renderOvSessions, renderOvThreads, renderSharingDock,
} from './network-panels.ts';
import { invalidateCircuitCrews, refreshCircuitCrews } from './network-circuit-crews-data.ts';
import { isStructureRefreshScope } from './network-circuit-crews-pure.ts';

import type { ReadOptions } from '../core/core-pure.ts';
import type { NetworkSceneCtx } from './network-graph.ts';
import type { MonitorCtx } from './network-monitor.ts';
import type { Reply, UiOverviewWindow } from '../../../tests/front/types/api.generated.js';
import type { SceneNode } from '../../../tests/front/types/network-scene.ts';
import type { PanelsCtx, StripSheet, UiSession } from '../../../tests/front/types/network-panels.ts';

type OverviewWindow = UiOverviewWindow;
type OverviewReply = Reply<'GET /api/v3/ui/overview'>;
type HistoryReply = Reply<'GET /api/v3/activity/history'>;
interface ViewGraph {
  G: { pauseAnimation(): void } | null;
  thr: OverviewWindow['thresholds'] | Record<string, never> | null;
  nodes: Map<string, SceneNode>;
  find?: (number: number | null | undefined, code: string) => { node?: SceneNode } | undefined;
  byHum?: Map<string, { node?: SceneNode }>;
}

const graph = sharedGraph as unknown as ViewGraph;

function shownWindow(): OverviewWindow | null | undefined { return filteredWindow() as OverviewWindow | null | undefined; }

let seqClean = 0;
let ovThreadSel: number | null = null;
let ovSessSel: number | null = null;
let ovSessUi: UiSession | null = null;
let stripSheet: StripSheet | null = null;

const TERMINATED_STORE = 'odea.reseau_terminees';
let showTerminated = false;
try { showTerminated = localStorage.getItem(TERMINATED_STORE) === '1'; } catch (e) {}

let cockpitState = createCockpitState(readCockpitTab(typeof localStorage === 'undefined' ? null : localStorage));

// Align 899 px threshold with `@media (max-width: 899px)` in `odea.css` and `network-scene.ts`.
const PHONE = window.matchMedia('(max-width: 899px)');

const LIST_MS = 1000;
let listedAt = 0, listLater: ReturnType<typeof setTimeout> | undefined = undefined;

const timelineCtx = {
  filteredWindow,
  isNetworkActive: () => current === 'reseau',
  onReplayChange: (w: OverviewWindow | null | undefined) => {
    const ov = filteredOverview();
    if (ov && current === 'reseau') {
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

function setNetworkLayer(key: string, value: boolean) {
  if (!setNetworkLayerState(key, value)) return;
  const ov = filteredOverview();
  if (ov && current === 'reseau') {
    updateGraph(ov);
    renderSharingDock(ov, panelsCtx);
  }
}

addEventListener('odea:context-filter', () => {
  if (current === 'reseau') loadNetwork();
});

function toggleTerminated() {
  showTerminated = !showTerminated;
  try {
    if (showTerminated) localStorage.setItem(TERMINATED_STORE, '1');
    else localStorage.removeItem(TERMINATED_STORE);
  } catch (e) {}
  if (!filteredOverview() || current !== 'reseau') return;
  const w = shownWindow();
  if (!w) return;
  renderOvSessions(w, panelsCtx);
  if (PHONE.matches) renderMonitor(w, monitorCtx);
}

function terminatedFilter(hidden: number, shown: boolean, cls: string) {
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
    const b = h('button', { type: 'button', text: WINDOW_LABEL[hours as keyof typeof WINDOW_LABEL],
      title: hours ? tp('net.win_tip', { label: WINDOW_LABEL[hours as keyof typeof WINDOW_LABEL] })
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

function setWindow(hours: number) {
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

function noteRecentUnread(parts: readonly string[] | null | undefined) {
  updateNetworkUnread(unreadState, 'recent', parts);
  renderOvUnread();
}

function noteOvFresh(err: { body?: { why?: string }; message?: string } | null) {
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

const hiddenState = createNetworkHiddenState();

function networkBackground() {
  return networkIsBackground(document.hidden, (appEl as HTMLElement).hidden);
}

const rereadGate = createRereadGate({ run: () => (current === 'reseau' ? loadNetwork() : undefined) });
afterAction('reseau', (scope) => {
  if (isStructureRefreshScope(scope)) invalidateCircuitCrews();
  if (current === 'reseau') rereadGate.request(scope);
});

document.addEventListener('visibilitychange', () => {
  if (document.hidden) return;
  const visibleAtMs = Date.now();
  setTimeout(() => {
    if (takeNetworkCatchUp(hiddenState, {
      isBackground: networkBackground(), networkActive: current === 'reseau', visibleAtMs,
    })) { noteNetworkTabReturn(); loadNetwork(); } else clearReturnVeil('no_refresh');
  }, 0);
});

export async function loadNetwork(opts?: ReadOptions) {
  if (planNetworkLoad(hiddenState, networkBackground(), Date.now()) === 'defer') { clearReturnVeil('no_refresh'); return; }
  if (current === 'reseau') beginNetworkOpen();
  const seq = ++seqClean;
  initOvPeriods();
  const mode = contextMode(currentContextFilter());
  let ov: OverviewReply;
  try {
    ov = await api('GET', `/api/v3/ui/overview?window_h=${getWindowHours()}`, undefined, opts);
  } catch (err) {
    const e = err as { status?: number; body?: { error?: string; why?: string }; message?: string };
    if (seq === seqClean) clearReturnVeil('failed');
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
  if (current === 'reseau') { markNetworkOpenStep('data_received'); noteRead(); renderNetwork(); }
  readTokens(ov, opts);
  void refreshCircuitCrews(opts);
}

const REREAD_TOKENS_MS = 60000;
let readTokensValue: { key: string; readAt: number; hist: HistoryReply; truncated: boolean } | null = null;
let flightInTokens = false;

function tokensKey() { return tokensCacheKey(getWindowHours(), contextMode(currentContextFilter())); }

function currentTokensRead() {
  return matchingTokensRead(readTokensValue, tokensKey());
}

async function readTokens(ov: { window?: OverviewWindow | null }, opts?: ReadOptions) {
  const key = tokensKey();
  if (flightInTokens || (readTokensValue && readTokensValue.key === key && Date.now() - readTokensValue.readAt < REREAD_TOKENS_MS)) return;
  const nowMs = now();
  const req = queryTokens(ov.window, Number.isFinite(nowMs) ? nowMs : Date.now());
  if (!req) return;
  flightInTokens = true;
  try {
    const hist: HistoryReply = await api('GET', `/api/v3/activity/history?since=${req.since}&step=${req.step}`, undefined, opts);
    readTokensValue = { key, readAt: Date.now(), hist, truncated: req.tronquee };
  } catch (e) {
    return;
  } finally {
    flightInTokens = false;
  }
  const curOv = filteredOverview();
  if (current !== 'reseau' || !curOv || !filteredWindow()) return;
  if (tokensKey() === key) renderTimeline(shownWindow() as Parameters<typeof renderTimeline>[0], currentTokensRead(), periodLabel);
  else readTokens(curOv, opts);
}

export function renderNetwork() {
  const ov = filteredOverview();
  if (!ov) return;
  const w = ov && ov.window as OverviewWindow | undefined;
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
    renderMonitor(w, monitorCtx);
  }
  $('#ov-grid').classList.add('phone-scene');
  if (current === 'reseau' && !document.hidden) enterNetworkRedraw();
  try { updateGraph(ov); } finally { consumeNetworkTabReturn(); }
  if (!$('#ov-drawer').hidden) loadSessionsPane(notePulseClock);
}

function recentsText(n: number) {
  return n ? tp('net.n_in_min', { n, min: recentMin() }) : null;
}

function recentsMark(n: number) {
  return n ? h('span', { class: 'cd', text: `+${n}`,
    title: tp('net.recent_msgs_tip', { msgs: tn('net.n_msgs', n), min: recentMin() }) }) : null;
}

function renderOvCounts(w: OverviewWindow) {
  const c = (w.counts || {}) as Partial<OverviewWindow['counts']>;
  const count = (n: number | undefined) => n ?? 0;
  const lang = currentAppLanguage();
  const period = periodLabel();
  const updatedText = $('#ov-updated')?.textContent || '';
  const netStats = $('#net-stats');
  const netSig = countsBarSig([lang, period, updatedText, count(c.listening), count(c.busy), count(c.silent),
    count(c.humans), count(c.threads), count(c.messages)]);
  if (netStats && (!netStats.dataset || netStats.dataset.renderSig !== netSig)) {
    if (netStats.dataset) netStats.dataset.renderSig = netSig;
    const counter = (state: keyof typeof PL_SESSION_STATE, n: number, title: string, plural = false) => h('button', { class: `ct link ct-state ct-${state}`, type: 'button',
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
      + tp('net.click_open_table', { upd: updatedText });
    appendAll(clear(netStats), [
      listening,
      count(c.busy) > 0 ? counter('occupee', count(c.busy), tp('net.cnt_busy_tip'), true) : null,
      counter('injoignable', count(c.silent), tp('net.cnt_silent_tip'), true),
      count(c.humans) > 0 ? h('span', { class: 'ct ct-state', title: tp('net.cnt_humans_tip') },
        h('span', { class: 'hm-glyph', 'aria-hidden': 'true', text: '⊙' }),
        h('b', { text: String(count(c.humans)) }),
        ` ${tp(count(c.humans) > 1 ? 'net.human_many' : 'net.human_one')}`) : null,
      h('span', { class: 'ct ct-period', title: tp('net.threads_spoke_tip', { periode: period }) },
        h('b', { text: String(count(c.threads)) }),
        ` ${tp(count(c.threads) > 1 ? 'net.active_thread_many' : 'net.active_thread_one')}`),
      h('span', { class: 'ct ct-period', title: tp('net.msgs_period_sub', { periode: period }) },
        h('b', { text: fmtNum(count(c.messages)) }),
        ` ${tp(count(c.messages) > 1 ? 'net.msg_many' : 'net.msg_one')}`)]);
  }
  const drawnCount = ((sceneWindow(w) as OverviewWindow).threads || []).length;
  const openList = (w.threads || []).filter((t) => t.state !== 'closed').length;
  const closedList = Math.max(0, count(c.threads) - openList);
  const isLong = longPeriod(w);
  const ovStats = $('#ov-stats');
  const ovSig = countsBarSig([lang, period, count(c.threads), count(c.messages), drawnCount, openList, closedList, isLong]);
  if (!ovStats || (ovStats.dataset && ovStats.dataset.renderSig === ovSig)) return;
  if (ovStats.dataset) ovStats.dataset.renderSig = ovSig;
  const drawn = drawnText(count(c.threads), drawnCount);
  const partsAccount = [tr(openList > 1 ? 'net.open_many' : 'net.open_one', { n: openList })];
  if (closedList) partsAccount.push(tr(closedList > 1 ? 'net.closed_many' : 'net.closed_one', { n: closedList }));
  const account = partsAccount.join(' · ');
  appendAll(clear(ovStats), [
    h('button', { class: 'ov-stat', type: 'button',
      title: tp('net.threads_spoke_tip', { periode: period })
        + (drawn ? tp('net.scene_draws_tip', { n: drawn.split(' ')[0] })
          + (isLong ? tp('net.scene_draws_long') : '') : '')
        + tp('net.click_list'),
      onclick: () => doOpenDrawer('fils') },
      h('b', { text: String(count(c.threads)) }),
      tr(count(c.threads) > 1 ? 'net.thread_many' : 'net.thread_one'),
      h('span', { class: 'faint', text: ` · ${account}` })),
    h('button', { class: 'ov-stat', type: 'button',
      title: tp('net.msgs_by_sess_tip', { periode: period }),
      onclick: () => doOpenDrawer('sessions') },
      h('b', { text: fmtNum(count(c.messages)) }),
      tp(count(c.messages) > 1 ? 'net.msg_many' : 'net.msg_one'))]);
}

let drawer: string | null = null;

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

export function doOpenDrawer(what: string) {
  if (ovThreadSel !== null || ovSessSel !== null) {
    ovThreadSel = null; ovSessSel = null; stripSheet = null;
    if (filteredWindow()) renderOvThreads(shownWindow() as OverviewWindow, panelsCtx);
  }
  drawer = what;
  syncDrawer();
}

function doCloseDrawer() {
  ovThreadSel = null; ovSessSel = null; stripSheet = null;
  keepHead(null);
  onNodeHover(null);
  drawer = null;
  if (filteredWindow()) renderOvThreads(shownWindow() as OverviewWindow, panelsCtx);
  syncDrawer();
}

function initView() {
  const grid = $('#ov-grid');
  if (!grid || $('#ov-frise')) return;
  const tab = (what: string, text: string) => h('button', { class: 'ov-tab', type: 'button', text: text,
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

export function openOvSheet(id: number) {
  keepHead(null);
  ovThreadSel = id;
  ovSessSel = null; stripSheet = null;
  if (filteredWindow()) renderOvThreads(shownWindow() as OverviewWindow, panelsCtx);
  syncDrawer();
}

function closeOvSheet() {
  keepHead(null);
  ovThreadSel = null;
  ovSessSel = null; stripSheet = null;
  if (filteredWindow()) renderOvThreads(shownWindow() as OverviewWindow, panelsCtx);
  syncDrawer();
}

export function openOvSessionSheet(sid: number | null | undefined) {
  if (sid === null || sid === undefined) { closeOvSheet(); return; }
  if (ovSessSel !== sid) stripSheet = null;
  ovSessSel = sid;
  keepHead(sid);
  ovThreadSel = null;
  if (filteredWindow()) renderOvThreads(shownWindow() as OverviewWindow, panelsCtx);
  syncDrawer();
  readSessions().then((r) => {
    if (ovSessSel !== sid) return;
    ovSessUi = r.parId.get(sid) || null;
    if (filteredWindow() && !stripSheet) renderOvThreads(shownWindow() as OverviewWindow, panelsCtx);
  }).catch(() => {});
}

function hlSession(session: { session_id?: number; code: string } | null) {
  if (!graph.G) return;
  hoverHighlight((session && graph.find?.(session.session_id, session.code)?.node) || null);
}

function humanHl(handle: string | null) {
  if (!graph.G) return;
  const e = handle && graph.byHum ? graph.byHum.get(handle) : null;
  hoverHighlight(e ? e.node || null : null);
}

function hlThread(id: number | null) {
  if (!graph.G) return;
  hoverHighlight(id !== null && id !== undefined ? graph.nodes.get('t:' + id) : null);
}

export function hlRow(node: SceneNode | null | undefined) {
  const key = node && node.sess ? lineKey(node.sess) : null;
  const tid = node && node.fil ? String(node.fil.id) : null;
  const hum = node && node.humain ? node.humain.handle : null;
  $$('.ov-srow', $('#ov-sess-list')).forEach((r) =>
    r.classList.toggle('hl', (!!key && r.dataset.key === key) ||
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
  if (ev.key !== 'Escape' || (appEl as HTMLElement).hidden || lockVisible()) return;
  if (!$('#ov-drawer').hidden) { ev.preventDefault(); closeDrawer(); return; }
  if (current !== 'reseau') return;
  if (ovThreadSel !== null || ovSessSel !== null) { ev.preventDefault(); closeOvSheet(); }
  else if (drawer !== null) { ev.preventDefault(); doCloseDrawer(); }
});

const sceneCtx: NetworkSceneCtx = {
  loadNetwork: loadNetwork as (opts?: unknown) => Promise<void>,
  renderNetwork,
  hlRow: hlRow as (node: unknown) => void,
  openOvSheet,
  openOvSessionSheet,
  doOpenDrawer,
  noteRecentUnread,
};
setSceneCtx(sceneCtx);

const monitorCtx: MonitorCtx = {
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

const panelsCtx: PanelsCtx = {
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
  redrawThreadsPanel: () => { if (filteredWindow()) renderOvThreads(shownWindow() as OverviewWindow, panelsCtx); },
  oneProposeForOne,
};

PHONE.addEventListener('change', () => {
  if (PHONE.matches) {
    stopReading(timelineCtx);
    resetReplay();
  }
  if (current === 'reseau') resumeScene();
  if (current === 'reseau' && filteredOverview()) renderNetwork();
});

addEventListener('odea:network-filter', () => {
  if (PHONE.matches && current === 'reseau') onMonitorFilterChange(monitorCtx);
});

addEventListener('odea:lang', renderOvUnread);

addEventListener('odea:activite', () => {
  onMonitorActivityUpdate(PHONE.matches && current === 'reseau', monitorCtx);
});
