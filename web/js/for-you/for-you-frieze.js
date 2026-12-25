// @ts-check
/*
 * Odea v2 — the user's interface, for-you-frieze.js:
 * the list of questions of "For You" and the one it has open, drawn with its card as one
 * shape: beside the card on wide screens, above and under it on narrow ones, where the open
 * row is the tab of the card. A click or the arrows open a question; only the rows in view are
 * in the page. The card is the one of `for-you-card.js`.
 *
 * Never imports `for-you.js`.
 */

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
import { centres, ROW_PX } from './for-you-motion-pure.js';
import { dragRows, halt, leaving, paintStack, paintWheel, play, position, running, stackedRows, wheelCard, wheelList } from './for-you-motion.js';
import { drawFilter } from './for-you-filter.js';
import { t } from '../i18n/i18n.js';
import {
  NO_HISTORY, mergePage, friezeRows, arrowTarget, headlineCount, openingKey, waitingKey, nextKey, waitingProjects, filterRows, REQUESTS, requestCount,
  permissionRows, SYSTEM_SECTIONS, URGENT,
} from './for-you-frieze-pure.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */
/** @typedef {import('./for-you-frieze-pure.js').HistoryPage} HistoryPage */

const PAGE = 100;
/** How close to an end of what is read the chosen row asks for more. */
const NEAR_ROWS = 8;
/** A viewport this much shorter than the window is one with a keyboard over it. */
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

// -- reading the history ---------------------------------------------------------------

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
    rememberRefs(page.refs, (page.items || []).map((i) => i.content));
    view.history = mergePage(view.history, page, side);
    view.failed = null;
    showFailure();
    update();
    more = side !== 'first' && (side === 'older' ? view.history.next : view.history.previous) !== cursor;
  } catch (e) {
    if (epoch !== view.epoch || e.status === 401) return;
    // what is already read stays, said to be incomplete; the next refresh asks again
    view.failed = e;
    view.waitingSig = '';
    showFailure();
  } finally {
    view.reading = false;
    if (view.again) { view.again = false; read('first'); }
    else if (more && side !== 'first' && view.list) nearEnds();
  }
}

/** A failed read is said above the list, with a way to ask again. */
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
 * The title of a wide screen: the whole count the tab shows, whatever waits.
 * @param {string} usual the title of the other screens
 * @param {number} decisions
 */
export function wholeTitle(usual, decisions) {
  const data = ptState.data;
  if (!data) return usual;
  const n = headlineCount(decisions, data.badge, data.questions.length + deckEntries(data).length);
  if (!n) return usual;
  return n === 1 ? t('pt.one_decision') : t('pt.n_decisions', { n });
}

/** The filter changed, or the session ended: nothing read before stays, on screen either. */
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

// -- rows -----------------------------------------------------------------------------

/** The requests of the system and the assemblages without a question: their card is below. */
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
  for (const d of plainDecks(data)) out.push(row(`doc-${d.id}`, d.title, d.thread_subject, `[data-doc="${d.id}"]`));
  return out;
}

function buildRows() {
  const data = ptState.data;
  // the order of the pile, so the card shown opens the group; what is put later follows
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

/** Draws the rows around the middle line, and around `from` when a motion starts there. */
function paint(/** @type {number | undefined} */ from = undefined) {
  const list = view.list;
  if (!list) return;
  const middles = centres(view.rows);
  const g = geometry();
  if (g.stacked) placeRows();
  else paintWheel(list, view.rows, middles, { s: resting(middles), from, g }, drawRow);
  if (view.selected) list.setAttribute('aria-activedescendant', `pt-fr-${view.selected}`);
}

/** On a narrow screen the rows stand above and under the card, so they follow its height. */
function placeRows() {
  const list = view.list;
  const g = geometry();
  if (!list || !g.stacked) return;
  const card = openCard();
  const end = card ? null : $('#view-pourtoi .pt-stack:not([hidden]) .pt-end'); // in the card's place, every row above
  const tabTop = g.bottom - (card ? Number(view.shape.dataset.height) || 0 : end?.offsetHeight || 0);
  const mids = centres(view.rows);
  paintStack(list, view.rows, end ? [...mids, (mids.at(-1) || 0) + ROW_PX] : mids, { at: end ? view.rows.length : selectedIndex(), tabTop, g }, drawRow);
  laterUndo.paint();
}
/** The next page is read while the chosen row is near an end. */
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
  if (!list || !layout || view.selected === chosen) { paint(); return; }
  if (!stacked) paint(from);
  const middles = centres(view.rows);
  play({ layout, list, rows: view.rows, middles, from, to: Math.max(0, selectedIndex()), g: geometry(), card: openCard(),
    shape: view.shape, ghost, was, done: () => { if (view.stale) { view.stale = false; update(); } else paint(); nearEnds(); } });
}

/** With nothing chosen, or its row gone: the row opened on arrival. */
function ensureSelected() {
  if (view.rows.some((r) => r.key === view.selected)) return;
  view.selected = openingKey(view.rows);
}

/** The rows of the chosen project; the open one stays while it is being answered. */
function shownRows() {
  const all = buildRows();
  const gone = view.project === REQUESTS ? !requestCount(all)
    : !all.some((r) => r.kind === 'waiting' && r.project === view.project);
  if (view.project && gone) view.project = null;
  const rows = filterRows(all, view.project);
  if (rows.some((r) => r.key === view.selected)) return rows;
  const kept = permissions.kept(view.selected) || (drafting() && all.find((r) => r.key === view.selected));
  return kept ? [kept, ...rows] : rows;
}

/** New rows: the chosen one stays put, whatever arrives around it. */
function update() {
  // a read arriving during a motion neither stops it nor changes where it ends
  if (running() || view.leaving) { view.stale = true; return; }
  permissions.watch(view.rows[selectedIndex()], buildRows);
  view.rows = shownRows();
  view.list?.parentElement?.classList.toggle('pt-bare', !view.rows.length);
  ensureSelected();
  drawHead();
  // an unchanged list is left alone: a click in progress keeps its row
  const drawn = JSON.stringify([view.rows, view.selected]);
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

const permissions = permissionPane({
  open: () => view.rows[selectedIndex()], nextFrom: (key) => (view.selected === key ? nextKey(view.rows, key) : null),
  leave: leaveFor, update, show: showSelected, resized: drawOpen,
});

/** The filter by project, under the title. */
function drawHead() {
  const rows = buildRows();
  const g = geometry();
  if (view.head) drawFilter(view.head, requestCount(rows), waitingProjects(rows), view.project,
    { width: g.listWidth, menu: g.stacked }, (name) => { view.project = name; update(); });
}

// -- the card ---------------------------------------------------------------------------

/** An answer is begun on the card shown: pointing elsewhere must not take it away. */
function drafting() {
  const card = $('#view-pourtoi .pt-stack .pt-card.above');
  if (!card) return false;
  const fields = /** @type {HTMLInputElement[]} */ ([...card.querySelectorAll('textarea, input[type="text"], input[type="checkbox"]')]);
  return fields.some((f) => (f.type === 'checkbox' ? f.checked : !!f.value.trim()) || f === document.activeElement);
}

/** The card column shows the selected row: the card of the pile, or a settled question. */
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
  const item = row && row.rid != null ? view.history.items.find((i) => i.request_id === row.rid) : null;
  // settled, or set aside by a reminder: no card of the pile can show it
  const read = !!item && (row.kind === 'past' || (row.kind === 'later' && !row.deck
    && !(ptState.data && ptState.data.questions.some((q) => q.request_id === row.rid))));
  const shown = $('.pt-fr-past', main);
  const same = shown && read && shown.dataset.key === row.key && shown.dataset.sig === JSON.stringify(item);
  if (shown && !same) shown.remove();
  const permission = permissions.show(main, zone, row);
  zone.hidden = read || permission || !!section;
  if (read && !same) {
    const card = pastCard(item);
    card.dataset.key = row.key;
    card.dataset.sig = JSON.stringify(item);
    zone.before(card);
  }
  const settled = read ? $('.pt-fr-past', main) : permission ? $('.pt-fr-perm', main) : null;
  if (settled) offerNext(settled);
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

/** A settled question and a permission keep "Next" while another one waits. */
function offerNext(/** @type {HTMLElement} */ card) {
  for (const old of card.querySelectorAll(':scope > .pt-actions')) old.remove();
  const key = nextKey(view.rows, view.selected);
  if (key) {
    card.appendChild(h('div', { class: 'pt-actions' },
      h('button', { class: 'pt-g suiv', type: 'button', onclick: () => openRow(key) }, h('span', { text: t('pt.next_card') }))));
  }
}

function unshow(/** @type {HTMLElement} */ node) {
  node.classList.remove('pt-fr-shown', 'pt-oc');
  node.style.height = '';
}

/** The host of the open row: the card, a settled one, or the block of a system request. */
function openCard() {
  return $('#view-pourtoi .pt-main > .pt-fr-past')
    || $('#view-pourtoi .pt-main > .pt-fr-perm')
    || $('#view-pourtoi .pt-fr-shown') || $('#view-pourtoi .pt-stack:not([hidden]) .pt-card.above');
}

/** Sizes the open card on the middle line and draws the shape around it and its row. */
function drawOpen() {
  const card = openCard();
  const row = view.rows[selectedIndex()];
  view.shape.hidden = !card || !row;
  if (card && row && card.classList.contains('pt-card')) dressCard(card, row);
  outsideFilter(card, row);
  const g = geometry();
  // a block of the system has no heading to make a tab of
  if (card && row) drawShape(view.shape, g, fitCard(card, g), row.color || null);
  if (g.stacked) placeRows();
  else laterUndo.paint();
}

/** @param {HTMLElement | null} host @param {Row | undefined} row */
function outsideFilter(host, row) {
  for (const old of document.querySelectorAll('#view-pourtoi .pt-fr-outside')) old.remove();
  if (!host || !row || !view.project || row.kind === 'system' || row.kind === 'permission' || row.project === view.project) return;
  const line = h('p', { class: 'pt-fr-outside', role: 'status', text: tp('frise.outside_filter') });
  const who = host.querySelector(':scope > .pt-cwho');
  if (who) who.after(line);
  else host.prepend(line);
}

/**
 * Opens a question: the one function a click, a key or "Next" go through.
 * @param {string} key
 */
export function openRow(key) {
  const row = view.rows.find((r) => r.key === key);
  if (!row || row.kind === 'head') return;
  if (key !== view.selected) laterUndo.consumeOpening(true);
  if (row.kind === 'system' && row.urgent && !sectionOf(row)) ptState.callbacks.redraw?.();
  const section = row.kind === 'system' ? sectionOf(row) : null;
  // the blocks kept above the card are only reached, not opened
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
 * The block under the card that a system row stands for, if it has one.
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

/** What the top card of the pile now says is chosen. */
function followTop() {
  laterUndo.consumeOpening(false);
  const rid = ptState.current;
  const row = view.rows.find((r) => r.rid === rid);
  const chosen = view.rows[selectedIndex()];
  // a settled question or a system request being read stays until another row is chosen
  const held = !!chosen && (chosen.kind === 'past' || chosen.kind === 'permission'
    || (chosen.kind === 'system' && !!chosen.urgent));
  if (row && !held) view.selected = row.key;
  view.rows = shownRows();
  drawHead();
  showSelected();
}

/** The pile was redrawn by one of its own gestures: the list follows its top card. */
export function followPile() {
  if (view.list && !view.moving && !view.leaving) travel(followTop);
}

/** A gesture that takes the top card away: beside the list it is the same motion (#2359). */
export function travelPile(/** @type {() => void} */ after) {
  if (!view.list) after();
  else travel(() => { after(); followTop(); });
}

// -- wiring ------------------------------------------------------------------------------

/** @param {EventTarget | null} target */
const rowAt = (target) => {
  const node = /** @type {HTMLElement | null} */ (target && /** @type {Element} */ (target).closest('.pt-fr-row'));
  return node ? view.rows.find((r) => r.key === node.dataset.key) : undefined;
};

/** Opens the question `steps` away, stopping at both ends. */
function move(/** @type {number} */ steps) {
  const from = Math.max(0, selectedIndex());
  let at = from;
  for (let i = 0; i < Math.abs(steps); i++) at = arrowTarget(view.rows, at, steps < 0 ? -1 : 1);
  if (at !== from) openRow(view.rows[at].key);
}

/** @param {KeyboardEvent} ev */
function onKey(ev) {
  if ((ev.key !== 'ArrowUp' && ev.key !== 'ArrowDown') || ev.defaultPrevented || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  // the arrows stay with a field while the cursor is in it
  const held = /** @type {Element} */ (ev.target).closest?.('input, textarea, select, [contenteditable], [role="dialog"], dialog');
  if (held || !view.list?.isConnected || !$('#view-pourtoi.on .pt-frise')) return;
  ev.preventDefault();
  move(ev.key === 'ArrowUp' ? -1 : 1);
}

function buildList() {
  const list = h('div', { class: 'pt-fr-list', role: 'listbox', tabindex: '0', 'aria-label': tp('frise.list_aria') });
  wheelList(list, (steps) => { move(steps); nearEnds(); });
  list.addEventListener('pointerover', (/** @type {PointerEvent} */ ev) => prepare(rowAt(ev.target)));
  list.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    const row = rowAt(ev.target);
    if (row) openRow(row.key);
  });
  return list;
}

document.addEventListener('keydown', onKey);

/** The measures the style sheet places everything with. */
function setSizes(/** @type {HTMLElement} */ layout) {
  const g = geometry();
  for (const [name, value] of Object.entries({ '--list-left': g.listLeft, '--list-w': g.listWidth, '--card-left': g.cardLeft,
    '--card-w': g.cardWidth, '--zone': g.zone, '--axis': g.axis, '--answers-w': g.answersWidth, '--text-margin': g.textMargin,
    '--stage-top': g.stageTop, '--card-bottom': g.bottom, '--tab-w': g.tabWidth })) {
    layout.style.setProperty(name, `${value}px`);
  }
  // the on-screen keyboard takes what the gestures under the field had
  const seen = window.visualViewport?.height;
  layout.classList.toggle('pt-keyboard', !!seen && seen < window.innerHeight - KEYBOARD_LEAST);
}

/**
 * Puts the list and the shape around the card of a freshly drawn screen, and reads the history
 * again. The same list node is put back, so it keeps its place.
 * @param {HTMLElement} layout
 * @param {boolean} [arriving] the screen is being opened
 */
export function mountFrieze(layout, arriving = false) {
  if (!ptState.data) return;
  // on arrival what was answered is forgotten, and what stops an agent comes first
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
  // the start notice can still push the view down while it is measured: look again once painted
  window.requestAnimationFrame?.(() => { if (view.sizes?.stacked && measureShape($('#view-pourtoi')).zone !== view.sizes.zone) relayout(); });
}
/** The window or the keyboard changed the room: the same screen, measured again. */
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

// a tap that shows the detail of an answer, a note that opens: the card may need more room
document.addEventListener('click', (ev) => {
  if (view.list?.isConnected && /** @type {Element} */ (ev.target).closest?.('#view-pourtoi .pt-card')) {
    requestAnimationFrame(() => { if (!running()) drawOpen(); });
  }
});

window.addEventListener('resize', relayout);
window.visualViewport?.addEventListener('resize', relayout);
/** A read of "For You" arrived with nothing to redraw: the list follows it all the same. */
export function refreshFrieze() {
  if (!view.list || !view.list.isConnected) return;
  update();
  // the history is read again only when what waits has changed, not at every heartbeat
  const sig = waitingSignature();
  if (sig === view.waitingSig) return;
  view.waitingSig = sig;
  read('first');
}

function waitingSignature() {
  const data = ptState.data;
  if (!data) return '';
  const ids = [...data.questions, ...deckEntries(data)].map((q) => q.request_id);
  return `${ids.filter((id) => !ptState.done.has(id)).join(',')}|${ptState.done.size}`;
}
