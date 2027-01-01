import { $, api, clearTints, h } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { rememberRefs } from '../messages/messages.ts';
import { deckEntries } from './for-you-deck-pure.ts';
import { ptState } from './for-you-shared.ts';
import { filterLevel, levelCounts, outranks, priorityOrder } from './for-you-cadence-pure.ts';
import { drawRibbon } from './for-you-cadence.ts';
import { followTitle, isSystemCard, systemPane, views } from './for-you-system-card.ts';
import { drawCard } from './for-you-card.ts';
import { dressCard, warmImages } from './for-you-card-dress.ts';
import { applyNavEnter, attachAuxNav, bindCarouselGestures, buildSystemRows,
  hasCardDraft, reconcilePeeks, syncFailureBanner, syncOutsideFilter, syncPastSlot } from './for-you-rows.ts';
import { buildHistoryNodes, ensureOverviewTools, syncEndCardSlot, syncToolsUI } from './for-you-overview.ts';
import { syncSysNav, sysSectionOf, unshowSysSection } from './for-you-sys.ts';
import { halt } from './for-you-motion.ts';
import { drawFilter } from './for-you-filter.ts';
import { CAROUSEL_END_KEY, CAROUSEL_PAST_SIDE, carouselBounds, carouselHistoryRows,
  carouselPeekItems, carouselPendingRows, carouselPosition, carouselStageRoom, carouselStepKey,
  carouselTrackRows, carouselViewMode, isCarouselPendingKind } from './for-you-shape-pure.ts';
import { followingKey, firstWhenAnswered, nextPendingKey, selectionAfter } from './for-you-pile-pure.ts';
import { NO_HISTORY, REQUESTS, filterRows, friezeRows, historyRefTexts, mergePage, openingKey,
  recordSettledQuestion, requestCount, selectedPastPayload, waitingKey, waitingProjects,
  waitingSignatureOf } from './for-you-frieze-pure.ts';

export type Row = import('./for-you-frieze-pure.ts').Row;
export type HistoryPage = import('./for-you-frieze-pure.ts').HistoryPage;

const PAGE = 100;
const NEAR_ROWS = 8;

const view = {
  history: NO_HISTORY, rows: ([] as Row[]), pending: ([] as Row[]),
  track: ([] as Row[]),
  selected: (null as string | null), openedHistory: (null as string | null),
  overviewTarget: (null as import('./for-you-shape-pure.ts').OverviewGroup | null),
  pendingScrollGroup: (null as import('./for-you-shape-pure.ts').OverviewGroup | null),
  mode: ('decisions' as 'decisions' | 'history'), project: (null as string | null),
  level: (null as import('./for-you-cadence-pure.ts').Level | null), ribbon: (null as HTMLElement | null),
  stage: (null as HTMLElement | null), peeks: (null as HTMLElement | null),
  head: (null as HTMLElement | null), historyBox: (null as HTMLElement | null),
  histBtn: (null as HTMLButtonElement | null), presentBtn: (null as HTMLButtonElement | null),
  asideBtn: (null as HTMLButtonElement | null),
  reading: false, again: false, epoch: 0, leaving: false, stale: false, navDir: (0 as -1 | 0 | 1),
  leaveTimer: (null as ReturnType<typeof setTimeout> | null),
  peeksSig: '', historySig: '', endSig: '', waitingSig: '',
  failed: (null as Parameters<typeof import('../core/core.ts').errorBox>[0] | null),
};

const viewportWidth = () => document.documentElement?.clientWidth || window.innerWidth || 1280;
const activeMode = () => carouselViewMode(view.mode, view.pending.length);
const stageConnected = () => !!view.stage && (view.stage.isConnected ?? !!view.stage.closest?.('#view-pourtoi'));
const clearLeaveTimer = () => { if (view.leaveTimer) { clearTimeout(view.leaveTimer); view.leaveTimer = null; } view.leaving = false; };

function syncStageHeight() {
  const layout = ((view.stage?.closest?.('.pt-p2') || null) as HTMLElement | null);
  if (!layout?.style) return;
  const rect = view.stage?.getBoundingClientRect?.();
  const nav = $('.top .nav');
  const barTop = nav && window.getComputedStyle?.(nav).position === 'fixed' ? nav.getBoundingClientRect().top : 0;
  const px = carouselStageRoom({ viewportHeight: window.innerHeight || 900, viewportWidth: viewportWidth(),
    stageTop: (rect?.top ?? 0) + (window.scrollY || 0), stageHidden: !view.stage || view.stage.hidden, barTop });
  if (px === null) layout.style.removeProperty?.('--p2-card-h');
  else if (px !== undefined) layout.style.setProperty('--p2-card-h', `${px}px`);
}

async function read(side: 'first' | 'older' | 'newer') {
  if (view.reading) { if (side === 'first') view.again = true; return; }
  const cursor = side === 'older' ? view.history.next : side === 'newer' ? view.history.previous : null;
  if (side !== 'first' && !cursor) return;
  view.reading = true;
  let more = false;
  const epoch = view.epoch;
  const at = side === 'older' ? `&after=${cursor}` : side === 'newer' ? `&before=${cursor}` : '';
  try {
    const page = (await api('GET', `/api/v3/ui/for-you/history?limit=${PAGE}${at}`) as HistoryPage);
    if (epoch !== view.epoch) return;
    if (page.tints) clearTints(((page.tints as unknown) as Parameters<typeof clearTints>[0]));
    rememberRefs(page.refs, historyRefTexts(page));
    view.history = mergePage(view.history, page, side);
    view.failed = null;
    showFailure();
    update();
    more = side !== 'first' && (side === 'older' ? view.history.next : view.history.previous) !== cursor;
  } catch (e) {
    if (epoch !== view.epoch || errorStatus(e) === 401) return;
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
  roomWatch?.disconnect(); roomWatch = null;
  const zone = view.stage && $('.pt-stack', view.stage);
  if (zone && view.stage?.parentElement) { zone.remove(); view.stage.before(zone); }
  const sel = ['.pt-fr-ribbon', '.pt-fr-head-bar', '.p2-carousel-stage', '.p2-history-panel', '.pt-fr-past',
    '.pt-fr-sys', '.p2-end-card', '.pt-fr-failed', '.p2-hist-btn', '.p2-present-btn', '.p2-aside-btn']
    .map((s) => `#view-pourtoi ${s}`).join(',');
  for (const node of document.querySelectorAll(sel)) node.remove();
  Object.assign(view, { epoch: view.epoch + 1, history: NO_HISTORY, rows: [], pending: [], track: [], selected: null,
    openedHistory: null, overviewTarget: null, pendingScrollGroup: null, mode: 'decisions', project: null, level: null, ribbon: null, stage: null,
    peeks: null, head: null, historyBox: null, histBtn: null, presentBtn: null, asideBtn: null, peeksSig: '',
    historySig: '', endSig: '', waitingSig: '', failed: null, leaving: false, stale: false, navDir: 0 });
  cards.reset(); ptState.openInfo = false;
}

const systemRows = () => buildSystemRows(ptState.data, views());

function buildRows() {
  const data = ptState.data;
  const waiting = data ? priorityOrder(data.questions, deckEntries(data)).reverse() : [];
  return friezeRows(view.history, {
    waiting: (waiting as Parameters<typeof friezeRows>[1]['waiting']),
    done: ptState.done, system: systemRows(),
  }, (group) => tp(`frise.group_${group}`));
}

function drawable() {
  const data = ptState.data;
  return data ? priorityOrder(data.questions.filter((q) => !ptState.done.has(q.request_id)), deckEntries(data)) : [];
}

const shownRid = (zone: HTMLElement) => Number($('.pt-card.above', zone)?.dataset.rid);

export function redrawOpen(zone: HTMLElement) {
  if (view.leaving) return;
  const live = drawable();
  let open = view.rows.find((r) => r.key === view.selected);
  // A question answered elsewhere gives way to the first pending one, not to its neighbour (#2822).
  const next = view.openedHistory ? null : firstWhenAnswered(view.rows, view.selected, live);
  if (next) { view.selected = next.key; open = next; }
  const rid = open?.kind === 'waiting' ? open.rid : shownRid(zone);
  drawCard(zone, live.find((q) => q.request_id === rid) || null);
}

function shownRows() {
  const all = buildRows();
  const gone = view.project === REQUESTS ? !requestCount(all)
    : !waitingProjects(all).some((p) => p.name === view.project);
  if (view.project && gone) view.project = null;
  const inProject = filterRows(all, view.project);
  if (view.level && !inProject.some((r) => r.kind === 'waiting' && r.level === view.level)) view.level = null;
  const rows = filterLevel(inProject, view.level);
  if (rows.some((r) => r.key === view.selected)) return rows;
  const kept = cards.kept(view.selected) || (hasCardDraft() && all.find((r) => r.key === view.selected));
  return kept ? [kept, ...rows] : rows;
}

function ensureSelected() {
  if (view.openedHistory && view.rows.some((r) => r.key === view.openedHistory)) return;
  view.openedHistory = null;
  const kept = !!cards.kept(view.selected);
  const next = selectionAfter(view.rows, view.track, view.pending, view.selected, kept);
  if (next !== view.selected && view.selected === CAROUSEL_END_KEY && view.pending.length > 0) {
    view.navDir = (-CAROUSEL_PAST_SIDE as -1 | 1);
  }
  view.selected = next;
}

export const deferLeave = (wait: number, after: () => void) => {
  clearLeaveTimer();
  view.leaving = true;
  view.leaveTimer = setTimeout(() => { clearLeaveTimer(); after(); if (view.stale && stageConnected()) update(); }, wait);
};

export function settleQuestion(q: import('./for-you-sections-pure.ts').Question | null, settlement: import('./for-you-shared.ts').QuestionSettlement | null = null) {
  if (q && settlement) view.history = recordSettledQuestion(view.history, q, settlement);
  if (q && view.selected === `q${q.request_id}`) {
    openCard()?.classList.add('p2-card-validated');
    view.selected = $('#view-pourtoi.on') ? null : nextPendingFrom(view.selected);
    view.navDir = (-CAROUSEL_PAST_SIDE as -1 | 1);
  }
}
function drawHead() {
  if (!view.head) return;
  const rows = buildRows();
  const w = viewportWidth();
  drawFilter(view.head, carouselPendingRows(rows).length, requestCount(rows), waitingProjects(rows), view.project,
    { width: Math.min(w, 720), menu: false, scroll: w <= 760 }, (name) => { view.project = name; view.openedHistory = null; update(); });
  view.head.hidden = !view.head.firstChild;
  if (view.ribbon) {
    drawRibbon(view.ribbon, levelCounts(filterRows(rows, view.project)), view.level,
      (level) => { view.level = level; view.openedHistory = null; view.selected = null; update(); });
  }
}

function openOverviewAt(group: import('./for-you-shape-pure.ts').OverviewGroup) {
  view.mode = 'history'; view.openedHistory = null; view.overviewTarget = group; view.pendingScrollGroup = group;
  if (!view.history.items.length) read('first');
  update();
}

function syncHeroTools(mode: 'decisions' | 'history') {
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
    ...tools, asideCount: view.rows.filter((r) => r.kind === 'reminded').length, overviewGroup: view.overviewTarget,
    mode, openedHistory: view.openedHistory, pos: carouselPosition(view.pending, view.selected),
    pendingCount: view.pending.length,
    inPending: mode === 'decisions' && !view.openedHistory && view.pending.some((r) => r.key === view.selected),
    bounds: carouselBounds(view.track, view.selected),
  });
}

function renderPeeks(mode: 'decisions' | 'history') {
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

function renderHistory(mode: 'decisions' | 'history') {
  const box = view.historyBox;
  if (!box) return;
  const showList = mode === 'history' && !view.openedHistory;
  box.hidden = !showList;
  if (!showList) return;
  const histRows = carouselHistoryRows(view.rows);
  const sig = JSON.stringify([view.pending.length, ptState.done.size,
    view.rows.filter((r) => isCarouselPendingKind(r.kind) || r.kind === 'reminded' || r.kind === 'past')
      .map((r) => [r.key, r.kind, r.title, r.subject, r.author, r.answer, r.by, r.at]),
    !!view.history.next, view.reading, currentAppLanguage()]);
  if (sig !== view.historySig) {
    view.historySig = sig;
    box.replaceChildren(...buildHistoryNodes({
      pendingCount: view.pending.length, doneCount: ptState.done.size, rows: view.rows, histRows,
      hasMore: !!view.history.next, reading: view.reading,
      onOpenRow: openHistoryRow, onLoadMore: () => read('older'),
  }));
  }
  if (view.pendingScrollGroup) {
    const sec = box.querySelector(`[data-overview-group="${view.pendingScrollGroup}"]`);
    if (sec) { sec.scrollIntoView?.({ block: 'start' }); view.pendingScrollGroup = null; }
  }
}

function openHistoryRow(key: string) {
  const row = view.rows.find((r) => r.key === key);
  if (!row) return;
  if (isCarouselPendingKind(row.kind)) { openRow(key); return; }
  view.mode = 'history'; view.openedHistory = key; view.selected = key; update();
}

function openCard() {
  return $('#view-pourtoi .p2-carousel-stage .pt-fr-past')
    || $('#view-pourtoi .p2-carousel-stage .pt-fr-sys')
    || $('#view-pourtoi .p2-carousel-stage .p2-end-card')
    || $('#view-pourtoi .pt-fr-shown')
    || $('#view-pourtoi .pt-stack:not([hidden]) .pt-card.above');
}

function drawOpen(row: Row | undefined) {
  const card = openCard();
  if (!card || !row) return;
  const bounds = carouselBounds(view.track, row.key);
  if (card.classList.contains('pt-card')) {
    card.classList.add('p2-card');
    if (row.kind === 'past' || isSystemCard(row) || (row.kind === 'reminded' && !!view.openedHistory)) {
      attachAuxNav(card, row, {
        inCarousel: !view.openedHistory,
        hasPrev: bounds.hasPrev,
        hasNext: bounds.hasNext,
        histPast: [...view.rows.filter((r) => r.kind === 'reminded'),
          ...carouselHistoryRows(view.rows).filter((r) => r.kind === 'past')],
        onBack: () => { view.openedHistory = null; update(); },
        onOpen: openHistoryRow,
        onMove: move,
      });
    }
    dressCard(card, row);
    if (row.kind === 'waiting' || row.kind === 'reminded') {
      const prevBtn = ($('.pt-actions .pt-g.prec', card) as HTMLButtonElement | null);
      const nextBtn = ($('.pt-actions .pt-g.suiv', card) as HTMLButtonElement | null);
      if (prevBtn) prevBtn.disabled = !bounds.hasPrev;
      if (nextBtn) nextBtn.disabled = !bounds.hasNext;
    }
    syncOutsideFilter(card, row, view.project);
  }
  applyNavEnter(card, view.navDir);
  view.navDir = 0;
  for (const step of ([-1, 1] as const)) {
    const key = carouselStepKey(view.track, row.key, step);
    prepare(key ? view.track.find((r) => r.key === key) : undefined);
  }
}

function prepare(row: Row | undefined) {
  const q = row?.rid != null && (ptState.data?.questions.find((x) => x.request_id === row.rid)
    || view.history.items.find((x) => x.request_id === row.rid));
  if (q) warmImages(q.content);
}

function showSelected(mode: 'decisions' | 'history') {
  const main = $('#view-pourtoi .pt-main');
  const stage = view.stage;
  const zone = stage && $('.pt-stack', stage);
  if (!main || !stage || !zone) return;
  const row = view.openedHistory ? view.rows.find((r) => r.key === view.openedHistory)
    : mode === 'decisions'
      ? (view.track.find((r) => r.key === view.selected) || cards.kept(view.selected) || view.track[0])
      : undefined;
  const section = row && row.kind === 'system' && !row.card ? sysSectionOf(row) : null;
  for (const old of main.querySelectorAll('.pt-fr-shown')) if (old !== section) unshowSysSection((old as HTMLElement));
  const held = shownRid(zone);
  if (row?.kind === 'waiting') {
    if (held !== row.rid) drawCard(zone, drawable().find((q) => q.request_id === row.rid) || null);
  } else if (held && !view.leaving && !drawable().some((q) => q.request_id === held)) {
    drawCard(zone, null);
  }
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
      remindedCount: view.rows.filter((r) => r.kind === 'reminded').length,
      doneCount: ptState.done.size, hasPrev: bounds.hasPrev, hasNext: bounds.hasNext,
      prevSig: view.endSig, onMove: move,
    });
    drawOpen(row);
    return;
  }
  for (const old of stage.querySelectorAll(':scope > .p2-end-card')) old.remove();
  view.endSig = '';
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
  if (mode === 'decisions' && !view.openedHistory && carouselBounds(view.track, view.selected).nearPastEdge
    && view.history.next && !view.reading && stageConnected()) {
    read('older');
  }
}

const currentRow = () => view.track.find((r) => r.key === view.selected) || cards.kept(view.selected) || undefined;

const nextPendingFrom = (key: string) => nextPendingKey(view.track, view.pending, key);

const cards = systemPane({
  open: currentRow,
  nextFrom: (key) => (view.selected === key ? nextPendingFrom(key) : null),
  leave: leaveFor, update,
  show: () => showSelected(activeMode()),
  resized: () => drawOpen(currentRow()),
});

export function followingRow(rid: number) {
  if (!stageConnected() || !$('#view-pourtoi.on')) return null;
  return followingKey(view.track, view.pending, view.selected, rid);
}

export function leaveFor(key: string, wait: number = 0) {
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

export function openRow(key: string, dir: -1 | 0 | 1 = 0) {
  clearLeaveTimer();
  const row = view.track.find((r) => r.key === key) || view.rows.find((r) => r.key === key);
  if (!row || row.kind === 'head') return;
  if (row.kind === 'reminded') { openHistoryRow(key); return; }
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
  view.mode = 'decisions'; view.openedHistory = null; view.overviewTarget = null; view.pendingScrollGroup = null;
  view.selected = row.key;
  update();
}

export function showCurrent() { if (view.stage) update(); }

export function move(step: number) {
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

function onKey(ev: KeyboardEvent) {
  if (ev.defaultPrevented || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  if (!stageConnected() || !$('#view-pourtoi.on .pt-p2')) return;
  if (ev.key === 'Escape' && view.openedHistory) {
    ev.preventDefault();
    view.openedHistory = null;
    update();
    return;
  }
  if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(ev.key)) return;
  const held = (ev.target as Element).closest?.('input, textarea, select, [contenteditable], [role="dialog"], dialog, [role="menu"]');
  if (held) return;
  ev.preventDefault();
  move(ev.key === 'ArrowLeft' || ev.key === 'ArrowUp' ? -1 : 1);
}

let boundDoc: Document | null = null;
function bindDoc() {
  if (typeof document === 'undefined' || boundDoc === document) return;
  boundDoc = document;
  document.addEventListener('keydown', onKey);
}
bindDoc();

export function mountFrieze(layout: HTMLElement, arriving: boolean = false) {
  bindDoc();
  if (!ptState.data) return;
  const main = $('.pt-main', layout);
  const zone = main && $('.pt-stack', main);
  if (!main || !zone) return;
  clearLeaveTimer();
  view.stale = false;
  const fresh = arriving ? buildRows() : null;
  if (fresh && !hasCardDraft()) {
    view.mode = 'decisions'; view.openedHistory = null;
    const open = carouselPendingRows(fresh).find((r) => r.key === view.selected);
    if (!open || fresh.some((r) => (r.urgent || r.back || (r.card && r.asks) || outranks(r.level, open.level)) && r !== open)) {
      view.selected = null;
    }
  }
  layout.classList.add('pt-p2');
  watchRoom(main);
  const ribbon = view.ribbon || (view.ribbon = h('div', { class: 'pt-fr-ribbon', role: 'group', hidden: true }));
  const head = view.head || (view.head = h('div', { class: 'pt-fr-head-bar' }));
  const stage = view.stage || (view.stage = h('div', { class: 'p2-carousel-stage' }));
  const peeks = view.peeks || (view.peeks = h('div', { class: 'p2-peeks' }));
  const historyBox = view.historyBox || (view.historyBox = h('div', { class: 'p2-history-panel', hidden: true }));
  if (stage.parentElement !== main || zone.parentElement !== stage) {
    if (stage.parentElement !== main) zone.before(ribbon, head, stage, historyBox);
    stage.replaceChildren(peeks, zone);
    bindCarouselGestures(stage, move);
    peeks.replaceChildren(); historyBox.replaceChildren(); historyBox.hidden = true;
  }
  if (fresh) view.selected = waitingKey(fresh, view.selected);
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
  drawHead(); syncStageHeight(); renderPeeks(activeMode());
});

 let roomWatch: ResizeObserver | null = null;
function watchRoom(main: HTMLElement) {
  if (typeof ResizeObserver === 'undefined') return;
  if (roomWatch) { roomWatch.observe(main); return; }
  roomWatch = new ResizeObserver(() => { if (stageConnected() && $('#view-pourtoi.on')) syncStageHeight(); });
  for (const el of [$('#app > header.top'), $('#forfaits'), main]) if (el) roomWatch.observe(el);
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
