// @ts-check

import { $, api, clear, doSessionName, errorBox, h } from '../core/core.js';
import { rememberRefs } from '../messages/messages.js';
import { permissionKey, permissionPane, permissionTitle } from './for-you-permission.js';
import { tp } from '../i18n/i18n-pure.js';
import { ptState, readLater, writeLater } from './for-you-shared.js';
import { bringBackLate } from './for-you-pure.js';
import { deckEntries, plainDecks } from './for-you-deck-pure.js';
import { pastCard } from './for-you-past-card.js';
import { drawCard } from './for-you-card.js';
import { dressCard, fitCard, warmImages } from './for-you-card-dress.js';
import { rowNode, createLaterUndo } from './for-you-rows.js';
import { drawShape, measureShape, shapeNode } from './for-you-shape.js';
import { isIdleStage } from './for-you-shape-pure.js';
import { centres, ROW_PX } from './for-you-motion-pure.js';
import { dragRows, halt, leaving, paintPlain, paintStack, paintWheel, play, position, running, stackedRows, wheelCard, wheelList } from './for-you-motion.js';
import { drawFilter } from './for-you-filter.js';
import { t } from '../i18n/i18n.js';
import {
  NO_HISTORY, mergePage, recordSettledQuestion, historyRefTexts, selectedPastPayload, waitingSignatureOf, friezeRows, arrowTarget, headlineCount, openingKey, waitingKey, nextKey, waitingProjects, filterRows, projectColor, REQUESTS, requestCount,
  permissionRows, SYSTEM_SECTIONS, URGENT,
} from './for-you-frieze-pure.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */
/** @typedef {import('./for-you-frieze-pure.js').HistoryPage} HistoryPage */

const PAGE = 100;
const NEAR_ROWS = 8;
const KEYBOARD_LEAST = 150;

const view = {
  history: NO_HISTORY, rows: /** @type {Row[]} */ ([]),
  selected: /** @type {string | null} */ (null), project: /** @type {string | null} */ (null),
  list: /** @type {HTMLElement | null} */ (null), head: /** @type {HTMLElement | null} */ (null),
  shape: shapeNode(), sizes: /** @type {import('./for-you-shape-pure.js').ShapeLayout | null} */ (null),
  reading: false, again: false, epoch: 0, stale: false, moving: false,
  drawn: '', waitingSig: '', leaving: false,
  failed: /** @type {Parameters<typeof errorBox>[0] | null} */ (null),
};

const geometry = () => view.sizes || measure();
const measure = () => (view.sizes = measureShape($('#view-pourtoi')));
const selectedIndex = () => view.rows.findIndex((r) => r.key === view.selected);

/**
 * @param {'first' | 'older' | 'newer'} side
 */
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
    // Keep already-loaded history on failure; next refresh retries.
    view.failed = e;
    view.waitingSig = '';
    showFailure();
  } finally {
    view.reading = false;
    if (view.again) { view.again = false; read('first'); }
    else if (more && side !== 'first' && view.list) nearEnds();
  }
}

function showFailure() {
  const layout = view.list && view.list.parentElement;
  if (!layout) return;
  const old = $('.pt-fr-failed', layout);
  if (old) old.remove();
  if (!view.failed) return;
  layout.appendChild(h('div', { class: 'pt-fr-failed', role: 'status' },
    h('b', { text: tp('frise.history_failed') }), errorBox(view.failed),
    h('button', { class: 'btn small', type: 'button', text: tp('frise.retry'), onclick: () => read('first') })));
}

/**
 * @param {string} usual
 * @param {number} decisions
 */
export function wholeTitle(usual, decisions) {
  const data = ptState.data;
  if (!data) return usual;
  const n = headlineCount(decisions, data.badge, data.questions.length + deckEntries(data).length);
  if (!n) return usual;
  return n === 1 ? t('pt.one_decision') : t('pt.n_decisions', { n });
}

export function forgetFrieze() {
  laterUndo.clear();
  for (const node of document.querySelectorAll('#view-pourtoi :is(.pt-fr-list, .pt-fr-head-bar, .pt-os, .pt-fr-past, .pt-fr-perm, .pt-fr-failed, .pt-fr-undo-bar)')) node.remove();
  view.epoch++; view.history = NO_HISTORY; view.rows = [];
  view.selected = null; view.project = null; view.head = null;
  view.drawn = ''; view.waitingSig = ''; view.failed = null; view.list = null; view.leaving = false;
  permissions.reset();
}

const laterUndo = createLaterUndo({
  geometry,
  list: () => view.list,
  openCard,
  findRow: (rid) => view.rows.find((r) => r.rid === rid) || buildRows().find((r) => r.rid === rid),
  restore(row) {
    if (row.rid == null) return;
    writeLater(bringBackLate(readLater(), row.rid));
    view.rows = shownRows();
    if (view.rows.some((r) => r.key === row.key)) { openRow(row.key); return; }
    const zone = $('#view-pourtoi .pt-stack');
    if (zone) { ptState.current = row.rid; drawCard(zone); showSelected(); }
  },
});

export const offerLaterUndo = (/** @type {number} */ rid) => laterUndo.offer(rid);

function systemRows() {
  const data = /** @type {Record<string, any>} */ (ptState.data || {});
  const row = (/** @type {string} */ key, /** @type {string} */ title, /** @type {string} */ subject, /** @type {string} */ target) => (
    /** @type {Row} */ ({ key, kind: 'system', rid: null, title, author: subject, subject: '', at: '', target }));
  /** @type {Row[]} */
  const out = SYSTEM_SECTIONS.filter(([k]) => (data[k] || []).length)
    .map(([k, title, target]) => ({ ...row(`sys-${k}`, tp(title), String(data[k].length), target),
      urgent: URGENT.has(k) }));
  const permissions = (data.permissions || []).filter((/** @type {any} */ p) => !ptState.permSettled.has(permissionKey(p)));
  out.push(...permissionRows(permissions, doSessionName, permissionTitle));
  for (const d of plainDecks(data)) {
    const projects = Array.isArray(d.context_projects) ? d.context_projects.filter(Boolean) : [];
    const project = d.project_name || projects[0] || '';
    out.push({ ...row(`doc-${d.id}`, d.title, d.thread_subject, `[data-doc="${d.id}"]`),
      deck: true, project, projects, color: projectColor(d.color_slot, d.color_hex) });
  }
  return out;
}

function buildRows() {
  const data = ptState.data;
  // Match pile order so the shown card opens the waiting group.
  const place = (/** @type {{request_id: number}} */ q) => {
    const at = ptState.order.indexOf(q.request_id);
    return at < 0 ? ptState.order.length : at;
  };
  const waiting = (data ? [...data.questions, ...deckEntries(data)] : []).sort((a, b) => place(a) - place(b));
  return friezeRows(view.history, {
    waiting: /** @type {Parameters<typeof friezeRows>[1]['waiting']} */ (waiting),
    later: readLater(),
    done: ptState.done,
    system: systemRows(),
  }, (group) => tp(`frise.group_${group}`));
}

const drawRow = (/** @type {Row} */ row, /** @type {number} */ index) => rowNode(row, index, { rows: view.rows, selected: view.selected });

const resting = (/** @type {number[]} */ middles) => middles[Math.max(0, selectedIndex())] || 0;

function hasEndCard() {
  return !view.selected && !!$('#view-pourtoi .pt-stack:not([hidden]) .pt-end');
}

function syncIdleClass() {
  view.list?.parentElement?.classList.toggle('pt-idle', isIdleStage({ selected: view.selected, hasEndCard: hasEndCard() }));
}

function paint(/** @type {number | undefined} */ from = undefined) {
  const list = view.list;
  if (!list) return;
  syncIdleClass();
  const g = geometry();
  if (isIdleStage({ selected: view.selected, hasEndCard: hasEndCard() })) {
    paintPlain(list, view.rows, drawRow);
    list.removeAttribute?.('aria-activedescendant');
    return;
  }
  const middles = centres(view.rows);
  if (g.stacked) placeRows();
  else paintWheel(list, view.rows, middles, { s: resting(middles), from, g }, drawRow);
  if (view.selected) list.setAttribute('aria-activedescendant', `pt-fr-${view.selected}`);
}

function placeRows() {
  const list = view.list;
  const g = geometry();
  if (!list || !g.stacked) return;
  const card = openCard();
  const end = card ? null : $('#view-pourtoi .pt-stack:not([hidden]) .pt-end');
  const tabTop = g.bottom - (card ? Number(view.shape.dataset.height) || 0 : end?.offsetHeight || 0);
  const mids = centres(view.rows);
  paintStack(list, view.rows, end ? [...mids, (mids.at(-1) || 0) + ROW_PX] : mids, { at: end ? view.rows.length : selectedIndex(), tabTop, g }, drawRow);
  laterUndo.paint();
}
function nearEnds() {
  const at = selectedIndex();
  if (view.rows.length - at < NEAR_ROWS) read('older');
  if (at < NEAR_ROWS) read('newer');
}
function travel(/** @type {() => void} */ change) {
  const before = centres(view.rows), from = position() ?? resting(before), chosen = view.selected;
  halt();
  const stacked = geometry().stacked;
  const was = { height: Number(view.shape.dataset.height) || 0, rows: stacked && view.list ? stackedRows(view.list) : null };
  const ghost = stacked ? null : leaving(openCard(), view.shape);
  view.moving = true;
  try { change(); } finally { view.moving = false; }
  const list = view.list, layout = list && list.parentElement;
  if (!list || !layout || view.selected === chosen || chosen === null || view.selected === null) { paint(); return; }
  if (!stacked) paint(from);
  const middles = centres(view.rows);
  play({ layout, list, rows: view.rows, middles, from, to: Math.max(0, selectedIndex()), g: geometry(), card: openCard(),
    shape: view.shape, ghost, was, done: () => { if (view.stale) { view.stale = false; update(); } else paint(); nearEnds(); } });
}

function ensureSelected() {
  if (view.rows.some((r) => r.key === view.selected)) return;
  view.selected = openingKey(view.rows);
}

function shownRows() {
  const all = buildRows();
  const gone = view.project === REQUESTS ? !requestCount(all)
    : !all.some((r) => r.kind === 'waiting' && (r.project === view.project || r.projects?.includes(view.project || '')));
  if (view.project && gone) view.project = null;
  const rows = filterRows(all, view.project);
  if (rows.some((r) => r.key === view.selected)) return rows;
  const kept = permissions.kept(view.selected) || (drafting() && all.find((r) => r.key === view.selected));
  return kept ? [kept, ...rows] : rows;
}

function update() {
  // Defer refresh while motion is running so it does not cut off.
  if (running() || view.leaving) { view.stale = true; return; }
  permissions.watch(view.rows[selectedIndex()], buildRows);
  view.rows = shownRows();
  view.list?.parentElement?.classList.toggle('pt-bare', !view.rows.length);
  ensureSelected();
  const idle = isIdleStage({ selected: view.selected, hasEndCard: hasEndCard() });
  syncIdleClass();
  drawHead();
  // Skip repaint when list and selection are unchanged to preserve active clicks.
  const drawn = JSON.stringify([view.rows, view.selected, idle]);
  if (view.list && drawn !== view.drawn) {
    view.drawn = drawn;
    paint();
  }
  showSelected();
}

/**
 * @param {number} rid
 */
export function followingRow(rid) {
  if (!view.list?.isConnected || !$('#view-pourtoi.on')) return null;
  return view.rows[selectedIndex()]?.rid === rid ? nextKey(view.rows, view.selected) : null;
}

/**
 * @param {string} key
 * @param {number} [wait]
 */
export function leaveFor(key, wait = 0) {
  view.leaving = true;
  const go = () => { view.leaving = false; openRow(key); ptState.callbacks.ptUpdateOnPlace?.(); };
  if (wait) setTimeout(go, wait);
  else go();
}

/**
 * @param {number} wait
 * @param {() => void} after
 */
export function deferLeave(wait, after) {
  view.leaving = true;
  setTimeout(() => { view.leaving = false; after(); }, wait);
}

/**
 * @param {import('./for-you-sections-pure.js').Question | null} q
 * @param {import('./for-you-shared.js').QuestionSettlement | null} [settlement]
 */
export function settleQuestion(q, settlement = null) {
  if (q && settlement) view.history = recordSettledQuestion(view.history, q, settlement);
  if (q && view.selected === `q${q.request_id}`) view.selected = null;
}

const permissions = permissionPane({
  open: () => view.rows[selectedIndex()], nextFrom: (key) => (view.selected === key ? nextKey(view.rows, key) : null),
  leave: leaveFor, update, show: showSelected, resized: drawOpen,
});

function drawHead() {
  const rows = buildRows();
  const g = geometry();
  if (view.head) drawFilter(view.head, requestCount(rows), waitingProjects(rows), view.project,
    { width: g.listWidth, menu: g.stacked }, (name) => { view.project = name; update(); });
}

// An answer is begun on the card shown: pointing elsewhere must not take it away.
function drafting() {
  const card = $('#view-pourtoi .pt-stack .pt-card.above');
  if (!card) return false;
  const fields = /** @type {HTMLInputElement[]} */ ([...card.querySelectorAll('textarea, input[type="text"], input[type="checkbox"]')]);
  return fields.some((f) => (f.type === 'checkbox' ? f.checked : !!f.value.trim()) || f === document.activeElement);
}

function showSelected() {
  const main = $('#view-pourtoi .pt-main');
  const zone = main && $('.pt-stack', main);
  if (!main || !zone) return;
  const row = view.rows[selectedIndex()];
  const section = row && row.kind === 'system' ? sectionOf(row) : null;
  if (row && row.rid != null && row.kind !== 'past' && ptState.current !== row.rid && ptState.order.includes(row.rid)) {
    ptState.current = row.rid;
    drawCard(zone);
    return;
  }
  for (const old of main.querySelectorAll('.pt-fr-shown')) if (old !== section) unshow(/** @type {HTMLElement} */ (old));
  if (section) section.classList.add('pt-fr-shown');
  const payload = selectedPastPayload(row, view.history, ptState.data?.questions || []);
  const shown = $('.pt-fr-past', main);
  const sig = payload ? JSON.stringify(payload) : '';
  const same = shown && payload && shown.dataset.key === row.key && shown.dataset.sig === sig;
  if (shown && !same) shown.remove();
  const permission = permissions.show(main, zone, row);
  zone.hidden = !!payload || permission || !!section;
  if (payload && !same) {
    const card = pastCard(payload);
    card.dataset.key = row.key;
    card.dataset.sig = sig;
    zone.before(card);
  }
  const settled = payload ? $('.pt-fr-past', main) : permission ? $('.pt-fr-perm', main) : null;
  if (settled) offerNext(settled);
  syncIdleClass();
  drawOpen();
  for (const step of /** @type {const} */ ([-1, 1])) {
    const at = selectedIndex();
    prepare(view.rows[arrowTarget(view.rows, at, step)]);
  }
}
/** @param {Row | undefined} row */
function prepare(row) {
  if (!row || row.rid == null) return;
  const q = ptState.data?.questions.find((x) => x.request_id === row.rid)
    || view.history.items.find((x) => x.request_id === row.rid);
  if (q) warmImages(q.content);
}

function offerNext(/** @type {HTMLElement} */ card) {
  const existing = /** @type {HTMLElement | null} */ (card.querySelector(':scope > .pt-actions'));
  if (existing) for (const old of existing.querySelectorAll('.pt-g.suiv')) old.remove();
  const key = nextKey(view.rows, view.selected);
  if (!key) {
    if (existing && !existing.children.length) existing.remove();
    return;
  }
  const actions = existing || h('div', { class: 'pt-actions' });
  if (!existing) card.appendChild(actions);
  actions.appendChild(h('button', { class: 'pt-g suiv', type: 'button', onclick: () => openRow(key) }, h('span', { text: t('pt.next_card') })));
}

function unshow(/** @type {HTMLElement} */ node) {
  node.classList.remove('pt-fr-shown', 'pt-oc');
  node.style.height = '';
}

function openCard() {
  return $('#view-pourtoi .pt-main > .pt-fr-past')
    || $('#view-pourtoi .pt-main > .pt-fr-perm')
    || $('#view-pourtoi .pt-fr-shown') || $('#view-pourtoi .pt-stack:not([hidden]) .pt-card.above');
}

function drawOpen() {
  const card = openCard();
  const row = view.rows[selectedIndex()];
  view.shape.hidden = !card || !row;
  if (card && row && card.classList.contains('pt-card')) dressCard(card, row);
  outsideFilter(card, row);
  const g = geometry();
  if (card && row) drawShape(view.shape, g, fitCard(card, g), row.color || null);
  if (g.stacked && !isIdleStage({ selected: view.selected, hasEndCard: hasEndCard() })) placeRows();
  else laterUndo.paint();
}

/** @param {HTMLElement | null} host @param {Row | undefined} row */
function outsideFilter(host, row) {
  for (const old of document.querySelectorAll('#view-pourtoi .pt-fr-outside')) old.remove();
  if (!host || !row || !view.project || row.kind === 'system' || row.kind === 'permission'
    || row.project === view.project || row.projects?.includes(view.project)) return;
  const line = h('p', { class: 'pt-fr-outside', role: 'status', text: tp('frise.outside_filter') });
  const who = host.querySelector(':scope > .pt-cwho');
  if (who) who.after(line);
  else host.prepend(line);
}

/**
 * @param {string} key
 */
export function openRow(key) {
  const row = view.rows.find((r) => r.key === key);
  if (!row || row.kind === 'head') return;
  if (key !== view.selected) laterUndo.consumeOpening(true);
  if (row.kind === 'system' && row.urgent && !sectionOf(row)) ptState.callbacks.redraw?.();
  const section = row.kind === 'system' ? sectionOf(row) : null;
  // System rows without a card below only scroll to their section.
  if (row.kind === 'system' && !section) { goToSystem(row); return; }
  travel(() => {
    view.selected = row.key;
    const zone = $('#view-pourtoi .pt-stack');
    if (row.rid != null && row.kind !== 'past' && zone) {
      if (row.kind === 'later') writeLater(bringBackLate(readLater(), row.rid));
      ptState.current = row.rid;
      drawCard(zone);
      view.rows = shownRows();
    }
    showSelected();
  });
}

/**
 * @param {Row} row
 * @returns {HTMLElement | null}
 */
function sectionOf(row) {
  const target = row.target ? $(`#view-pourtoi ${row.target}`) : null;
  return target && target.closest('.pt-steps > *, .pt-sides > *, .pt-main > .pt-assemblages, .pt-main > .pt-pinv-list');
}

/** @param {Row} row */
function goToSystem(row) {
  const target = row.target ? $(`#view-pourtoi ${row.target}`) : null;
  if (!target) return;
  target.scrollIntoView({ block: 'center' });
  target.classList.add('pt-fr-flash');
  setTimeout(() => target.classList.remove('pt-fr-flash'), 1600);
}

function followTop() {
  laterUndo.consumeOpening(false);
  const rid = ptState.current;
  const row = rid != null ? view.rows.find((r) => r.rid === rid) : undefined;
  const chosen = view.rows[selectedIndex()];
  // Keep settled or urgent system rows open until another row is chosen.
  const held = !!chosen && (chosen.kind === 'past' || chosen.kind === 'permission'
    || (chosen.kind === 'system' && !!chosen.urgent));
  if (row && !held) view.selected = row.key;
  view.rows = shownRows();
  drawHead();
  showSelected();
}

export function followPile() {
  if (view.list && !view.moving && !view.leaving) travel(followTop);
}

/** Beside the list, removing the top card shares the same motion (#2359). */
export function travelPile(/** @type {() => void} */ after) {
  if (!view.list) after();
  else travel(() => { after(); followTop(); });
}

/** @param {EventTarget | null} target */
const rowAt = (target) => {
  const node = /** @type {HTMLElement | null} */ (target && /** @type {Element} */ (target).closest('.pt-fr-row'));
  return node ? view.rows.find((r) => r.key === node.dataset.key) : undefined;
};

function move(/** @type {number} */ steps) {
  const from = Math.max(0, selectedIndex());
  let at = from;
  for (let i = 0; i < Math.abs(steps); i++) at = arrowTarget(view.rows, at, steps < 0 ? -1 : 1);
  if (at !== from) openRow(view.rows[at].key);
}

/** @param {KeyboardEvent} ev */
function onKey(ev) {
  if ((ev.key !== 'ArrowUp' && ev.key !== 'ArrowDown') || ev.defaultPrevented || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  // Let inputs, dialogs, and editable fields handle arrow keys.
  const held = /** @type {Element} */ (ev.target).closest?.('input, textarea, select, [contenteditable], [role="dialog"], dialog');
  if (held || !view.list?.isConnected || !$('#view-pourtoi.on .pt-frise')) return;
  ev.preventDefault();
  move(ev.key === 'ArrowUp' ? -1 : 1);
}

function buildList() {
  const list = h('div', { class: 'pt-fr-list', role: 'listbox', tabindex: '0', 'aria-label': tp('frise.list_aria') });
  wheelList(list, (steps) => { move(steps); nearEnds(); });
  list.addEventListener('scroll', () => {
    if (list.parentElement?.classList.contains('pt-idle')
      && list.scrollTop + list.clientHeight >= list.scrollHeight - 120) {
      read('older');
    }
  }, { passive: true });
  list.addEventListener('pointerover', (/** @type {PointerEvent} */ ev) => prepare(rowAt(ev.target)));
  list.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    const row = rowAt(ev.target);
    if (row) openRow(row.key);
  });
  return list;
}

document.addEventListener('keydown', onKey);

function setSizes(/** @type {HTMLElement} */ layout) {
  const g = geometry();
  for (const [name, value] of Object.entries({ '--list-left': g.listLeft, '--list-w': g.listWidth, '--card-left': g.cardLeft,
    '--card-w': g.cardWidth, '--zone': g.zone, '--axis': g.axis, '--answers-w': g.answersWidth, '--text-margin': g.textMargin,
    '--stage-top': g.stageTop, '--card-bottom': g.bottom, '--tab-w': g.tabWidth })) {
    layout.style.setProperty(name, `${value}px`);
  }
  // On-screen keyboard covers the bottom; hide gestures under the field.
  const seen = window.visualViewport?.height;
  layout.classList.toggle('pt-keyboard', !!seen && seen < window.innerHeight - KEYBOARD_LEAST);
}

/**
 * @param {HTMLElement} layout
 * @param {boolean} [arriving]
 */
export function mountFrieze(layout, arriving = false) {
  if (!ptState.data) return;
  // On arrival, forget settled cards and prioritize rows blocking an agent.
  const open = view.rows[selectedIndex()];
  if (arriving && (!open || open.kind === 'past' || view.rows.some((r) => r.urgent && r !== open))
    && !drafting()) view.selected = null;
  const list = view.list || (view.list = buildList());
  const head = view.head || (view.head = h('div', { class: 'pt-fr-head-bar' }));
  layout.classList.add('pt-frise');
  if (arriving) { measure(); view.selected = waitingKey(view.rows, view.selected); }
  setSizes(layout);
  layout.prepend(view.shape, head, list);
  if (!layout.dataset.wheel) {
    layout.dataset.wheel = '1';
    wheelCard(layout);
    dragRows(layout, (steps) => { move(steps); nearEnds(); });
  }
  showFailure();
  if (arriving) halt();
  view.drawn = '';
  update();
  view.waitingSig = waitingSignature();
  read('first');
  // Re-measure after paint if a top notice shifted the layout height.
  window.requestAnimationFrame?.(() => { if (view.sizes?.stacked && measureShape($('#view-pourtoi')).zone !== view.sizes.zone) relayout(); });
}
function relayout() {
  view.sizes = null;
  const layout = view.list && view.list.parentElement;
  if (!layout || !view.list?.isConnected || !$('#view-pourtoi.on')) return;
  halt();
  setSizes(layout);
  view.drawn = '';
  update();
}
document.fonts?.addEventListener('loadingdone', () => drawOpen());

for (const name of ['pt-boards-read', 'pt-card-grew']) window.addEventListener(name, () => {
  if (!view.list?.isConnected) return;
  if (running()) { view.stale = true; return; }
  drawOpen();
});

// Re-measure card height after clicks that may expand details or notes.
document.addEventListener('click', (ev) => {
  if (view.list?.isConnected && /** @type {Element} */ (ev.target).closest?.('#view-pourtoi .pt-card')) {
    requestAnimationFrame(() => { if (!running()) drawOpen(); });
  }
});

window.addEventListener('resize', relayout);
window.visualViewport?.addEventListener('resize', relayout);
export function refreshFrieze() {
  if (!view.list || !view.list.isConnected) return;
  update();
  // Only refetch history when waiting items change, not on every heartbeat.
  const sig = waitingSignature();
  if (sig === view.waitingSig) return;
  view.waitingSig = sig;
  read('first');
}

function waitingSignature() {
  const data = ptState.data;
  if (!data) return '';
  return waitingSignatureOf(data.questions, deckEntries(data), systemRows(), ptState.done);
}
