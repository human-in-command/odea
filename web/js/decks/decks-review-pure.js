// @ts-check
/*
 * Odea v2 — decks-review-pure.js: the walk of a review: the summary and rows of a deck, the drafts, the focus
 * after a decision, the grid, the board columns. It reads the other deck modules;
 * nothing reads it back.
 *
 * Pure logic: neither DOM nor network.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { DEFAULT_CHOICE, filterId, filtersOf, keyStroke, statusClass, statusLabel } from './decks-choices-pure.js';
import { HEADING, accounts, asksDecision, commentedByHuman, headerTitle, isContent, isHeader, isSection, isToReview, lines } from './decks-blocks-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */
/** @typedef {import('./decks-choices-pure.js').FilterEntry} FilterEntry */

/**
 * The storage the drafts and the view are kept in (the browser's `localStorage`, or nothing).
 * @typedef {{ getItem(key: string): string | null, setItem(key: string, value: string): void, removeItem(key: string): void } | null | undefined} DraftStorage
 */

/**
 * The summary of a deck: how many panels ask a decision, how many are decided, the counts per
 * filter (`counts`, with `commente`, the decided-by-a-human count), and the parts of the bar (`parts`).
 * @typedef {{ total: number, decided: number, counts: Record<string, number>, parts: { status: string, pct: number, cssClass: string }[] }} DeckSummary
 */

/**
 * A banner of a filter: whether it leaves the view empty, its text and its action.
 * @typedef {{ empty: boolean, text: string, action: string }} FilterBanner
 */

/**
 * Where the focus goes after a decision: the block and what to focus in it.
 * @typedef {{ block: number | string, what: string }} FocusTarget
 */

/**
 * The preview of a text block on its thumbnail: its Markdown title and the start of its text.
 * @typedef {{ title: string | null, excerpt: string }} TextPreview
 */

/**
 * Opening records the visit of any document: it marks it "opened" without taking it out of
 * the list; only "File" (or "I'm done") files it. Unknown document (failed read): no visit.
 * @param {unknown} doc
 * @returns {boolean}
 */
export function visitOnOpen(doc) {
  return !!doc;
}

/**
 * "n / total decided", over the panels that ask a decision, and the parts of the bar (one
 * per choice, in order: kept, to redo, discarded by default), in rounded percentages.
 * `cssClass`: the color of the part; an agent's choice, neutral, is told apart from its
 * neighbor by its rank (`ch-1` to `ch-6`).
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {readonly DeckChoice[]} [choice]
 * @returns {DeckSummary}
 */
export function summary(blocks, choice = DEFAULT_CHOICE) {
  const c = accounts(blocks, choice);
  const asking = (blocks || []).filter(asksDecision);
  const commented = asking.filter((b) => b.status === 'to_review' && commentedByHuman(b)).length;
  /** @param {number} n */
  const pct = (n) => (asking.length ? Math.round((100 * n) / asking.length) : 0);
  // a block commented without a decision has its counter, "N commented", and no longer
  // counts as decided; only the label changes: it remains handled for "I'm done" (doneForm)
  return {
    total: asking.length, decided: asking.length - c.to_review - commented, counts: { ...c, commente: commented },
    parts: [
      ...choice.map((x, i) => {
        const k = statusClass(x.key);
        return { status: x.key, pct: pct(c[filterId(x.key)]), cssClass: k === 'neutre' ? `st-neutre ch-${i + 1}` : `st-${k}` };
      }),
      { status: 'commente', pct: pct(commented), cssClass: 'st-commente' },
    ],
  };
}

/**
 * The rows of a section: by default one block per row (1 column, contract `rangees(blocs)`
 * unchanged); in Board mode side by side (`columns` = 2 or 3), consecutive cards outside a
 * section group by `columns` to compare variants head on.
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {number} [columns]
 * @returns {DeckBlock[][]}
 */
export function rows(blocks, columns = 1) {
  const n = Number.isInteger(columns) && columns > 1 ? Math.min(columns, 3) : 1;
  if (n <= 1) return (blocks || []).map((b) => [b]);
  /** @type {DeckBlock[][]} */
  const out = [];
  /** @type {DeckBlock[]} */
  let cur = [];
  const push = () => { if (cur.length) { out.push(cur); cur = []; } };
  for (const b of blocks || []) {
    if (isSection(b)) { push(); out.push([b]); }
    else {
      cur.push(b);
      if (cur.length >= n) push();
    }
  }
  push();
  return out;
}

/**
 * The rows of a deck its agent laid out: a panel goes below the one before it, or beside
 * it (`beside`). `blocks`, the shown ones of a section; `all`, every block of the deck: a
 * panel a filter hides still separates its neighbors.
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {DeckBlock[] | null | undefined} all
 * @returns {DeckBlock[][]}
 */
export function laidOutRows(blocks, all) {
  /** @type {Map<number, number>} */
  const row = new Map();
  let n = 0;
  let open = false; // a panel above, in this chapter, to stand beside
  for (const b of all || []) {
    if (b.archived || isContent(b)) continue;
    if (!b.beside || !open || isHeader(b)) n += 1;
    open = !isHeader(b);
    row.set(b.id, n);
  }
  /** @type {DeckBlock[][]} */
  const out = [];
  /** @type {number | undefined} */
  let last;
  for (const b of blocks || []) {
    const r = row.get(b.id);
    if (out.length && r !== undefined && r === last) out[out.length - 1].push(b);
    else out.push([b]);
    last = r;
  }
  return out;
}

/**
 * The greatest current version among the live blocks of the document (at least 1).
 * @param {(DeckBlock | null | undefined)[] | null | undefined} blocks
 * @returns {number}
 */
export function maxDocumentVersion(blocks) {
  let max = 1;
  for (const b of blocks || []) {
    if (b && !b.archived && Number.isInteger(b.version) && /** @type {number} */ (b.version) > max) max = /** @type {number} */ (b.version);
  }
  return max;
}

export const BOARD_COLUMNS_KEY = 'odea.trv.cols';

/**
 * @param {DraftStorage} storage
 * @param {number} cols
 */
export function keepBoardColumns(storage, cols) {
  try {
    if (storage && (cols === 1 || cols === 2 || cols === 3)) storage.setItem(BOARD_COLUMNS_KEY, String(cols));
  } catch (e) { /* storage refused */ }
}

/**
 * The unified exit path (`send` to the thread / `validate` & file).
 * @param {string | number} tid
 * @param {string | number} docId
 * @returns {string}
 */
export function documentFeedbackPath(tid, docId) {
  return `/api/v3/ui/threads/${tid}/decks/${docId}/feedback`;
}

/**
 * The end of the pile (phones, same grammar as "For You as cards"): the title, the summary
 * in one sentence, and the blocks put "later" that are still to see, in document order.
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {Set<number>} later
 * @param {readonly DeckChoice[]} [choice]
 * @returns {{ title: string, subtitle: string, later: DeckBlock[] }}
 */
export function stackBottom(blocks, later, choice = DEFAULT_CHOICE) {
  const b = summary(blocks, choice);
  const remainder = b.counts.to_review;
  if (!b.total) return { title: tp('trv.deck_end'), subtitle: '', later: [] };
  const slice = tn('trv.blocks_decided_of', b.decided, { total: b.total });
  return {
    title: remainder ? tp('trv.deck_end') : tp('trv.all_decided'),
    subtitle: remainder ? tp('trv.deck_end_sub_rest', { tranche: slice, reste: remainder }) : `${slice}.`,
    later: (blocks || []).filter((x) => isToReview(x) && later.has(x.id)),
  };
}

/**
 * The key of a block draft in storage (the former one: a draft typed before this version is
 * read back).
 */

/*
 * -- Remark drafts and filters: a remark typed and not yet sent is never lost, neither by a
 * status, a block change, a filter leaving no block, the 8 s reread, a send refusal, nor a
 * browser refusing storage.
 */

/**
 * @param {string | number} id
 * @returns {string}
 */
export const blockDraftKey = (id) => `odea.remb.${id}`;

/**
 * The key of the draft of the document's global remark: one draft per target, the document
 * apart from blocks.
 * @param {string | number} id
 * @returns {string}
 */
export const documentDraftKey = (id) => `odea.remd.${id}`;

/**
 * Remark drafts, one per block: in memory first, copied into `storage` (localStorage) to
 * survive reload. A missing or raising storage (private browsing, blocked data) leaves
 * memory alone, without error. An empty draft erases it (after sending).
 * @param {DraftStorage} storage
 */
export function drafts(storage) {
  /** @type {Map<number, string>} */
  const memory = new Map();
  /** @type {Map<number, string>} */
  const docMemory = new Map();
  /** @type {boolean | undefined | null} */
  let persisted = null;
  /**
   * @template T
   * @param {(s: NonNullable<DraftStorage>) => T} f
   * @param {T} [fallback]
   * @returns {T | undefined}
   */
  const attempt = (f, fallback = undefined) => {
    if (!storage) return fallback;
    try { return f(storage); } catch (e) { return fallback; }
  };
  /** @param {number} id */
  const read = (id) => {
    if (!memory.has(id)) memory.set(id, attempt((s) => s.getItem(blockDraftKey(id)), null) || '');
    return memory.get(id) || '';
  };
  /** @param {number} id */
  const readDocument = (id) => {
    if (!docMemory.has(id)) docMemory.set(id, attempt((s) => s.getItem(documentDraftKey(id)), null) || '');
    return docMemory.get(id) || '';
  };
  return {
    read,
    /**
     * @param {number} id
     * @param {unknown} v
     */
    keep(id, v) {
      const t = v === null || v === undefined ? '' : String(v);
      memory.set(id, t);
      attempt((s) => (t ? s.setItem(blockDraftKey(id), t) : s.removeItem(blockDraftKey(id))));
    },
    /**
     * True if the block carries a draft that says something (the indicator).
     * @param {number} id
     */
    has: (id) => read(id).trim() !== '',
    /** The draft of the document's global remark, same rules. */
    readDocument,
    /**
     * @param {number} id
     * @param {unknown} v
     */
    keepDocument(id, v) {
      const t = v === null || v === undefined ? '' : String(v);
      docMemory.set(id, t);
      attempt((s) => (t ? s.setItem(documentDraftKey(id), t) : s.removeItem(documentDraftKey(id))));
    },
    /** @param {number} id */
    hasDocument: (id) => readDocument(id).trim() !== '',
    /** The blocks with a draft known by this page. */
    blocks: () => [...memory].filter(([, t]) => t.trim()).map(([id]) => id),
    /**
     * True if storage really keeps the drafts (writing then erasing a test key passes);
     * false if it is missing or refuses: the draft then only lives for the life of the page.
     * @returns {boolean}
     */
    persistent() {
      if (persisted === null) {
        persisted = attempt((s) => { s.setItem(blockDraftKey('essai'), '1'); s.removeItem(blockDraftKey('essai')); return true; },
          false);
      }
      return !!persisted;
    },
  };
}

/**
 * The block to find again when the filter changes: the one the person chose (`guard`) wins
 * over the one the screen took by default; failing that, the current one. A filter leaving
 * no block (null current) does not forget it.
 * @template T
 * @param {T | null | undefined} current
 * @param {T | null | undefined} guard
 * @returns {T | null}
 */
export function keptBeforeFilter(current, guard) {
  return guard ?? current ?? null;
}

/**
 * The current block in the shown list: the current one if still there, else the kept block
 * if there, else the first; null if the list is empty.
 * @template T
 * @param {T[]} list
 * @param {T | null | undefined} current
 * @param {T | null | undefined} guard
 * @returns {T | null}
 */
export function currentBlock(list, current, guard) {
  if (current !== null && current !== undefined && list.includes(current)) return current;
  if (guard !== null && guard !== undefined && list.includes(guard)) return guard;
  return list.length ? list[0] : null;
}

/** @type {Record<string, string>} */
const NONE = { to_review: 'trv.none_to_see', kept: 'trv.none_kept', to_redo: 'trv.none_redo',
  discarded: 'trv.none_discarded', captures: 'trv.none_files' };

/**
 * The banner of a set filter: what it shows, or, if it leaves no block, why the view is
 * empty; with what removes it. null for "All". `shown`: the shown blocks; `total`: the
 * live blocks; `filters`: those of the screen (`filtersOf`).
 * @param {string} filter
 * @param {number} shown
 * @param {number} total
 * @param {FilterEntry[]} [filters]
 * @returns {FilterBanner | null}
 */
export function filterBanner(filter, shown, total, filters = filtersOf()) {
  const f = filters.find(([c]) => c === filter);
  if (!f || filter === 'tout') return null;
  const name = tp('trv.the_filter', { f: f[1] });
  if (!shown) {
    const hidden = total > 1 ? tp('trv.hides_many', { n: total }) : total === 1 ? tp('trv.hides_one')
      : tp('trv.finds_nothing');
    const noneOf = NONE[filter] ? tp(NONE[filter]) : tp('trv.none_custom', { f: f[1] });
    return { empty: true, text: `${noneOf} : ${name} ${hidden}.`, action: tp('trv.show_all') };
  }
  return { empty: false, text: tp('trv.filter_shown', { f: f[1], blocs: tn('docs.blocks', shown), total: Math.max(total, shown) }),
    action: tp('trv.show_all') };
}

/**
 * "3 kept", "1 discarded", "2 to redo": a counter of the summary, which reads as a number
 * and not as a button. A choice set by the agent keeps its label: "2 Yes".
 * @param {string} status
 * @param {number} n
 * @param {readonly DeckChoice[]} [choice]
 * @returns {string}
 */
export function accountLabel(status, n, choice = DEFAULT_CHOICE) {
  /** @type {Record<string, string>} */
  const keys = { kept: 'trv.cnt_kept', discarded: 'trv.cnt_discarded', to_redo: 'trv.cnt_redo',
    to_review: 'trv.cnt_to_see', commente: 'trv.cnt_commented' };
  return keys[status] ? tn(keys[status], n) : `${n} ${statusLabel(status, choice)}`;
}

/**
 * After a successful send of `sent`, does the draft get erased? Yes if it still says the
 * same thing; no if the person typed again during the send (the rest stays a draft).
 * @param {unknown} sent
 * @param {unknown} draft
 * @returns {boolean}
 */
export function sendClears(sent, draft) {
  return String(draft || '').trim() === String(sent || '').trim();
}

/**
 * Keeps as a draft what is typed in `ta`: `keep(text)`, only when the text differs from the
 * last one kept. A rendering that removes the focused input makes the browser fire `change`
 * with a text already kept: keeping it again would bring back the draft of a remark just
 * sent.
 * @param {{ value: string, _lastVal?: string, addEventListener: (type: string, fn: () => void) => void }} ta
 * @param {(text: string) => void} keep
 */
export function followDraft(ta, keep) {
  ta._lastVal = ta.value;
  const sync = () => {
    if (ta.value === ta._lastVal) return;
    ta._lastVal = ta.value;
    keep(ta.value);
  };
  ta.addEventListener('input', sync);
  ta.addEventListener('change', sync);
}

/**
 * The question to ask before leaving the document, or null: only if storage refuses drafts
 * (`persistent` false) and a block of the document (`docIds`) carries a non-empty draft
 * (`hasDraft`). With storage, the draft comes back: nothing to ask.
 */
/* -- Continuation (defects found by the end-to-end test). */

/**
 * @param {boolean} persistent
 * @param {number[] | null | undefined} hasDraft
 * @param {number[] | null | undefined} docIds
 * @param {boolean} documentDraft
 * @returns {string | null}
 */
export function leaveQuestion(persistent, hasDraft, docIds, documentDraft) {
  if (persistent) return null;
  const doc = new Set(docIds || []);
  let n = (hasDraft || []).filter((id) => doc.has(id)).length;
  if (documentDraft) n += 1;
  if (!n) return null;
  return n > 1 ? tp('trv.leave_unsent_many', { n })
    : tp('trv.leave_unsent_one');
}

/**
 * The banner of a draft waiting on a block the filter hides: `shown` (shown ids), `docIds`
 * (document blocks, in order), `hasDraft` (ids with a non-empty draft). null if the filter
 * is "All" or no draft is hidden. "Go back to it" leads to the first, in document order.
 * @param {string | null | undefined} filter
 * @param {(number | string)[] | null | undefined} shown
 * @param {(number | string)[] | null | undefined} docIds
 * @param {(number | string)[] | null | undefined} hasDraft
 * @returns {{ id: number | string, ids: (number | string)[], text: string, action: string } | null}
 */
export function hiddenDrafts(filter, shown, docIds, hasDraft) {
  if (!filter || filter === 'tout') return null;
  const seenOnes = new Set(shown || []);
  const br = new Set(hasDraft || []);
  const ids = (docIds || []).filter((id) => br.has(id) && !seenOnes.has(id));
  if (!ids.length) return null;
  const text = ids.length === 1 ? tp('trv.draft_hidden_one', { id: ids[0] })
    : tp('trv.draft_hidden_many', { ids: ids.map((x) => `#${x}`).join(', ') });
  return { id: ids[0], ids, text, action: tp('trv.go_back_to_it') };
}

/**
 * Where focus goes after a decision on `id` (button `clicked`): `before` and `after`, the ids
 * shown before and after. The next card still shown; without a next, the button itself if
 * the card is still there; else the previous card; null if nothing is shown any more.
 * @param {(number | string)[] | null | undefined} before
 * @param {number | string} id
 * @param {(number | string)[] | null | undefined} after
 * @param {string} clicked
 * @returns {FocusTarget | null}
 */
export function focusAfterDecision(before, id, after, clicked) {
  const remainder = new Set(after || []);
  const i = (before || []).indexOf(id);
  if (i >= 0) for (let j = i + 1; j < (before || []).length; j++) if (remainder.has((before || [])[j])) return { block: (before || [])[j], what: 'carte' };
  if (remainder.has(id)) return { block: id, what: `st-${clicked}` };
  if (i >= 0) for (let j = i - 1; j >= 0; j--) if (remainder.has((before || [])[j])) return { block: (before || [])[j], what: 'carte' };
  return null;
}

/**
 * A tap, not a swipe: the finger did not move beyond the threshold (in pixels). On the image
 * of a card, a tap opens the viewer; beyond, it is a gesture (and the following click is
 * swallowed).
 * @param {number} dx
 * @param {number} dy
 * @param {number} [threshold]
 * @returns {boolean}
 */
export function isTouch(dx, dy, threshold = 10) {
  return Math.hypot(dx || 0, dy || 0) < threshold;
}

// -- the grid of a document to decide -------------

/** The key the view is kept under in storage (kept as it is: it is data of the user's browser). */
export const VIEW_KEY = 'odea.trv.vue';

/**
 * The view chosen last time (List or Grid); list by default.
 * @param {DraftStorage} storage
 * @returns {string}
 */
export function keptView(storage) {
  try { return storage && storage.getItem(VIEW_KEY) === 'grille' ? 'grille' : 'liste'; } catch (e) { return 'liste'; }
}

/**
 * @param {DraftStorage} storage
 * @param {string} view
 */
export function keepView(storage, view) {
  try { if (storage) storage.setItem(VIEW_KEY, view === 'grille' ? 'grille' : 'liste'); } catch (e) { /* storage refused: the view lives for the life of the page */ }
}

/**
 * @param {string} mode
 * @returns {number}
 */
export function gridColumns(mode) { return mode === 'mobile' ? 2 : 3; }

/**
 * The neighboring thumbnail of `id` by an arrow: left and right in order, up and down from
 * one row to another, same column (the last of a shorter row). `groups`: the thumbnail ids
 * of each section, which starts a row. null at the edge.
 * @template T
 * @param {T[][] | null | undefined} groups
 * @param {T} id
 * @param {string} keyName
 * @param {number} columns
 * @returns {T | null}
 */
export function gridNeighbor(groups, id, keyName, columns) {
  /** @type {T[][]} */
  const ranks = [];
  for (const g of groups || []) for (let i = 0; i < g.length; i += columns) ranks.push(g.slice(i, i + columns));
  const flat = ranks.flat();
  if (!flat.length || !['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(keyName)) return null;
  const r = ranks.findIndex((x) => x.includes(id));
  if (r < 0) return flat[0];
  if (keyName === 'ArrowLeft' || keyName === 'ArrowRight') {
    const j = flat.indexOf(id) + (keyName === 'ArrowRight' ? 1 : -1);
    return j >= 0 && j < flat.length ? flat[j] : null;
  }
  const target = ranks[r + (keyName === 'ArrowDown' ? 1 : -1)];
  if (!target) return null;
  return target[Math.min(ranks[r].indexOf(id), target.length - 1)];
}

export const PREVIEW_MAX = 220;

const CODE = /^\s{0,3}(```|~~~)/;

/**
 * The preview of a text block on its thumbnail: its Markdown title (null without) and the
 * start of its text, without markup.
 * @param {DeckBlock | null | undefined} b
 * @returns {TextPreview}
 */
export function textPreview(b) {
  /** @type {DeckBlock} */
  const block = b || { id: 0 };
  const l = lines(block);
  const title = HEADING.test(l[0] || '') ? headerTitle(block) || null : null;
  const body = (title ? l.slice(1) : l).filter((x) => !CODE.test(x) && !/^\s*\|?\s*:?-{2,}/.test(x));
  let t = body.join(' ')
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/[*`]/g, '')
    .replace(/\|/g, ' ')
    .replace(/(^|\s)(#{1,6}|>|[-+]|\d+\.)\s/g, '$1')
    .replace(/\s+/g, ' ')
    .trim();
  if (t.length > PREVIEW_MAX) t = `${t.slice(0, PREVIEW_MAX).trimEnd()}…`;
  return { title, excerpt: t };
}

/**
 * The action of the grid footer on phones: switch to cards, on what remains to see.
 * @param {number} n
 * @returns {string}
 */
export function decideRestLabel(n) {
  if (!n) return tp('trv.grid_review_cards');
  return n === 1 ? tp('trv.grid_decide_one') : tp('trv.grid_decide_many', { n });
}
