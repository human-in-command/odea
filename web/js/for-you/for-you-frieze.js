// @ts-check
/*
 * Odea v2 — the user's interface, for-you-frieze.js:
 * on wide screens, the frieze of "For You": the list of questions beside the card (settled,
 * waiting, later), only the rows in view in the page. Pointing at a row shows its card,
 * a click pins it, the arrows walk the list. The card stays the one of the pile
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
import { optionConfidenceText } from '../messages/card-signals-pure.js';
import { ptState, readLater, writeLater, ptReadDraft } from './for-you-shared.js';
import { bringBackLate, initials } from './for-you-pure.js';
import { deckEntries, plainDecks } from './for-you-deck-pure.js';
import { drawStack } from './for-you-stack.js';
import { pastCard, whenText } from './for-you-past-card.js';
import { formatDayMonth, formatHourMinute } from '../core/formats-pure.js';
import {
  FRIEZE_QUERY, NO_HISTORY, mergePage, friezeRows, emphasis, visibleWindow, anchorAt, scrollFor,
  hoverDelay, arrowTarget, dayMark, pointerTravel, headlineCount,
} from './for-you-frieze-pure.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */
/** @typedef {import('./for-you-frieze-pure.js').HistoryPage} HistoryPage */

export const WIDE = window.matchMedia(FRIEZE_QUERY);
const PAGE = 100;
const EDGE_PX = 600;
const HEAD_PX = 40;
const ROW_PX = 64;

const view = {
  history: NO_HISTORY,
  rows: /** @type {Row[]} */ ([]),
  selected: /** @type {string | null} */ (null),
  pinned: false,
  measured: /** @type {Map<string, number>} */ (new Map()),
  list: /** @type {HTMLElement | null} */ (null),
  reading: false,
  again: false,
  epoch: 0,
  timer: /** @type {ReturnType<typeof setTimeout> | undefined} */ (undefined),
  over: false, // the pointer is on the list
  pointer: { x: 0, y: 0 },
  placed: false,
  drawn: '',     // the rows as last painted
  waitingSig: '', // the waiting set the history was last read for
  failed: /** @type {Parameters<typeof errorBox>[0] | null} */ (null), // the last read of the history
};

const heights = () => view.rows.map((r) => view.measured.get(r.key) || (r.kind === 'head' ? HEAD_PX : ROW_PX));
const keys = () => view.rows.map((r) => r.key);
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
  } catch (e) {
    if (epoch !== view.epoch || e.status === 401) return;
    // what is already read stays, said to be incomplete; the next refresh asks again
    view.failed = e;
    view.waitingSig = '';
    showFailure();
  } finally {
    view.reading = false;
    if (view.again) { view.again = false; read('first'); }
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
 * The one count of the headline: the decisions, plus what else the tab badge counts.
 * @param {number} decisions
 */
export function headline(decisions) {
  const data = ptState.data;
  if (!WIDE.matches || !data || !decisions) return decisions;
  return headlineCount(decisions, data.badge, data.questions.length + deckEntries(data).length);
}

/** The filter changed, or the session ended: nothing read before stays. */
export function forgetFrieze() {
  view.epoch++;
  view.history = NO_HISTORY;
  view.rows = [];
  view.selected = null;
  view.pinned = false;
  view.placed = false;
  view.drawn = '';
  view.waitingSig = '';
  view.over = false;
  view.failed = null;
  view.measured.clear();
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
      urgent: k === 'permissions' || k === 'disconnections' }));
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
      who ? ' · ' : null, row.answer || tp(`frise.by_${row.by}`), ` · ${row.author}`];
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
  const win = visibleWindow(hs, list.scrollTop, list.clientHeight || window.innerHeight);
  clear(list);
  list.appendChild(h('div', { class: 'pt-fr-space', style: `height:${win.above}px` }));
  for (let i = win.start; i < win.end; i++) list.appendChild(rowNode(view.rows[i], i));
  list.appendChild(h('div', { class: 'pt-fr-space', style: `height:${win.below}px` }));
  for (const node of /** @type {HTMLElement[]} */ ([...list.querySelectorAll('[data-key]')])) {
    if (node.offsetHeight) view.measured.set(String(node.dataset.key), node.offsetHeight);
  }
  if (view.selected) list.setAttribute('aria-activedescendant', `pt-fr-${view.selected}`);
}

/** New rows, the list staying where it was under the pointer. */
function update() {
  const list = view.list;
  const read = list && view.placed && !view.over ? heights().slice(0, Math.max(0, selectedIndex())).reduce((a, b) => a + b, 0) - list.scrollTop : null;
  const y = read != null && list && read >= 0 && read < list.clientHeight ? read : view.pointer.y;
  const anchor = list && view.placed ? anchorAt(keys(), heights(), list.scrollTop, y) : null;
  view.rows = buildRows();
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
}

/** The first time there is something to show, the question of the card sits at a third. */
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
  list.scrollTop = Math.max(0, heights().slice(0, at).reduce((a, b) => a + b, 0) - list.clientHeight / 3);
}

// -- the card ---------------------------------------------------------------------------

/** An answer is begun on the card shown: pointing elsewhere must not take it away. */
function drafting() {
  const card = $('#view-pourtoi .pt-stack .pt-card.above');
  if (!card) return false;
  const fields = /** @type {HTMLInputElement[]} */ ([...card.querySelectorAll('textarea, input[type="text"], input[type="checkbox"]')]);
  return fields.some((f) => (f.type === 'checkbox' ? f.checked : !!f.value.trim()) || f === document.activeElement);
}

/**
 * The agent's confidence beside each option of the card.
 * @param {HTMLElement} card
 */
function showConfidences(card) {
  const q = ptState.data && ptState.data.questions.find((x) => x.request_id === Number(card.dataset.rid));
  if (!q || $('.pt-fr-conf', card)) return;
  const buttons = /** @type {HTMLElement[]} */ ([...card.querySelectorAll('.pt-copt')]);
  buttons.forEach((button, i) => {
    const text = optionConfidenceText(q.confidences, i, currentAppLanguage());
    if (!text) return;
    const bar = h('i', { style: `--sure:${Number(q.confidences && q.confidences[i]) || 0}%` });
    button.appendChild(h('span', { class: 'pt-fr-conf', title: tp('card.confidence_tip') }, text, bar));
  });
}

/** Nothing to send: the pill is off. @param {HTMLElement} card */
function syncSend(card) {
  const send = /** @type {HTMLButtonElement | null} */ ($('.pt-reply .btn.primary', card));
  const field = /** @type {HTMLTextAreaElement | null} */ ($('.pt-text', card));
  const travelling = ptState.inFlight.has(Number(card.dataset.rid));
  if (send) send.disabled = travelling || (!$('.pt-opt input:checked', card) && !(field && field.value.trim()));
}

/**
 * On the frieze the card asks less at once: "Send" waits for something to send, and the note
 * of a closing shows at the first click on "close the question", which closes at the second.
 * @param {HTMLElement} card
 */
function armCard(card) {
  syncSend(card);
  if (card.dataset.armed) return;
  card.dataset.armed = '1';
  for (const type of ['input', 'change']) card.addEventListener(type, () => syncSend(card));
  card.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    const close = /** @type {Element} */ (ev.target).closest('.pt-close');
    if (!close || card.classList.contains('pt-fr-closing') || !card.closest('.pt-frise')) return;
    ev.stopPropagation();
    card.classList.add('pt-fr-closing');
    const note = $('.pt-close-note', card);
    if (note) note.focus();
  }, true);
}

/** Says on the card since when it waits, and who waits. */
function cardState() {
  const zone = $('#view-pourtoi .pt-stack');
  const card = zone && $('.pt-card.above', zone);
  if (!card) return;
  const row = view.rows.find((r) => r.rid === Number(card.dataset.rid));
  const old = $('.pt-fr-state', card);
  if (old) old.remove();
  showConfidences(card);
  armCard(card);
  if (!row) return;
  const line = h('p', { class: 'pt-fr-state' },
    h('b', { text: tp(row.kind === 'later' ? 'frise.set_later' : 'frise.waiting') }),
    ` · ${tp('frise.since', { date: whenText(row.at) })} · ${tp('frise.expects_you', { name: row.author })}`);
  const who = $('.pt-qaddr', card) || $('.pt-cwho', card);
  if (who) who.after(line);
}

/** The card column shows the selected row: the card of the pile, or a settled question. */
function showSelected() {
  const main = $('#view-pourtoi .pt-main');
  const zone = main && $('.pt-stack', main);
  if (!main || !zone) return;
  // with no question to show, the first request of the system is open
  if (!view.rows.some((r) => r.key === view.selected)) {
    const first = view.rows.find((r) => r.rid != null && r.rid === ptState.current)
      || (view.rows.some((r) => r.kind === 'waiting') ? null : view.rows.find((r) => r.kind === 'system' && sectionOf(r)));
    if (first) view.selected = first.key;
  }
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
  if (!read) { if (!section) cardState(); showPin(); showUrgent(); return; }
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
  for (const old of main.querySelectorAll('.pt-fr-urgent')) old.remove();
  const chosen = view.rows[selectedIndex()];
  const host = $('.pt-fr-shown', main) || $('.pt-fr-past', main) || $('.pt-stack:not([hidden]) .pt-card.above', main);
  if (!host || (chosen && chosen.urgent)) return;
  const lines = view.rows.filter((r) => r.urgent).map((row) => {
    const n = Number(row.author);
    const kind = row.key === 'sys-permissions' ? 'permission' : 'disconnection';
    return h('button', { class: 'pt-fr-urgent', type: 'button', onclick: () => select(row, 'click'),
      text: tp(`frise.waits_${kind}_${n === 1 ? 'one' : 'many'}`, { n }) });
  });
  host.prepend(...lines);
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
  view.selected = row.key;
  if (from !== 'hover') view.pinned = true;
  const zone = $('#view-pourtoi .pt-stack');
  if (row.rid != null && row.kind !== 'past' && zone) {
    const later = row.kind === 'later';
    if (later && from === 'click') writeLater(bringBackLate(readLater(), row.rid));
    ptState.peek = later && from !== 'click' ? row.rid : null;
    if (!ptState.peek) ptState.current = row.rid;
    drawStack(zone);
  }
  if (row.kind === 'later' && from === 'click') view.rows = buildRows();
  paint();
  showSelected();
}

/**
 * The block under the card that a system row stands for, if it has one.
 * @param {Row} row
 * @returns {HTMLElement | null}
 */
function sectionOf(row) {
  const target = row.target ? $(`#view-pourtoi ${row.target}`) : null;
  return target && target.closest('.pt-steps > *, .pt-sides > *, .pt-main > .pt-assemblages');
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
  if (row && !held) view.selected = row.key;
  view.rows = buildRows();
  paint();
  showSelected();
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
  reveal(to);
}

/** @param {number} index */
function reveal(index) {
  const list = view.list;
  if (!list) return;
  const hs = heights();
  const top = hs.slice(0, index).reduce((a, b) => a + b, 0);
  if (top < list.scrollTop) list.scrollTop = top;
  else if (top + hs[index] > list.scrollTop + list.clientHeight) list.scrollTop = top + hs[index] - list.clientHeight;
  paint();
}

function onScroll() {
  const list = /** @type {HTMLElement} */ (view.list);
  paint();
  if (list.scrollTop < EDGE_PX) read('older');
  if (list.scrollHeight - list.scrollTop - list.clientHeight < EDGE_PX) read('newer');
}

function buildList() {
  const list = h('div', { class: 'pt-fr-list', role: 'listbox', tabindex: '0', 'aria-label': tp('frise.list_aria') });
  list.addEventListener('scroll', onScroll, { passive: true });
  list.addEventListener('pointermove', onMove);
  list.addEventListener('pointerleave', () => { view.over = false; clearTimeout(view.timer); });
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
  const scroll = list.scrollTop;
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
