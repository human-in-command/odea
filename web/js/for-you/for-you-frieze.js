// @ts-check

import { $, api, h } from '../core/core.js';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { rememberRefs } from '../messages/messages.js';
import { bringBackLate } from './for-you-pure.js';
import { deckEntries } from './for-you-deck-pure.js';
import { ptState, readLater, writeLater } from './for-you-shared.js';
import { followTitle, isSystemCard, systemPane, views } from './for-you-system-card.js';
import { drawCard } from './for-you-card.js';
import { dressCard, warmImages } from './for-you-card-dress.js';
import { applyNavEnter, attachAuxNav, bindCarouselGestures, buildSystemRows, createLaterUndo,
  hasCardDraft, reconcilePeeks, syncFailureBanner, syncOutsideFilter, syncPastSlot } from './for-you-rows.js';
import { buildHistoryNodes, ensureOverviewTools, syncEndCardSlot, syncToolsUI } from './for-you-overview.js';
import { syncSysNav, sysSectionOf, unshowSysSection } from './for-you-sys.js';
import { halt } from './for-you-motion.js';
import { drawFilter } from './for-you-filter.js';
import { CAROUSEL_END_KEY, CAROUSEL_PAST_SIDE, carouselBounds, carouselHistoryRows,
  carouselInitialKey, carouselPeekItems, carouselPendingRows, carouselPosition, carouselStageRoom, carouselStepKey,
  carouselTrackRows, carouselViewMode, isCarouselPendingKind } from './for-you-shape-pure.js';
import { NO_HISTORY, REQUESTS, filterRows, friezeRows, historyRefTexts, mergePage, openingKey,
  recordSettledQuestion, requestCount, selectedPastPayload, waitingKey, waitingProjects,
  waitingSignatureOf } from './for-you-frieze-pure.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */
/** @typedef {import('./for-you-frieze-pure.js').HistoryPage} HistoryPage */

const PAGE = 100;
const NEAR_ROWS = 8;

const view = {
  history: NO_HISTORY, rows: /** @type {Row[]} */ ([]), pending: /** @type {Row[]} */ ([]),
  track: /** @type {Row[]} */ ([]),
  selected: /** @type {string | null} */ (null), openedHistory: /** @type {string | null} */ (null),
  overviewTarget: /** @type {import('./for-you-shape-pure.js').OverviewGroup | null} */ (null),
  pendingScrollGroup: /** @type {import('./for-you-shape-pure.js').OverviewGroup | null} */ (null),
  mode: /** @type {'decisions' | 'history'} */ ('decisions'), project: /** @type {string | null} */ (null),
  stage: /** @type {HTMLElement | null} */ (null), peeks: /** @type {HTMLElement | null} */ (null),
  head: /** @type {HTMLElement | null} */ (null), historyBox: /** @type {HTMLElement | null} */ (null),
  histBtn: /** @type {HTMLButtonElement | null} */ (null), presentBtn: /** @type {HTMLButtonElement | null} */ (null),
  asideBtn: /** @type {HTMLButtonElement | null} */ (null),
  reading: false, again: false, epoch: 0, leaving: false, stale: false, moving: false, navDir: /** @type {-1 | 0 | 1} */ (0),
  leaveTimer: /** @type {ReturnType<typeof setTimeout> | null} */ (null),
  peeksSig: '', historySig: '', endSig: '', waitingSig: '',
  failed: /** @type {Parameters<typeof import('../core/core.js').errorBox>[0] | null} */ (null),
};

const viewportWidth = () => document.documentElement?.clientWidth || window.innerWidth || 1280;
const activeMode = () => carouselViewMode(view.mode, view.pending.length);
const stageConnected = () => !!view.stage && (view.stage.isConnected ?? !!view.stage.closest?.('#view-pourtoi'));
const clearLeaveTimer = () => { if (view.leaveTimer) { clearTimeout(view.leaveTimer); view.leaveTimer = null; } view.leaving = false; };

function syncStageHeight() {
  const layout = /** @type {HTMLElement | null} */ (view.stage?.closest?.('.pt-p2') || null);
  if (!layout?.style) return;
  const rect = view.stage?.getBoundingClientRect?.();
  const px = carouselStageRoom({ viewportHeight: window.innerHeight || 900, viewportWidth: viewportWidth(),
    stageTop: rect?.top ?? 0, stageHidden: !view.stage || view.stage.hidden });
  if (px === null) layout.style.removeProperty?.('--p2-card-h');
  else if (px !== undefined) layout.style.setProperty('--p2-card-h', `${px}px`);
}

/** @param {'first' | 'older' | 'newer'} side */
async function read(side) {
  if (view.reading) { if (side === 'first') view.again = true; return; }
  const cursor = side === 'older' ? view.history.next : side === 'newer' ? view.history.previous : null;
  if (side !== 'first' && !cursor) return;
  view.reading = true;
  let more = false;
  const epoch = view.epoch;
  const at = side === 'older' ? `&after=${cursor}` : side === 'newer' ? `&before=${cursor}` : '';
  try {
    const page = /** @type {HistoryPage} */ (await api('GET', `/api/v3/ui/for-you/history?limit=${PAGE}${at}`));
    if (epoch !== view.epoch) return;
    rememberRefs(page.refs, historyRefTexts(page));
    view.history = mergePage(view.history, page, side);
    view.failed = null;
    showFailure();
    update();
    more = side !== 'first' && (side === 'older' ? view.history.next : view.history.previous) !== cursor;
  } catch (e) {
    if (epoch !== view.epoch || e.status === 401) return;
    view.failed = e;
    view.waitingSig = '';
    showFailure();
  } finally {
    view.reading = false;
    if (view.again) { view.again = false; read('first'); }
    else if (more && side !== 'first' && stageConnected()) {
      const hist = carouselHistoryRows(view.rows);
      const atHist = hist.findIndex((r) => r.key === view.openedHistory);
      const atEdge = view.openedHistory ? (atHist >= 0 && hist.length - atHist < NEAR_ROWS)
        : (activeMode() === 'decisions' && carouselBounds(view.track, view.selected).nearPastEdge);
      if (atEdge) read('older');
    }
  }
}

const showFailure = () => syncFailureBanner(view.stage, view.failed, () => read('first'));

export function forgetFrieze() {
  halt();
  clearLeaveTimer();
  laterUndo.clear();
  roomWatch?.disconnect(); roomWatch = null;
  const zone = view.stage && $('.pt-stack', view.stage);
  if (zone && view.stage?.parentElement) { zone.remove(); view.stage.before(zone); }
  const sel = ['.pt-fr-head-bar', '.p2-carousel-stage', '.p2-history-panel', '.pt-fr-past',
    '.pt-fr-sys', '.p2-end-card', '.pt-fr-failed', '.pt-fr-undo-bar', '.p2-hist-btn', '.p2-present-btn', '.p2-aside-btn']
    .map((s) => `#view-pourtoi ${s}`).join(',');
  for (const node of document.querySelectorAll(sel)) node.remove();
  Object.assign(view, { epoch: view.epoch + 1, history: NO_HISTORY, rows: [], pending: [], track: [], selected: null,
    openedHistory: null, overviewTarget: null, pendingScrollGroup: null, mode: 'decisions', project: null, stage: null,
    peeks: null, head: null, historyBox: null, histBtn: null, presentBtn: null, asideBtn: null, peeksSig: '',
    historySig: '', endSig: '', waitingSig: '', failed: null, leaving: false, stale: false, moving: false, navDir: 0 });
  cards.reset(); ptState.openInfo = false;
}

const laterUndo = createLaterUndo({
  geometry: () => ({ stacked: viewportWidth() < 1280, below: 0, bottom: 0, stageTop: 0 }),
  list: () => view.stage?.parentElement || null,
  openCard,
  findRow: (rid) => view.rows.find((r) => r.rid === rid) || buildRows().find((r) => r.rid === rid),
  restore(row) {
    if (row.rid == null) return;
    writeLater(bringBackLate(readLater(), row.rid));
    view.mode = 'decisions';
    view.openedHistory = null;
    view.rows = shownRows();
    view.pending = carouselPendingRows(view.rows);
    if (view.rows.some((r) => r.key === row.key)) { openRow(row.key); return; }
    const zone = $('#view-pourtoi .pt-stack');
    if (zone) { ptState.current = row.rid; drawCard(zone); update(); }
  },
});

export const offerLaterUndo = (/** @type {number} */ rid) => laterUndo.offer(rid);

const systemRows = () => buildSystemRows(ptState.data, views());

function buildRows() {
  const data = ptState.data;
  const place = (/** @type {{request_id: number}} */ q) => {
    const at = ptState.order.indexOf(q.request_id);
    return at < 0 ? ptState.order.length : at;
  };
  const waiting = (data ? [...data.questions, ...deckEntries(data)] : []).sort((a, b) => place(a) - place(b));
  return friezeRows(view.history, {
    waiting: /** @type {Parameters<typeof friezeRows>[1]['waiting']} */ (waiting),
    later: readLater(), done: ptState.done, system: systemRows(),
  }, (group) => tp(`frise.group_${group}`));
}

function shownRows() {
  const all = buildRows();
  const gone = view.project === REQUESTS ? !requestCount(all)
    : !waitingProjects(all).some((p) => p.name === view.project);
  if (view.project && gone) view.project = null;
  const rows = filterRows(all, view.project);
  if (rows.some((r) => r.key === view.selected)) return rows;
  const kept = cards.kept(view.selected) || (hasCardDraft() && all.find((r) => r.key === view.selected));
  return kept ? [kept, ...rows] : rows;
}

function ensureSelected() {
  if (view.openedHistory && view.rows.some((r) => r.key === view.openedHistory)) return;
  view.openedHistory = null;
  if (view.track.some((r) => r.key === view.selected) || cards.kept(view.selected)) return;
  if (view.selected === CAROUSEL_END_KEY && view.pending.length > 0) {
    view.navDir = /** @type {-1 | 1} */ (-CAROUSEL_PAST_SIDE);
  }
  const openKey = openingKey(view.rows);
  view.selected = openKey && view.pending.some((r) => r.key === openKey) ? openKey : carouselInitialKey(view.track);
}

/** @param {number} wait @param {() => void} after */
export const deferLeave = (wait, after) => {
  clearLeaveTimer();
  view.leaving = true;
  view.leaveTimer = setTimeout(() => { clearLeaveTimer(); after(); if (view.stale && stageConnected()) update(); }, wait);
};

/** @param {import('./for-you-sections-pure.js').Question | null} q @param {import('./for-you-shared.js').QuestionSettlement | null} [settlement] */
export function settleQuestion(q, settlement = null) {
  if (q && settlement) view.history = recordSettledQuestion(view.history, q, settlement);
  if (q && view.selected === `q${q.request_id}`) {
    openCard()?.classList.add('p2-card-validated');
    view.selected = null;
    view.navDir = /** @type {-1 | 1} */ (-CAROUSEL_PAST_SIDE);
  }
}
function drawHead() {
  if (!view.head) return;
  const rows = buildRows();
  const w = viewportWidth();
  drawFilter(view.head, requestCount(rows), waitingProjects(rows), view.project,
    { width: Math.min(w, 720), menu: false, scroll: w <= 760 }, (name) => { view.project = name; view.openedHistory = null; update(); });
  view.head.hidden = !view.head.firstChild;
}

/** @param {import('./for-you-shape-pure.js').OverviewGroup} group */
function openOverviewAt(group) {
  view.mode = 'history'; view.openedHistory = null; view.overviewTarget = group; view.pendingScrollGroup = group;
  if (!view.history.items.length) read('first');
  update();
}

/** @param {'decisions' | 'history'} mode */
function syncHeroTools(mode) {
  const tools = ensureOverviewTools(view, {
    onPresent: openRow, onAside: () => openOverviewAt('aside'), onUnanswered: () => openOverviewAt('unanswered'),
    onHistory: () => {
      view.mode = activeMode() === 'history' ? 'decisions' : 'history';
      view.overviewTarget = null; view.pendingScrollGroup = null; view.openedHistory = null;
      if (view.mode === 'history' && !view.history.items.length) read('first');
      update();
    },
  });
  syncToolsUI({
    ...tools, asideCount: view.rows.filter((r) => r.kind === 'later').length, overviewGroup: view.overviewTarget,
    mode, openedHistory: view.openedHistory, pos: carouselPosition(view.pending, view.selected),
    pendingCount: view.pending.length,
    inPending: mode === 'decisions' && !view.openedHistory && view.pending.some((r) => r.key === view.selected),
    bounds: carouselBounds(view.track, view.selected),
  });
}

/** @param {'decisions' | 'history'} mode */
function renderPeeks(mode) {
  if (!view.peeks || !view.stage) return;
  if (mode !== 'decisions' || view.openedHistory) {
    view.stage.dataset.depth = '0';
    if (view.peeksSig !== '') { view.peeksSig = ''; view.peeks.replaceChildren(); }
    return;
  }
  const width = viewportWidth();
  const items = carouselPeekItems(view.track, view.selected, width);
  const maxDepth = items.reduce((m, it) => Math.max(m, it.depth), 0);
  const sig = JSON.stringify([width, items.map(({ row, slot, side }) =>
    [slot, side, row.key, row.kind, row.by || '', row.subject, row.author, row.answer || '', row.title, row.color || ''])]);
  view.stage.dataset.depth = String(maxDepth);
  if (sig === view.peeksSig) return;
  const hadPeeks = view.peeksSig !== '';
  view.peeksSig = sig;
  reconcilePeeks(view.peeks, items, width, openRow, hadPeeks);
}

/** @param {'decisions' | 'history'} mode */
function renderHistory(mode) {
  const box = view.historyBox;
  if (!box) return;
  const showList = mode === 'history' && !view.openedHistory;
  box.hidden = !showList;
  if (!showList) return;
  const histRows = carouselHistoryRows(view.rows);
  const laterIds = readLater();
  const sig = JSON.stringify([view.pending.length, laterIds, ptState.done.size,
    view.rows.filter((r) => isCarouselPendingKind(r.kind) || r.kind === 'later' || r.kind === 'past')
      .map((r) => [r.key, r.kind, r.asideOrigin || '', r.title, r.subject, r.author, r.answer, r.by, r.at]),
    !!view.history.next, view.reading, currentAppLanguage()]);
  if (sig !== view.historySig) {
    view.historySig = sig;
    box.replaceChildren(...buildHistoryNodes({
      pendingCount: view.pending.length, laterIds, doneCount: ptState.done.size, rows: view.rows, histRows,
      hasMore: !!view.history.next, reading: view.reading,
    onResumeLater: () => {
      view.mode = 'decisions'; view.openedHistory = null; view.overviewTarget = null; view.pendingScrollGroup = null;
      const zone = $('#view-pourtoi .pt-stack'); if (zone) drawCard(zone); update();
    },
    onOpenRow: openHistoryRow, onLoadMore: () => read('older'),
  }));
  }
  if (view.pendingScrollGroup) {
    const sec = box.querySelector(`[data-overview-group="${view.pendingScrollGroup}"]`);
    if (sec) { sec.scrollIntoView?.({ block: 'start' }); view.pendingScrollGroup = null; }
  }
}

/** @param {string} key */
function openHistoryRow(key) {
  const row = view.rows.find((r) => r.key === key);
  if (!row) return;
  if (isCarouselPendingKind(row.kind)) { openRow(key); return; }
  if (row.kind === 'later' && row.asideOrigin !== 'reminded' && row.rid != null) {
    writeLater(bringBackLate(readLater(), row.rid)); ptState.current = row.rid;
    const zone = $('#view-pourtoi .pt-stack'); if (zone) drawCard(zone);
    syncTrack();
    const refreshed = view.track.find((r) => r.key === key) || view.rows.find((r) => r.key === key);
    if (refreshed && refreshed.kind !== 'later') { openRow(key); return; }
  }
  view.mode = 'history'; view.openedHistory = key; view.selected = key; update();
}

function openCard() {
  return $('#view-pourtoi .p2-carousel-stage .pt-fr-past')
    || $('#view-pourtoi .p2-carousel-stage .pt-fr-sys')
    || $('#view-pourtoi .p2-carousel-stage .p2-end-card')
    || $('#view-pourtoi .pt-fr-shown')
    || $('#view-pourtoi .pt-stack:not([hidden]) .pt-card.above');
}

/** @param {Row | undefined} row */
function drawOpen(row) {
  const card = openCard();
  if (!card || !row) return;
  const bounds = carouselBounds(view.track, row.key);
  if (card.classList.contains('pt-card')) {
    card.classList.add('p2-card');
    if (row.kind === 'past' || isSystemCard(row) || (row.kind === 'later' && !!view.openedHistory)) {
      attachAuxNav(card, row, {
        inCarousel: !view.openedHistory,
        hasPrev: bounds.hasPrev,
        hasNext: bounds.hasNext,
        histPast: [...view.rows.filter((r) => r.kind === 'later' && r.asideOrigin === 'reminded'),
          ...carouselHistoryRows(view.rows).filter((r) => r.kind === 'past')],
        onBack: () => { view.openedHistory = null; update(); },
        onOpen: openHistoryRow,
        onMove: move,
      });
    }
    dressCard(card, row);
    if (row.kind === 'waiting' || row.kind === 'later') {
      const prevBtn = /** @type {HTMLButtonElement | null} */ ($('.pt-actions .pt-g.prec', card));
      const nextBtn = /** @type {HTMLButtonElement | null} */ ($('.pt-actions .pt-g.suiv', card));
      if (prevBtn) prevBtn.disabled = !bounds.hasPrev;
      if (nextBtn) nextBtn.disabled = !bounds.hasNext;
    }
    syncOutsideFilter(card, row, view.project);
  }
  applyNavEnter(card, view.navDir);
  view.navDir = 0;
  for (const step of /** @type {const} */ ([-1, 1])) {
    const key = carouselStepKey(view.track, row.key, step);
    prepare(key ? view.track.find((r) => r.key === key) : undefined);
  }
}

/** @param {Row | undefined} row */
function prepare(row) {
  const q = row?.rid != null && (ptState.data?.questions.find((x) => x.request_id === row.rid)
    || view.history.items.find((x) => x.request_id === row.rid));
  if (q) warmImages(q.content);
}

/** @param {'decisions' | 'history'} mode */
function showSelected(mode) {
  const main = $('#view-pourtoi .pt-main');
  const stage = view.stage;
  const zone = stage && $('.pt-stack', stage);
  if (!main || !stage || !zone) return;
  const row = view.openedHistory ? view.rows.find((r) => r.key === view.openedHistory)
    : mode === 'decisions'
      ? (view.track.find((r) => r.key === view.selected) || cards.kept(view.selected) || view.track[0])
      : undefined;
  const section = row && row.kind === 'system' && !row.card ? sysSectionOf(row) : null;
  for (const old of main.querySelectorAll('.pt-fr-shown')) if (old !== section) unshowSysSection(/** @type {HTMLElement} */ (old));
  if (!row) {
    for (const old of stage.querySelectorAll(':scope > .pt-fr-past, :scope > .p2-end-card')) old.remove();
    view.endSig = '';
    cards.show(stage, zone, undefined);
    zone.hidden = true;
    stage.hidden = true;
    return;
  }
  stage.hidden = false;
  if (row.kind === 'end') {
    for (const old of stage.querySelectorAll(':scope > .pt-fr-past')) old.remove();
    cards.show(stage, zone, undefined);
    zone.hidden = true;
    const bounds = carouselBounds(view.track, CAROUSEL_END_KEY);
    view.endSig = syncEndCardSlot(stage, zone, {
      laterIds: readLater(),
      remindedCount: view.rows.filter((r) => r.kind === 'later' && r.asideOrigin === 'reminded').length,
      doneCount: ptState.done.size, hasPrev: bounds.hasPrev, hasNext: bounds.hasNext,
      prevSig: view.endSig, onMove: move,
      onResumeLater: () => { view.mode = 'decisions'; view.openedHistory = null; view.selected = null; drawCard(zone); update(); },
    });
    drawOpen(row);
    return;
  }
  for (const old of stage.querySelectorAll(':scope > .p2-end-card')) old.remove();
  view.endSig = '';
  const shown = /** @type {HTMLElement | null} */ ($('.pt-card.above', zone));
  if (row.rid != null && (row.kind === 'waiting' || (row.kind === 'later' && ptState.order.includes(row.rid)))
    && (ptState.current !== row.rid || Number(shown?.dataset.rid) !== row.rid)) {
    ptState.current = row.rid;
    const wasMoving = view.moving;
    view.moving = true;
    try { drawCard(zone); } finally { view.moving = wasMoving; }
  }
  if (section) syncSysNav(section, carouselBounds(view.track, row.key), view.track.length, move, stage, zone);
  const payload = selectedPastPayload(row, view.history, ptState.data?.questions || []);
  syncPastSlot(stage, zone, row, payload);
  const card = cards.show(stage, zone, row);
  zone.hidden = !!payload || card || !!section || row.kind === 'system';
  drawOpen(row);
}

function syncTrack() {
  view.rows = shownRows();
  view.pending = carouselPendingRows(view.rows);
  view.track = carouselTrackRows(view.rows);
}

function update() {
  if (view.leaving) { view.stale = true; return; }
  view.stale = false;
  cards.watch(view.pending.find((r) => r.key === view.selected), buildRows);
  syncTrack();
  ensureSelected();
  const mode = activeMode();
  view.stage?.parentElement?.parentElement?.classList.toggle('pt-bare', !view.pending.length);
  drawHead();
  syncHeroTools(mode);
  renderPeeks(mode);
  renderHistory(mode);
  showSelected(mode);
  followTitle(mode === 'decisions' && !view.openedHistory ? currentRow() : undefined);
  syncStageHeight();
  requestAnimationFrame?.(syncStageHeight);
  laterUndo.paint();
  if (mode === 'decisions' && !view.openedHistory && carouselBounds(view.track, view.selected).nearPastEdge
    && view.history.next && !view.reading && stageConnected()) {
    read('older');
  }
}

const currentRow = () => view.track.find((r) => r.key === view.selected) || cards.kept(view.selected) || undefined;

const nextPendingFrom = (/** @type {string} */ key) => carouselStepKey(view.track, key, 1)
  || view.pending.find((r) => r.key !== key)?.key || null;

const cards = systemPane({
  open: currentRow,
  nextFrom: (key) => (view.selected === key ? nextPendingFrom(key) : null),
  leave: leaveFor, update,
  show: () => showSelected(activeMode()),
  resized: () => drawOpen(currentRow()),
});

/** @param {number} rid */
export function followingRow(rid) {
  if (!stageConnected() || !$('#view-pourtoi.on')) return null;
  const cur = view.pending.find((r) => r.key === view.selected);
  return cur?.rid === rid ? nextPendingFrom(cur.key) : null;
}

/** @param {string} key @param {number} [wait] */
export function leaveFor(key, wait = 0) {
  clearLeaveTimer();
  view.leaving = true;
  const go = () => {
    clearLeaveTimer(); syncTrack();
    const hasKey = view.track.some((r) => r.key === key) || view.rows.some((r) => r.key === key);
    if (hasKey) openRow(key);
    if (view.stale || !view.track.some((r) => r.key === view.selected)) update();
    ptState.callbacks.ptUpdateOnPlace?.();
  };
  if (wait) view.leaveTimer = setTimeout(go, wait); else go();
}

/** @param {string} key @param {-1 | 0 | 1} [dir] */
export function openRow(key, dir = 0) {
  clearLeaveTimer();
  const row = view.track.find((r) => r.key === key) || view.rows.find((r) => r.key === key);
  if (!row || row.kind === 'head') return;
  if (key !== view.selected) laterUndo.consumeOpening(true);
  if (row.kind === 'later') { openHistoryRow(key); return; }
  const section = row.kind === 'system' && !row.card ? sysSectionOf(row) : null;
  if (row.kind === 'system' && !row.card && !section) {
    const target = row.target ? $(`#view-pourtoi ${row.target}`) : null;
    if (target) {
      target.scrollIntoView?.({ block: 'center' });
      target.classList.add('pt-fr-flash');
      setTimeout(() => target.classList.remove('pt-fr-flash'), 1600);
    }
    return;
  }
  const fromIdx = view.track.findIndex((r) => r.key === view.selected);
  const toIdx = view.track.findIndex((r) => r.key === row.key);
  view.navDir = dir || (fromIdx >= 0 && toIdx >= 0 && fromIdx !== toIdx ? (toIdx < fromIdx ? -1 : 1) : view.navDir);
  view.moving = true;
  try {
    view.mode = 'decisions'; view.openedHistory = null; view.overviewTarget = null; view.pendingScrollGroup = null;
    view.selected = row.key;
    const zone = $('#view-pourtoi .pt-stack');
    if (row.rid != null && zone && row.kind === 'waiting') { ptState.current = row.rid; drawCard(zone); }
    update();
  } finally { view.moving = false; }
}

function followTop() {
  laterUndo.consumeOpening(false);
  const rid = ptState.current;
  const row = view.rows.find((r) => r.rid === rid);
  const chosen = view.track.find((r) => r.key === view.selected) || cards.kept(view.selected);
  const held = !!view.openedHistory || (!!chosen && (chosen.kind === 'past'
    || isSystemCard(chosen) || (chosen.kind === 'system' && !!chosen.urgent)));
  if (row && isCarouselPendingKind(row.kind) && !held) view.selected = row.key;
  update();
}

export function followPile() { if (view.stage && !view.moving && !view.leaving) followTop(); }

export function travelPile(/** @type {() => void} */ after) { after(); if (view.stage) followTop(); }

/** @param {number} step */
export function move(step) {
  if (view.openedHistory) {
    const histPast = carouselHistoryRows(view.rows).filter((r) => r.kind === 'past');
    const idx = histPast.findIndex((r) => r.key === view.openedHistory);
    const next = idx >= 0 ? histPast[idx + (step < 0 ? -1 : 1)] : null;
    if (next) openHistoryRow(next.key);
    return;
  }
  const dir = step < 0 ? -1 : 1;
  const key = carouselStepKey(view.track, view.selected, dir);
  if (key) openRow(key, dir);
}

/** @param {KeyboardEvent} ev */
function onKey(ev) {
  if (ev.defaultPrevented || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  if (!stageConnected() || !$('#view-pourtoi.on .pt-p2')) return;
  if (ev.key === 'Escape' && view.openedHistory) {
    ev.preventDefault();
    view.openedHistory = null;
    update();
    return;
  }
  if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(ev.key)) return;
  const held = /** @type {Element} */ (ev.target).closest?.('input, textarea, select, [contenteditable], [role="dialog"], dialog, [role="menu"]');
  if (held) return;
  ev.preventDefault();
  move(ev.key === 'ArrowLeft' || ev.key === 'ArrowUp' ? -1 : 1);
}

document.addEventListener('keydown', onKey);

/** @param {HTMLElement} layout @param {boolean} [arriving] */
export function mountFrieze(layout, arriving = false) {
  if (!ptState.data) return;
  const main = $('.pt-main', layout);
  const zone = main && $('.pt-stack', main);
  if (!main || !zone) return;
  clearLeaveTimer();
  view.stale = false;
  if (arriving && !hasCardDraft()) {
    view.mode = 'decisions'; view.openedHistory = null;
    const open = view.pending.find((r) => r.key === view.selected);
    if (!open || view.rows.some((r) => r.urgent && r !== open)) view.selected = null;
  }
  layout.classList.add('pt-p2');
  watchRoom();
  const head = view.head || (view.head = h('div', { class: 'pt-fr-head-bar' }));
  const stage = view.stage || (view.stage = h('div', { class: 'p2-carousel-stage' }));
  const peeks = view.peeks || (view.peeks = h('div', { class: 'p2-peeks' }));
  const historyBox = view.historyBox || (view.historyBox = h('div', { class: 'p2-history-panel', hidden: true }));
  if (stage.parentElement !== main || zone.parentElement !== stage) {
    if (stage.parentElement !== main) zone.before(head, stage, historyBox);
    stage.replaceChildren(peeks, zone);
    bindCarouselGestures(stage, move);
    peeks.replaceChildren(); historyBox.replaceChildren(); historyBox.hidden = true;
  }
  if (arriving) view.selected = waitingKey(view.rows, view.selected);
  view.peeksSig = view.historySig = view.endSig = '';
  showFailure();
  update();
  view.waitingSig = waitingSignature();
  read('first');
}

for (const name of ['pt-boards-read', 'pt-card-grew']) {
  window.addEventListener(name, () => { if (stageConnected()) drawOpen(currentRow()); });
}

window.addEventListener('resize', () => {
  if (!stageConnected() || !$('#view-pourtoi.on')) return;
  drawHead(); syncStageHeight(); renderPeeks(activeMode()); laterUndo.paint();
});

/** @type {ResizeObserver | null} */ let roomWatch = null;
function watchRoom() {
  if (roomWatch || typeof ResizeObserver === 'undefined') return;
  roomWatch = new ResizeObserver(() => { if (stageConnected() && $('#view-pourtoi.on')) syncStageHeight(); });
  for (const el of [$('#app > header.top'), $('#forfaits')]) if (el) roomWatch.observe(el);
}

export function refreshFrieze() {
  if (!stageConnected()) return;
  update();
  const sig = waitingSignature();
  if (sig !== view.waitingSig) { view.waitingSig = sig; read('first'); }
}

function waitingSignature() {
  const data = ptState.data;
  return data ? waitingSignatureOf(data.questions, deckEntries(data), systemRows(), ptState.done) : '';
}
