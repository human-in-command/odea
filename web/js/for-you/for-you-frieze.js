// @ts-check
/*
 * Odea v2 — the user's interface, for-you-frieze.js:
 * on wide screens, the frieze of "For You": the list of questions beside the card (waiting,
 * later, settled; the newest at the top), only the rows in view in the page. Pointing at a row
 * shows its card, a click pins it, the arrows walk the list. The chosen row sits level with
 * the top of the card: the list slides under that line. The card stays the one of the pile
 * (`for-you-stack.js`), so no gesture is lost.
 *
 * Imports `for-you-shared.js`, `for-you-stack.js` and `for-you-past-card.js`; never imports
 * `for-you.js`.
 *
 * Native ES module, no build tool.
 */

import { $, api, clear, errorBox, h, sessionStyle } from '../core/core.js';
import { rememberRefs } from '../messages/messages.js';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { ptState, readLater, writeLater, ptReadDraft } from './for-you-shared.js';
import { bringBackLate, initials } from './for-you-pure.js';
import { deckEntries, plainDecks } from './for-you-deck-pure.js';
import { drawStack } from './for-you-stack.js';
import { pastCard } from './for-you-past-card.js';
import { dressCard } from './for-you-frieze-card.js';
import { t } from '../i18n/i18n.js';
import { formatDayMonth, formatHourMinute } from '../core/formats-pure.js';
import {
  FRIEZE_QUERY, NO_HISTORY, mergePage, friezeRows, emphasis, visibleWindow, anchorAt, rowHeights, topOf, nearEdge, scrollFor,
  hoverDelay, arrowTarget, dayMark, pointerTravel, headlineCount, distance,
} from './for-you-frieze-pure.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */
/** @typedef {import('./for-you-frieze-pure.js').HistoryPage} HistoryPage */

export const WIDE = window.matchMedia(FRIEZE_QUERY);
const PAGE = 100;
const EDGE_PX = 600;
/** Where the card starts under the top of the list, until it can be measured. */
const LINE_PX = 99;
/** What stops somebody until the human acts: at the head of "waiting". */
const URGENT = new Set(['pending_agent_invites', 'gateway_proposals', 'unapproved_repositories', 'permissions', 'disconnections']);

const view = {
  history: NO_HISTORY,
  rows: /** @type {Row[]} */ ([]),
  selected: /** @type {string | null} */ (null),
  pinned: false,
  list: /** @type {HTMLElement | null} */ (null),
  reading: false,
  again: false,
  epoch: 0,
  timer: /** @type {ReturnType<typeof setTimeout> | undefined} */ (undefined),
  over: false, // the pointer is on the list
  previewed: false, // pointing changed the card, and the list has not slid to it yet
  scroll: 0, // where the list is: a detached node answers 0
  line: LINE_PX, // the height of the card's top in the list: where the chosen row sits
  pointer: { x: 0, y: 0 },
  placed: false,
  drawn: '',     // the rows as last painted
  waitingSig: '', // the waiting set the history was last read for
  failed: /** @type {Parameters<typeof errorBox>[0] | null} */ (null), // the last read of the history
};

const heights = () => rowHeights(view.rows, view.selected);
const keys = () => view.rows.map((r) => r.key);
const selectedIndex = () => view.rows.findIndex((r) => r.key === view.selected);

/** @param {HTMLElement} node @returns {number} its place in the page, entrance motion aside */
const pageTop = (node) => node.offsetTop + (node.offsetParent ? pageTop(/** @type {HTMLElement} */ (node.offsetParent)) : 0);

/** Measures the line on the card shown, as long as there is one. */
function measureLine() {
  const list = view.list;
  const card = list && $('#view-pourtoi :is(.pt-fr-shown, .pt-fr-past, .pt-stack:not([hidden]) .pt-card.above)');
  if (!list || !card) return;
  // the list starts above the layout, by its negative margin
  const line = pageTop(card) - pageTop(/** @type {HTMLElement} */ (list.parentElement))
    - (parseFloat(getComputedStyle(list).marginTop) || 0);
  view.line = line > 0 ? line : LINE_PX;
}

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
  clearTimeout(view.timer);
  for (const node of document.querySelectorAll('#view-pourtoi :is(.pt-fr-list, .pt-fr-past, .pt-fr-urgents, .pt-fr-failed)')) node.remove();
  view.epoch++;
  view.history = NO_HISTORY;
  view.rows = [];
  view.selected = null;
  view.pinned = false;
  view.placed = false;
  view.drawn = '';
  view.waitingSig = '';
  view.over = false;
  view.scroll = 0;
  view.line = LINE_PX;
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
      who ? ' · ' : null, row.answer || tp(row.by === 'you' || row.by === 'other' ? 'frise.answered' : `frise.by_${row.by}`), ` · ${row.author}`];
  }
  return `${row.author} · ${row.subject}`
    + (row.kind === 'later' ? ` · ${tp('frise.later_mark')}` : '')
    + (row.deck ? ` · ${tp('frise.deck_mark')}` : '')
    + (row.rid != null && ptReadDraft(row.rid) ? ` · ${tp('frise.draft_mark')}` : '');
}

/** @param {Row} row @param {number} index */
function rowNode(row, index) {
  if (row.kind === 'head') return h('div', { class: 'pt-fr-head', dataset: { key: row.key }, role: 'presentation', text: row.title });
  const chosen = row.key === view.selected;
  return h('div', { class: `pt-fr-row ${row.kind} step-${emphasis(index, selectedIndex())}` + (row.by ? ` by-${row.by}` : ''),
    style: `--away:${distance(index, selectedIndex())}`,
    role: 'option', id: `pt-fr-${row.key}`, 'aria-selected': String(chosen), dataset: { key: row.key } },
  timeNode(row, view.rows[index - 1]),
  h('span', { class: 'pt-fr-face', 'aria-hidden': 'true', text: initials(row.author || row.title),
    style: row.kind === 'system' ? '' : sessionStyle(row.code, row.repo) }),
  h('span', { class: 'pt-fr-text' },
    h('span', { class: 'pt-fr-q', text: row.title }),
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
  measureLine();
  const height = list.clientHeight || window.innerHeight;
  const win = visibleWindow(hs, list.scrollTop - view.line, height);
  clear(list);
  list.appendChild(h('div', { class: 'pt-fr-space', style: `height:${view.line + win.above}px` }));
  for (let i = win.start; i < win.end; i++) list.appendChild(rowNode(view.rows[i], i));
  list.appendChild(h('div', { class: 'pt-fr-space', style: `height:${win.below + Math.max(0, height - view.line)}px` }));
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

/** What is read: under the pointer on the list, else the open row, else the top. */
function anchorNow() {
  const list = view.list;
  if (!list || !view.placed) return null;
  const hs = heights();
  const open = topOf(hs, Math.max(0, selectedIndex())) - list.scrollTop;
  const y = view.over ? view.pointer.y - view.line
    : open >= -view.line && open < list.clientHeight - view.line ? open : 0;
  return anchorAt(keys(), hs, list.scrollTop, y);
}

/** With nothing chosen, or its row gone: the card of the pile, else a request of the system. */
function ensureSelected() {
  if (view.rows.some((r) => r.key === view.selected)) return;
  const first = view.rows.find((r) => r.rid != null && r.rid === ptState.current)
    || (view.rows.some((r) => r.kind === 'waiting') ? null : view.rows.find((r) => r.kind === 'system' && sectionOf(r)));
  if (first) view.selected = first.key;
}

/** New rows, the list staying where it was. */
function update() {
  const list = view.list;
  const anchor = anchorNow();
  view.rows = buildRows();
  ensureSelected();
  // an unchanged list is left alone: a click in progress keeps its row
  const drawn = JSON.stringify([view.rows, view.selected]);
  if (list && drawn !== view.drawn) {
    view.drawn = drawn;
    paint();
    const top = scrollFor(anchor, keys(), heights());
    if (top != null) list.scrollTop = top;
    else placeFirst();
    paint();
  }
  showSelected();
  // the card may have just appeared: the line moves with it
  const line = view.line;
  measureLine();
  if (line !== view.line) paint();
}

/** The first time there is something to show, the question of the card sits level with it. */
function placeFirst() {
  const list = view.list;
  const current = view.rows.findIndex((r) => r.rid != null && r.rid === ptState.current);
  const urgent = view.rows.findIndex((r) => r.urgent);
  const begun = current >= 0 && !!ptReadDraft(/** @type {number} */ (ptState.current));
  const at = urgent >= 0 && !begun ? urgent : current;
  if (!list || at < 0 || view.placed) return;
  view.placed = true;
  view.selected = view.rows[at].key;
  paint();
  slide(false);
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
  for (const old of main.querySelectorAll('.pt-fr-shown')) if (old !== section) old.classList.remove('pt-fr-shown');
  if (section) section.classList.add('pt-fr-shown');
  const item = row && row.rid != null ? view.history.items.find((i) => i.request_id === row.rid) : null;
  // settled, or set aside by a reminder: no card of the pile can show it
  const read = !!item && (row.kind === 'past' || (row.kind === 'later' && !row.deck
    && !(ptState.data && ptState.data.questions.some((q) => q.request_id === row.rid))));
  const shown = $('.pt-fr-past', main);
  const same = shown && read && shown.dataset.key === row.key && shown.dataset.sig === JSON.stringify(item);
  if (shown && !same) shown.remove();
  zone.hidden = read || !!section;
  if (!read) { if (!section) dressCard(view.rows); showPin(); showUrgent(); return; }
  if (same) { showPin(); showUrgent(); return; }
  const card = pastCard(item);
  card.dataset.key = row.key;
  card.dataset.sig = JSON.stringify(item);
  zone.before(card);
  showPin();
  showUrgent();
}

/** The top line of the card says what stops an agent, when something else is being read. */
function showUrgent() {
  const main = $('#view-pourtoi .pt-main');
  if (!main) return;
  for (const old of main.querySelectorAll('.pt-fr-urgents')) old.remove();
  const chosen = view.rows[selectedIndex()];
  const host = $('.pt-fr-shown', main) || $('.pt-fr-past', main) || $('.pt-stack:not([hidden]) .pt-card.above', main);
  if (!host) return;
  const lines = view.rows.filter((r) => r.urgent && r !== chosen).map((row) => {
    const n = Number(row.author);
    const kind = row.key === 'sys-permissions' ? 'permission' : row.key === 'sys-disconnections' ? 'disconnection' : 'approval';
    return h('button', { class: 'pt-fr-urgent', type: 'button', onclick: () => select(row, 'click'),
      text: tp(`frise.waits_${kind}_${n === 1 ? 'one' : 'many'}`, { n }) });
  });
  if (lines.length) host.prepend(h('div', { class: 'pt-fr-urgents' }, lines));
}

/** A pinned card says so, and offers to follow the pointer again. */
function showPin() {
  const main = $('#view-pourtoi .pt-main');
  if (!main) return;
  for (const old of main.querySelectorAll('.pt-fr-unpin')) old.remove();
  if (!view.pinned) return;
  const open = $('.pt-fr-shown', main);
  const card = $('.pt-fr-past', main) || $('.pt-stack .pt-card.above', main);
  const who = open ? $('.section-title', open) : card && $('.pt-cwho', card);
  if (who) who.appendChild(h('button', { class: 'pt-fr-unpin', type: 'button', text: tp('frise.unpin'), onclick: unpin }));
}

function unpin() {
  view.pinned = false;
  showPin();
}

/**
 * Shows a row's card. `pin`: by a click or the arrows, which also takes a question back from
 * "later" when it was clicked.
 * @param {Row} row
 * @param {'hover' | 'click' | 'arrow'} from
 */
function select(row, from) {
  if (row.kind === 'head') return;
  if (row.urgent && from !== 'hover' && !sectionOf(row)) ptState.callbacks.redraw?.();
  const section = row.kind === 'system' ? sectionOf(row) : null;
  // the blocks kept above the card are only reached, not opened
  if (row.kind === 'system' && !section) { if (from !== 'hover') goToSystem(row); return; }
  if (from !== 'hover') view.pinned = true;
  keeping(row.key, () => { view.selected = row.key; });
  const zone = $('#view-pourtoi .pt-stack');
  if (row.rid != null && row.kind !== 'past' && zone) {
    const later = row.kind === 'later';
    if (later && from === 'click') writeLater(bringBackLate(readLater(), row.rid));
    ptState.peek = later && from !== 'click' ? row.rid : null;
    if (!ptState.peek) ptState.current = row.rid;
    drawStack(zone);
  }
  if (row.kind === 'later' && from === 'click') keeping(row.key, () => { view.rows = buildRows(); });
  showSelected();
  // pointing only previews: sliding under the pointer would choose the next row, and so on
  view.previewed = from === 'hover';
  if (!view.previewed) slide();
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
  // the pile moved on by itself (answered, put later, next): the pin goes with its card
  const aside = !!chosen && (chosen.kind === 'past' || chosen.kind === 'system');
  if (chosen && !aside && chosen.rid !== rid) view.pinned = false;
  // a settled question or a system request being read stays until another row is chosen
  const held = aside && (chosen.kind === 'past' || chosen.urgent || view.pinned);
  const next = row && !held ? row.key : view.selected;
  const moved = next !== view.selected;
  keeping(next, () => { view.selected = next; view.rows = buildRows(); });
  showSelected();
  if (moved) slide();
}

// -- wiring ------------------------------------------------------------------------------

/** @param {EventTarget | null} target */
const rowAt = (target) => {
  const node = /** @type {HTMLElement | null} */ (target && /** @type {Element} */ (target).closest('.pt-fr-row'));
  return node ? view.rows.find((r) => r.key === node.dataset.key) : undefined;
};

/** @param {PointerEvent} ev */
function onMove(ev) {
  const list = /** @type {HTMLElement} */ (view.list);
  const { at, dx, dy } = pointerTravel(view.pointer, ev, list.getBoundingClientRect().top);
  view.pointer = at;
  view.over = true;
  clearTimeout(view.timer);
  if (ev.pointerType !== 'mouse') return;
  const row = rowAt(ev.target);
  if (!row || row.key === view.selected) return;
  const delay = hoverDelay({ pinned: view.pinned, drafting: drafting(), dx, dy });
  if (delay != null) view.timer = setTimeout(() => select(row, 'hover'), delay);
}

/** @param {KeyboardEvent} ev */
function onKey(ev) {
  if (ev.key === 'Escape') { unpin(); return; }
  if (ev.key !== 'ArrowUp' && ev.key !== 'ArrowDown') return;
  ev.preventDefault();
  const to = arrowTarget(view.rows, Math.max(0, selectedIndex()), ev.key === 'ArrowUp' ? -1 : 1);
  const row = view.rows[to];
  if (!row) return;
  select(row, 'arrow');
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
  list.addEventListener('pointermove', onMove);
  // gone to the card: a row previewed comes level with it; a list only scrolled stays put
  list.addEventListener('pointerleave', () => {
    view.over = false;
    clearTimeout(view.timer);
    if (view.previewed) { view.previewed = false; slide(); }
  });
  list.addEventListener('keydown', onKey);
  list.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    clearTimeout(view.timer);
    const row = rowAt(ev.target);
    if (row) select(row, 'click');
  });
  return list;
}

/**
 * Puts the frieze beside the card of a freshly drawn screen, and reads the history again.
 * The same list node is put back, so it keeps its place.
 * @param {HTMLElement} layout
 * @param {boolean} [arriving] the screen is being opened
 */
export function mountFrieze(layout, arriving = false) {
  if (!WIDE.matches || !ptState.data) return;
  // on arrival the list is placed again, so that what stops an agent is in view
  if (arriving && view.rows.some((r) => r.urgent)) { view.placed = false; view.pinned = false; }
  const list = view.list || (view.list = buildList());
  const scroll = view.scroll;
  layout.classList.add('pt-frise');
  layout.prepend(list);
  list.scrollTop = scroll;
  showFailure();
  view.drawn = '';
  update();
  view.waitingSig = waitingSignature();
  read('first');
}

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
