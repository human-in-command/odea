// @ts-check
/*
 * Odea v2 — for-you-frieze-pure.js: the frieze of "For You" on wide screens: the history of the
 * questions and what waits, as one list; which part of it is in the page; and when pointing at
 * a row may change the card.
 *
 * Pure logic: neither DOM nor network.
 */

import { questionTitle, readableExcerpt } from './for-you-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiForYouHistoryItemJSON} HistoryItem */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiForYouHistoryPayloadJSON} HistoryPage */
/** @typedef {import('./for-you-sections-pure.js').Question} Question */
/** @typedef {import('./for-you-deck-pure.js').DeckEntry} DeckEntry */

/** The layout needs this width for the list and the card to fit without cutting anything. */
export const FRIEZE_QUERY = '(min-width: 1280px)';

/** How long the pointer rests on a row before the card follows. */
export const REST_MS = 220;
/** Longer while the pointer travels toward the card. */
export const CROSSING_MS = 450;

/**
 * The part of the history read so far. `next` asks for older questions, `previous` for newer
 * ones; null when that side holds nothing more.
 * @typedef {{ items: HistoryItem[], next: string | null, previous: string | null }} History
 */

/** The requests an agent waits on against a clock: ahead of the approvals. */
const EXPIRES = new Set(['sys-permissions', 'sys-disconnections']);
/** More than a row can show: its end is cut by the screen. */
const ROW_CHARS = 300;
const HEAD_PX = 44;
const ROW_PX = 64;
const OPEN_PX = 132;

/** @type {History} */
export const NO_HISTORY = { items: [], next: null, previous: null };

/**
 * One page merged into what is already read, newest first; a question read again replaces what
 * was known of it. `side` says which cursor the page moves: 'first' (the newest page, or a
 * refresh of it), 'older' or 'newer'.
 * @param {History} history
 * @param {HistoryPage} page
 * @param {'first' | 'older' | 'newer'} side
 * @returns {History}
 */
export function mergePage(history, page, side) {
  const byId = new Map(history.items.map((item) => [item.request_id, item]));
  for (const item of page.items || []) byId.set(item.request_id, item);
  const items = [...byId.values()].sort((a, b) => b.request_id - a.request_id);
  // a refresh of the newest page does not forget how far down the reading went
  const next = side === 'newer' || (side === 'first' && history.items.length) ? history.next : page.next_cursor;
  const previous = side === 'older' ? history.previous : page.previous_cursor;
  return { items, next, previous };
}

/**
 * Who settled a question that waits no more: the person, the automatic answer, its author by
 * withdrawing it, the person by closing it unanswered, or nobody recorded (an older question).
 * @param {HistoryItem} item
 * @returns {'you' | 'other' | 'auto' | 'withdrawn' | 'closed_by_you' | 'closed'}
 */
export function settledBy(item) {
  // an automatic answer held by the person is their own answer
  if (item.auto && item.auto.status !== 'held' && !item.answered_by_name) return 'auto';
  if (item.answered_at) return item.answered_by_name ? 'you' : 'other';
  if (item.withdrawn_by === 'author') return 'withdrawn';
  if (item.withdrawn_by === 'reader') return 'closed_by_you';
  return 'closed';
}

/**
 * A question that its thread's closing settled alone: no answer, no withdrawal, a closed thread.
 * @param {HistoryItem} item
 * @returns {boolean}
 */
export function settledByThread(item) {
  return settledBy(item) === 'closed' && !item.withdrawn_at && !!item.thread_closed_at;
}

/**
 * The second line of a settled question when its thread is closed: the words the first line
 * does not already say. The first line says "no answer" for a question closed by its reader or
 * an older one; for a question withdrawn by its author, this line says it. Null when the thread
 * is open, or when the closing settled the question alone.
 * @param {HistoryItem} item
 * @returns {{ key: 'frise.thread_closed' | 'frise.thread_closed_no_answer' } | null}
 */
export function threadNote(item) {
  if (!item.thread_closed_at || settledByThread(item)) return null;
  const withdrawnUnanswered = !item.answered_at && settledBy(item) === 'withdrawn';
  return { key: withdrawnUnanswered ? 'frise.thread_closed_no_answer' : 'frise.thread_closed' };
}

/**
 * The words of the answer given: the chosen options, then the text; empty when nothing was
 * answered.
 * @param {HistoryItem} item
 * @returns {string}
 */
export function answerWords(item) {
  const options = Array.isArray(item.options) ? /** @type {string[]} */ (item.options) : [];
  const chosen = chosenOptions(item).map((i) => options[i]).filter(Boolean);
  return [...chosen, item.answer_text || ''].filter(Boolean).join(' · ');
}

/**
 * @param {HistoryItem} item
 * @returns {number[]}
 */
export function chosenOptions(item) {
  if (item.answer_options && item.answer_options.length) return item.answer_options;
  return item.auto && item.auto.option != null ? [item.auto.option] : [];
}

/**
 * One row of the list. `key` is stable across reads; `rid` is the question or deck it shows
 * (negative for a deck), null for a heading or a request of the system.
 * @typedef {object} Row
 * @property {string} key
 * @property {'head' | 'past' | 'waiting' | 'later' | 'system'} kind
 * @property {number | null} rid
 * @property {string} title the question, or the heading
 * @property {string} author
 * @property {string} subject
 * @property {string} at when asked or settled, ISO
 * @property {string | null} [code] the author's session, which colors their badge
 * @property {string | null} [repo]
 * @property {string} [answer]
 * @property {ReturnType<typeof settledBy>} [by]
 * @property {boolean} [deck]
 * @property {boolean} [urgent] an agent is stopped until the human acts
 * @property {string} [target] where the card of a request of the system is, as a selector
 */

/** @param {string | null | undefined} content */
export function rowTitle(content) {
  const { title, body } = questionTitle(content || '');
  return title || readableExcerpt(body).slice(0, ROW_CHARS);
}

/**
 * @param {Question | HistoryItem} q
 * @param {Row['kind']} kind
 * @returns {Row}
 */
function questionRow(q, kind) {
  return { key: `q${q.request_id}`, kind, rid: q.request_id, title: rowTitle(q.content),
    author: q.author_session_role || q.author_repo || q.author_handle || '',
    subject: q.thread_subject || `#${q.thread_id}`, at: q.created_at,
    code: q.author_session_code, repo: q.author_repo };
}

/** @param {HistoryItem} item @returns {Row} */
function pastRow(item) {
  const by = settledBy(item);
  return { ...questionRow(item, 'past'), by, answer: answerWords(item),
    at: item.answered_at || (item.auto && item.auto.sent_at) || item.withdrawn_at || item.created_at };
}

/** @param {DeckEntry} entry @param {Row['kind']} kind @returns {Row} */
function deckRow(entry, kind) {
  return { key: `d${entry.deck.id}`, kind, rid: entry.request_id, title: entry.deck.title,
    author: entry.deck.author || '', subject: entry.thread_subject, at: entry.created_at, deck: true };
}

/**
 * What the screen knows of the present: the questions and decks that wait (the server's read),
 * those put later here, those answered here, and the requests of the system.
 * @typedef {object} Live
 * @property {(Question | DeckEntry)[]} waiting
 * @property {number[]} later
 * @property {{ has(rid: number): boolean }} done
 * @property {Row[]} system
 */

/** @param {Row} a @param {Row} b */
const newerFirst = (a, b) => (Date.parse(b.at) || 0) - (Date.parse(a.at) || 0);

/**
 * The whole list, the newest at the top: what waits (in the order of the pile), what was put
 * later, what is settled. A question changes group only when a read says so.
 * @param {History} history
 * @param {Live} live
 * @param {(group: 'past' | 'waiting' | 'later') => string} heading
 * @returns {Row[]}
 */
export function friezeRows(history, live, heading) {
  const liveIds = new Set(live.waiting.map((q) => q.request_id));
  const putLater = new Set(live.later);
  const past = history.items.filter((i) => !i.waiting && !liveIds.has(i.request_id)).map(pastRow);
  const rowOf = (/** @type {Question | DeckEntry} */ q) => {
    const kind = putLater.has(q.request_id) ? 'later' : 'waiting';
    return 'deck' in q ? deckRow(q, kind) : questionRow(q, kind);
  };
  const present = live.waiting.filter((q) => !live.done.has(q.request_id)).map(rowOf);
  // waiting on the server but not on this screen: set aside by a reminder
  const reminded = history.items.filter((i) => i.waiting && !liveIds.has(i.request_id) && !live.done.has(i.request_id))
    .map((i) => questionRow(i, 'later'));
  const groups = /** @type {const} */ ([
    // a permission or a lost machine stops an agent: it comes before the questions
    ['waiting', [...live.system.filter((r) => r.urgent).sort((a, b) => Number(EXPIRES.has(b.key)) - Number(EXPIRES.has(a.key))), ...present.filter((r) => r.kind === 'waiting'),
      ...live.system.filter((r) => !r.urgent)]],
    ['later', [...present.filter((r) => r.kind === 'later'), ...reminded].sort(newerFirst)],
    ['past', past],
  ]);
  return groups.flatMap(([group, rows]) => (rows.length
    ? [/** @type {Row} */ ({ key: `h-${group}`, kind: 'head', rid: null, title: heading(group), author: '', subject: '', at: '' }), ...rows]
    : []));
}

/** @param {Date} d the local day, as a number that orders */
const dayOf = (d) => d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate();

/**
 * What a row says of its day, above the hour: nothing for today, nothing while the day is the
 * one of the row above, else yesterday or the date.
 * @param {string} at
 * @param {string} above when the row above was, empty for the first of its group
 * @param {Date} now
 * @returns {'yesterday' | 'date' | null}
 */
export function dayMark(at, above, now) {
  const day = dayOf(new Date(at));
  if (day === dayOf(now) || (above && dayOf(new Date(above)) === day)) return null;
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  return day === dayOf(yesterday) ? 'yesterday' : 'date';
}

/**
 * @param {string} at
 * @param {Date} now
 */
export function isToday(at, now) { return dayOf(new Date(at)) === dayOf(now); }

/**
 * How far a row is from the selected one, as four steps of emphasis.
 * @param {number} index
 * @param {number} selected
 * @returns {0 | 1 | 2 | 3}
 */
export function emphasis(index, selected) {
  if (selected < 0) return 2;
  const d = Math.abs(index - selected);
  if (d === 0) return 0;
  if (d <= 1) return 1;
  return d <= 4 ? 2 : 3;
}

/** Past this distance from the selected row, the others are all as short. */
const FARTHEST = 6;

/**
 * How many rows away from the selected one, up to where the fading ends; 0 with none selected.
 * @param {number} index
 * @param {number} selected
 */
export function distance(index, selected) {
  return selected < 0 ? 0 : Math.min(FARTHEST, Math.abs(index - selected));
}

/**
 * The rows to put in the page for a scroll position, and the empty heights that stand for the
 * others. `heights` holds one height per row (measured, or estimated).
 * @param {number[]} heights
 * @param {number} scrollTop
 * @param {number} viewport
 * @param {number} [overscan] pixels drawn beyond each edge
 */
export function visibleWindow(heights, scrollTop, viewport, overscan = 300) {
  const from = scrollTop - overscan;
  const to = scrollTop + viewport + overscan;
  let start = 0;
  let above = 0;
  while (start < heights.length && above + heights[start] <= from) above += heights[start++];
  let end = start;
  let shown = above;
  while (end < heights.length && shown < to) shown += heights[end++];
  let below = 0;
  for (let i = end; i < heights.length; i++) below += heights[i];
  return { start, end, above, below };
}

/**
 * The height of every row. They are fixed, the same for all but the open one, so a scroll
 * position is exact before anything is drawn.
 * @param {{ key: string, kind: string }[]} rows
 * @param {string | null} selected
 */
export function rowHeights(rows, selected) {
  return rows.map((r) => (r.kind === 'head' ? HEAD_PX : r.key === selected ? OPEN_PX : ROW_PX));
}

/** @param {number[]} heights @param {number} index where that row starts */
export function topOf(heights, index) {
  let top = 0;
  for (let i = 0; i < index; i++) top += heights[i];
  return top;
}

/**
 * Where the list was: the first question at or under `offset` pixels from the top of the view,
 * so that rows arriving above do not move what is read. Never a heading: the first one stays
 * first whatever arrives under it.
 * @param {string[]} keys
 * @param {number[]} heights
 * @param {number} scrollTop
 * @param {number} [offset]
 * @returns {{ key: string, delta: number } | null}
 */
export function anchorAt(keys, heights, scrollTop, offset = 0) {
  let top = 0;
  for (let i = 0; i < keys.length; i++) {
    if (!keys[i].startsWith('h-') && top + heights[i] > scrollTop + offset) return { key: keys[i], delta: top - scrollTop };
    top += heights[i];
  }
  return null;
}

/**
 * Whether the next page on a side is to be read.
 * @param {'older' | 'newer'} side
 * @param {{ scrollTop: number, scrollHeight: number, clientHeight: number }} list
 * @param {number} edge
 */
export function nearEdge(side, { scrollTop, scrollHeight, clientHeight }, edge) {
  return (side === 'newer' ? scrollTop : scrollHeight - scrollTop - clientHeight) < edge;
}

/**
 * The threads kept under the card: the pinned ones first, then the latest the user takes part
 * in; six, or three, or the few there are.
 * @template {{ last_activity_at?: string | null }} T
 * @param {T[]} threads
 * @param {(t: T) => boolean} pinned
 * @param {(t: T) => boolean} takesPart
 */
export function shownThreads(threads, pinned, takesPart) {
  const latest = (/** @type {T} */ t) => Date.parse(t.last_activity_at || '') || 0;
  const kept = threads.filter((t) => pinned(t) || takesPart(t))
    .sort((a, b) => Number(pinned(b)) - Number(pinned(a)) || latest(b) - latest(a));
  return kept.slice(0, kept.length >= 6 ? 6 : 3);
}

/**
 * The title and the rest of a question: its own title, else its first sentence, never said
 * twice. A question opening on a list or a block keeps its whole body.
 * @param {string} content
 * @returns {{ title: string | null, body: string }}
 */
export function splitQuestion(content) {
  const named = questionTitle(content);
  if (named.title) return named;
  const { body } = named;
  if (/^(```|\||[-*+]\s|\d+[.)]\s|>)/.test(body)) return { title: null, body };
  const line = body.split('\n')[0];
  const sentence = /^.*?[.?!…](?=\s|$)/.exec(line);
  const first = sentence ? sentence[0] : line;
  return { title: readableExcerpt(first) || null, body: body.slice(first.length).trim() };
}

/**
 * The scroll position that puts the anchor back where it was; null when its row is gone.
 * @param {{ key: string, delta: number } | null} anchor
 * @param {string[]} keys
 * @param {number[]} heights
 */
export function scrollFor(anchor, keys, heights) {
  const at = anchor ? keys.indexOf(anchor.key) : -1;
  if (at < 0 || !anchor) return null;
  let top = 0;
  for (let i = 0; i < at; i++) top += heights[i];
  return Math.max(0, top - anchor.delta);
}

/**
 * Where the pointer is inside the list, and how far it moved since it was last seen; both in
 * the list's own frame.
 * @param {{ x: number, y: number }} last
 * @param {{ clientX: number, clientY: number }} pointer
 * @param {number} listTop the top of the list in the window
 */
export function pointerTravel(last, { clientX, clientY }, listTop) {
  const at = { x: clientX, y: clientY - listTop };
  return { at, dx: at.x - last.x, dy: at.y - last.y };
}

/**
 * @param {number} decisions the questions still waiting here
 * @param {number | null | undefined} badge what the server counts for the tab
 * @param {number} read the decisions of that same read
 */
export function headlineCount(decisions, badge, read) {
  return decisions + Math.max(0, (Number(badge) || 0) - read);
}

/**
 * Whether pointing at a row may change the card, and after how long at rest; null when it may
 * not: the card is pinned, or an answer is begun on it. A move mostly to the right is a trip
 * to the card, which waits longer.
 * @param {{ pinned: boolean, drafting: boolean, dx: number, dy: number }} pointer
 * @returns {number | null}
 */
export function hoverDelay({ pinned, drafting, dx, dy }) {
  if (pinned || drafting) return null;
  return dx > 0 && dx > Math.abs(dy) * 0.6 ? CROSSING_MS : REST_MS;
}

/**
 * The row the arrows reach from `from`: headings are stepped over, the ends hold.
 * @param {Row[]} rows
 * @param {number} from
 * @param {1 | -1} step
 */
export function arrowTarget(rows, from, step) {
  for (let i = from + step; i >= 0 && i < rows.length; i += step) {
    if (rows[i].kind !== 'head') return i;
  }
  return from;
}
