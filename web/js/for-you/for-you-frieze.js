// @ts-check
/*
 * Odea v2 — the user's interface, for-you-frieze.js:
 * on wide screens, the list of questions of "For You" and the one it has open, drawn with its
 * card as one shape. A click or the arrows open a question; only the rows in view are in the
 * page. The card stays the one of the pile (`for-you-stack.js`), so no gesture is lost.
 *
 * Never imports `for-you.js`.
 */

import { $, api, clear, errorBox, h, sessionStyle } from '../core/core.js';
import { rememberRefs } from '../messages/messages.js';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { ptState, readLater, writeLater, ptReadDraft } from './for-you-shared.js';
import { bringBackLate } from './for-you-pure.js';
import { deckEntries, plainDecks } from './for-you-deck-pure.js';
import { drawStack } from './for-you-stack.js';
import { pastCard } from './for-you-past-card.js';
import { dressCard, fitCard } from './for-you-card.js';
import { drawShape, measureShape, shapeNode, tint } from './for-you-shape.js';
import { drawFilter } from './for-you-filter.js';
import { t } from '../i18n/i18n.js';
import { formatDayMonth, formatHourMinute } from '../core/formats-pure.js';
import {
  FRIEZE_QUERY, NO_HISTORY, mergePage, friezeRows, emphasis, visibleWindow, anchorAt, rowHeights, topOf, nearEdge, scrollFor,
  arrowTarget, dayMark, headlineCount, distance, openingKey, waitingKey, nextKey, waitingProjects, filterRows,
} from './for-you-frieze-pure.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */
/** @typedef {import('./for-you-frieze-pure.js').HistoryPage} HistoryPage */

export const WIDE = window.matchMedia(FRIEZE_QUERY);
const PAGE = 100;
const EDGE_PX = 600;
/** What stops somebody until the human acts: at the head of "waiting". */
const URGENT = new Set(['pending_agent_invites', 'gateway_proposals', 'unapproved_repositories', 'permissions', 'disconnections']);

const view = {
  history: NO_HISTORY,
  rows: /** @type {Row[]} */ ([]),
  selected: /** @type {string | null} */ (null),
  project: /** @type {string | null} */ (null),
  list: /** @type {HTMLElement | null} */ (null),
  head: /** @type {HTMLElement | null} */ (null),
  shape: shapeNode(),
  sizes: /** @type {import('./for-you-shape-pure.js').ShapeLayout | null} */ (null),
  reading: false,
  again: false,
  epoch: 0,
  scroll: 0, // where the list is: a detached node answers 0
  placed: false,
  drawn: '',     // the rows as last painted
  waitingSig: '', // the waiting set the history was last read for
  failed: /** @type {Parameters<typeof errorBox>[0] | null} */ (null), // the last read of the history
};

const LIST_TOP = 112;
const geometry = () => view.sizes || measure();
const measure = () => (view.sizes = measureShape());
const line = () => Math.max(0, geometry().axis - geometry().rowHeight / 2 - LIST_TOP);
const heights = () => rowHeights(view.rows, view.selected, geometry().rowHeight);
const keys = () => view.rows.map((r) => r.key);
const selectedIndex = () => view.rows.findIndex((r) => r.key === view.selected);

/** Slides the list until the chosen row is level with the card. @param {boolean} [smooth] */
function slide(smooth = true) {
  const list = view.list;
  const at = selectedIndex();
  if (!list || at < 0) return;
  const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  list.scrollTo({ top: topOf(heights(), at), behavior: smooth && !still ? 'smooth' : 'auto' });
  paint();
}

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
    else if (more && side !== 'first' && view.list && near(side, view.list)) read(side);
  }
}

/** The room under the last row, which lets it reach the line, does not count as rows.
 * @param {'older' | 'newer'} side @param {HTMLElement} list */
const near = (side, list) => nearEdge(side, list, EDGE_PX + (side === 'older' ? list.clientHeight : 0));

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
  if (!WIDE.matches || !data) return usual;
  const n = headlineCount(decisions, data.badge, data.questions.length + deckEntries(data).length);
  if (!n) return usual;
  return n === 1 ? t('pt.one_decision') : t('pt.n_decisions', { n });
}

/** The filter changed, or the session ended: nothing read before stays, on screen either. */
export function forgetFrieze() {
  for (const node of document.querySelectorAll('#view-pourtoi :is(.pt-fr-list, .pt-fr-head-bar, .pt-os, .pt-fr-past, .pt-fr-urgents, .pt-fr-failed)')) node.remove();
  view.epoch++;
  view.history = NO_HISTORY;
  view.rows = [];
  view.selected = null;
  view.project = null;
  view.head = null;
  view.placed = false;
  view.drawn = '';
  view.waitingSig = '';
  view.scroll = 0;
  view.failed = null;
  view.list = null;
}

// -- rows -----------------------------------------------------------------------------

/** The requests of the system and the assemblages without a question: their card is below. */
function systemRows() {
  const data = /** @type {Record<string, any>} */ (ptState.data || {});
  const row = (/** @type {string} */ key, /** @type {string} */ title, /** @type {string} */ subject, /** @type {string} */ target) => (
    /** @type {Row} */ ({ key, kind: 'system', rid: null, title, author: subject, subject: '', at: '', target }));
  const sections = /** @type {[string, string, string][]} */ ([
    ['pending_agent_invites', 'frise.sys_invites', '.pt-pinv-card[data-inv-id]'],
    ['gateway_proposals', 'frise.sys_gateway', '.pt-gwp-card'],
    ['unapproved_repositories', 'frise.sys_repositories', '.pt-repo-card'],
    ['permissions', 'frise.sys_permissions', '.pt-permissions'],
    ['disconnections', 'frise.sys_disconnections', '.pt-deconnexions'],
    ['launch_consents', 'frise.sys_consents', '.pt-consents'],
    ['project_alerts', 'frise.sys_project_alerts', '[data-project-alert]'],
    ['compactions', 'frise.sys_compactions', '.pt-compactions [data-aid]'],
    ['join_requests', 'frise.sys_join', '[data-fid]'],
    ['abandoned_handoffs', 'frise.sys_handoffs', '[data-relais]'],
    ['enrollments', 'frise.sys_enrollments', '[data-enr]'],
    ['new_logins', 'frise.sys_logins', '[data-cid]'],
    ['factor_changes', 'frise.sys_factors', '[data-eid]'],
  ]);
  /** @type {Row[]} */
  const out = sections.filter(([k]) => (data[k] || []).length)
    .map(([k, title, target]) => ({ ...row(`sys-${k}`, tp(title), String(data[k].length), target),
      urgent: URGENT.has(k) }));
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

/** @param {Row} row */
function rowMeta(row) {
  if (row.kind === 'system') return /^\d+$/.test(row.author) ? tp('frise.sys_count', { n: row.author }) : row.author;
  if (row.kind === 'past') {
    const who = row.by === 'you' ? tp('frise.you') : row.by === 'auto' ? tp('frise.auto') : null;
    return [who && h('b', { class: `pt-fr-by by-${row.by}`, text: who }),
      who ? ' · ' : null, row.answer || tp(row.by === 'you' || row.by === 'other' ? 'frise.answered' : `frise.by_${row.by}`)];
  }
  return [row.kind === 'later' && tp('frise.later_mark'), row.deck && tp('frise.deck_mark'),
    row.rid != null && ptReadDraft(row.rid) && tp('frise.draft_mark')].filter(Boolean).join(' · ');
}

/** @param {Row} row @param {number} index */
function rowNode(row, index) {
  if (row.kind === 'head') return h('div', { class: 'pt-fr-head', dataset: { key: row.key }, role: 'presentation', text: row.title });
  const chosen = row.key === view.selected;
  // a request of the system says what it is, then how many
  const named = row.kind !== 'system' && !!row.author;
  return h('div', { class: `pt-fr-row ${row.kind} step-${emphasis(index, selectedIndex())}` + (row.by ? ` by-${row.by}` : ''),
    style: `--away:${distance(index, selectedIndex())};${tint(row.color)}`,
    role: 'option', id: `pt-fr-${row.key}`, 'aria-selected': String(chosen), dataset: { key: row.key } },
  timeNode(row, view.rows[index - 1]),
  h('span', { class: 'pt-fr-mark', 'aria-hidden': 'true' }, h('i', {})),
  h('span', { class: 'pt-fr-text' },
    h('span', { class: 'pt-fr-who' }, named ? row.subject : row.title, named ? h('small', { text: row.author }) : null),
    h('span', { class: 'pt-fr-q', text: named ? row.title : '' }),
    h('span', { class: 'pt-fr-meta' }, rowMeta(row))));
}

/** The hour of a row, with its day only where the day changes. @param {Row} row @param {Row | undefined} above */
function timeNode(row, above) {
  if (!row.at) return h('time', { class: 'pt-fr-time' });
  const mark = dayMark(row.at, above ? above.at : '', new Date());
  const at = new Date(row.at);
  const lang = currentAppLanguage();
  return h('time', { class: 'pt-fr-time', datetime: row.at },
    mark && h('b', { text: mark === 'yesterday' ? tp('frise.yesterday') : formatDayMonth(at, lang) }),
    formatHourMinute(at, lang));
}

/** Draws the rows in view, between two empty heights. */
function paint() {
  const list = view.list;
  if (!list) return;
  const hs = heights();
  const at = line();
  const height = geometry().zone - 112;
  const win = visibleWindow(hs, list.scrollTop - at, height);
  clear(list);
  list.appendChild(h('div', { class: 'pt-fr-space', style: `height:${at + win.above}px` }));
  for (let i = win.start; i < win.end; i++) list.appendChild(rowNode(view.rows[i], i));
  list.appendChild(h('div', { class: 'pt-fr-space', style: `height:${win.below + Math.max(0, height - at)}px` }));
  if (view.selected) list.setAttribute('aria-activedescendant', `pt-fr-${view.selected}`);
}

/**
 * Changes the list while the row of `key` stays where it is on screen.
 * @param {string | null} key
 * @param {() => void} change
 */
function keeping(key, change) {
  const list = view.list;
  const at = view.rows.findIndex((r) => r.key === key);
  const offset = list && at >= 0 ? topOf(heights(), at) - list.scrollTop : null;
  change();
  paint();
  const now = view.rows.findIndex((r) => r.key === key);
  if (list && offset != null && now >= 0) {
    list.scrollTop = Math.max(0, topOf(heights(), now) - offset);
    paint();
  }
}

/** What is read: the open row while it is in view, else the top. */
function anchorNow() {
  const list = view.list;
  if (!list || !view.placed) return null;
  const hs = heights();
  const open = topOf(hs, Math.max(0, selectedIndex())) - list.scrollTop;
  const above = line();
  return anchorAt(keys(), hs, list.scrollTop, open >= -above && open < list.clientHeight - above ? open : 0);
}

/** With nothing chosen, or its row gone: the row opened on arrival. */
function ensureSelected() {
  if (view.rows.some((r) => r.key === view.selected)) return;
  view.selected = openingKey(view.rows);
  view.placed = false;
}

/** The rows of the chosen project; the open one stays while an answer is begun on it. */
function shownRows() {
  const all = buildRows();
  if (view.project && !all.some((r) => r.kind === 'waiting' && r.project === view.project)) view.project = null;
  const rows = filterRows(all, view.project);
  const kept = !rows.some((r) => r.key === view.selected) && drafting() && all.find((r) => r.key === view.selected);
  return kept ? [kept, ...rows] : rows;
}

/** New rows, the list staying where it was. */
function update() {
  const list = view.list;
  const anchor = anchorNow();
  view.rows = shownRows();
  ensureSelected();
  drawHead();
  // an unchanged list is left alone: a click in progress keeps its row
  const drawn = JSON.stringify([view.rows, view.selected]);
  if (list && drawn !== view.drawn) {
    view.drawn = drawn;
    paint();
    const top = scrollFor(anchor, keys(), heights());
    if (top != null && view.placed) list.scrollTop = top;
    else placeFirst();
    paint();
  }
  showSelected();
}

/** Brings the open row level with the card. */
function placeFirst() {
  if (!view.list || !view.selected) return;
  view.placed = true;
  paint();
  slide(false);
}

/** The filter by project, under the title. */
function drawHead() {
  if (view.head) drawFilter(view.head, waitingProjects(buildRows()), view.project, geometry().listWidth,
    (name) => { view.project = name; view.placed = false; update(); });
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
    ptState.peek = null;
    ptState.current = row.rid;
    drawStack(zone);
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
  zone.hidden = read || !!section;
  if (read && !same) {
    const card = pastCard(item);
    card.dataset.key = row.key;
    card.dataset.sig = JSON.stringify(item);
    zone.before(card);
  }
  if (read) offerNext(main);
  drawOpen();
}

/** A settled question keeps "Next" while another one waits. */
function offerNext(/** @type {HTMLElement} */ main) {
  const card = $('.pt-fr-past', main);
  if (!card) return;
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
const openCard = () => $('#view-pourtoi .pt-main > .pt-fr-past')
  || $('#view-pourtoi .pt-fr-shown') || $('#view-pourtoi .pt-stack:not([hidden]) .pt-card.above');

/** Sizes the open card on the middle line and draws the shape around it and its row. */
function drawOpen() {
  const card = openCard();
  const row = view.rows[selectedIndex()];
  view.shape.hidden = !card || !row;
  if (card && row && card.classList.contains('pt-card')) dressCard(card, row);
  showUrgent(card);
  outsideFilter(card, row);
  if (!card || !row) return;
  const g = geometry();
  drawShape(view.shape, g, fitCard(card, g), row.color || null);
}

/** @param {HTMLElement | null} host @param {Row | undefined} row */
function outsideFilter(host, row) {
  for (const old of document.querySelectorAll('#view-pourtoi .pt-fr-outside')) old.remove();
  if (!host || !row || !view.project || row.kind === 'system' || row.project === view.project) return;
  const line = h('p', { class: 'pt-fr-outside', role: 'status', text: tp('frise.outside_filter') });
  const who = host.querySelector('.pt-oc-text > .pt-cwho');
  if (who) who.after(line);
  else host.prepend(line);
}

/** The top line of the card says what stops an agent, when something else is being read. */
function showUrgent(/** @type {HTMLElement | null} */ host) {
  for (const old of document.querySelectorAll('#view-pourtoi .pt-fr-urgents')) old.remove();
  const chosen = view.rows[selectedIndex()];
  if (!host) return;
  const lines = view.rows.filter((r) => r.urgent && r !== chosen).map((row) => {
    const n = Number(row.author);
    const kind = row.key === 'sys-permissions' ? 'permission' : row.key === 'sys-disconnections' ? 'disconnection' : 'approval';
    return h('button', { class: 'pt-fr-urgent', type: 'button', onclick: () => openRow(row.key),
      text: tp(`frise.waits_${kind}_${n === 1 ? 'one' : 'many'}`, { n }) });
  });
  if (lines.length) (host.querySelector('.pt-oc-text') || host).prepend(h('div', { class: 'pt-fr-urgents' }, lines));
}

/**
 * Opens a question: the one function a click, a key or "Next" go through.
 * @param {string} key
 */
export function openRow(key) {
  const row = view.rows.find((r) => r.key === key);
  if (!row || row.kind === 'head') return;
  if (row.urgent && !sectionOf(row)) ptState.callbacks.redraw?.();
  const section = row.kind === 'system' ? sectionOf(row) : null;
  // the blocks kept above the card are only reached, not opened
  if (row.kind === 'system' && !section) { goToSystem(row); return; }
  keeping(row.key, () => { view.selected = row.key; });
  const zone = $('#view-pourtoi .pt-stack');
  if (row.rid != null && row.kind !== 'past' && zone) {
    if (row.kind === 'later') writeLater(bringBackLate(readLater(), row.rid));
    ptState.peek = null;
    ptState.current = row.rid;
    drawStack(zone);
    keeping(row.key, () => { view.rows = shownRows(); });
  }
  showSelected();
  slide();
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

/** The pile was redrawn by one of its own gestures: the list follows its top card. */
export function followPile() {
  if (!WIDE.matches || !view.list) return;
  const rid = ptState.peek || ptState.current;
  const row = view.rows.find((r) => r.rid === rid);
  const chosen = view.rows[selectedIndex()];
  // a settled question or a system request being read stays until another row is chosen
  const held = !!chosen && (chosen.kind === 'past' || (chosen.kind === 'system' && !!chosen.urgent));
  const next = row && !held ? row.key : view.selected;
  const moved = next !== view.selected;
  keeping(next, () => { view.selected = next; view.rows = shownRows(); });
  drawHead();
  showSelected();
  if (moved) slide();
}

// -- wiring ------------------------------------------------------------------------------

/** @param {EventTarget | null} target */
const rowAt = (target) => {
  const node = /** @type {HTMLElement | null} */ (target && /** @type {Element} */ (target).closest('.pt-fr-row'));
  return node ? view.rows.find((r) => r.key === node.dataset.key) : undefined;
};

/** @param {KeyboardEvent} ev */
function onKey(ev) {
  if (ev.key !== 'ArrowUp' && ev.key !== 'ArrowDown') return;
  ev.preventDefault();
  const to = arrowTarget(view.rows, Math.max(0, selectedIndex()), ev.key === 'ArrowUp' ? -1 : 1);
  const row = view.rows[to];
  if (!row) return;
  openRow(row.key);
}

function onScroll() {
  const list = /** @type {HTMLElement} */ (view.list);
  if (!list.isConnected) return;
  view.scroll = list.scrollTop;
  paint();
  if (near('older', list)) read('older');
  if (near('newer', list)) read('newer');
}

function buildList() {
  const list = h('div', { class: 'pt-fr-list', role: 'listbox', tabindex: '0', 'aria-label': tp('frise.list_aria') });
  list.addEventListener('scroll', onScroll, { passive: true });
  // at an end nothing scrolls any more: the wheel still asks, after a failed read for instance
  list.addEventListener('wheel', onScroll, { passive: true });
  list.addEventListener('keydown', onKey);
  list.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    const row = rowAt(ev.target);
    if (row) openRow(row.key);
  });
  return list;
}

/**
 * Puts the list beside the card of a freshly drawn screen, and reads the history again.
 * The same list node is put back, so it keeps its place.
 * @param {HTMLElement} layout
 * @param {boolean} [arriving] the screen is being opened
 */
export function mountFrieze(layout, arriving = false) {
  if (!WIDE.matches || !ptState.data) return;
  // on arrival what was answered is forgotten, and what stops an agent comes first
  const open = view.rows[selectedIndex()];
  if (arriving && (!open || open.kind === 'past' || view.rows.some((r) => r.urgent && r !== open))
    && !drafting()) view.selected = null;
  const list = view.list || (view.list = buildList());
  const head = view.head || (view.head = h('div', { class: 'pt-fr-head-bar' }));
  const scroll = view.scroll;
  layout.classList.add('pt-frise');
  const g = arriving ? measure() : geometry();
  if (arriving) view.selected = waitingKey(view.rows, view.selected);
  for (const [name, value] of Object.entries({ '--list-left': g.listLeft, '--list-w': g.listWidth, '--card-left': g.cardLeft,
    '--card-w': g.cardWidth, '--zone': g.zone, '--axis': g.axis, '--answers-w': g.answersWidth, '--text-margin': g.textMargin })) {
    layout.style.setProperty(name, `${value}px`);
  }
  layout.prepend(view.shape, head, list);
  list.scrollTop = scroll;
  showFailure();
  view.drawn = '';
  if (arriving) view.placed = false;
  update();
  view.waitingSig = waitingSignature();
  read('first');
}

document.fonts?.addEventListener('loadingdone', () => drawOpen());

window.addEventListener('resize', () => {
  const layout = view.list && view.list.parentElement;
  view.sizes = null;
  if (WIDE.matches && layout && view.list?.isConnected) mountFrieze(layout);
});

/** A read of "For You" arrived with nothing to redraw: the list follows it all the same. */
export function refreshFrieze() {
  if (!WIDE.matches || !view.list || !view.list.isConnected) return;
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
