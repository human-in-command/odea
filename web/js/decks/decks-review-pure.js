// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';
import { DEFAULT_CHOICE, filterId, filtersOf, keyStroke, statusClass, statusLabel } from './decks-choices-pure.js';
import { HEADING, accounts, asksDecision, commentedByHuman, headerTitle, isContent, isHeader, isSection, isToReview, lines } from './decks-blocks-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */
/** @typedef {import('./decks-choices-pure.js').FilterEntry} FilterEntry */

/** @typedef {{ getItem(key: string): string | null, setItem(key: string, value: string): void, removeItem(key: string): void } | null | undefined} DraftStorage */

/** @typedef {{ total: number, decided: number, counts: Record<string, number>, parts: { status: string, pct: number, cssClass: string }[] }} DeckSummary */

/** @typedef {{ empty: boolean, text: string, action: string }} FilterBanner */

/** @typedef {{ block: number | string, what: string }} FocusTarget */

/** @typedef {{ title: string | null, excerpt: string }} TextPreview */

/**
 * @param {unknown} doc
 * @returns {boolean}
 */
export function visitOnOpen(doc) {
  return !!doc;
}

/**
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
  // Commented-without-verdict blocks leave decided count for labels, but stay handled in doneForm.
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

// Compute row grouping on all blocks so filtered-out panels still separate neighbors.
/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {DeckBlock[] | null | undefined} all
 * @returns {DeckBlock[][]}
 */
export function laidOutRows(blocks, all) {
  /** @type {Map<number, number>} */
  const row = new Map();
  let n = 0;
  let open = false;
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
  } catch (e) {}
}

/**
 * @param {string | number} tid
 * @param {string | number} docId
 * @returns {string}
 */
export function documentFeedbackPath(tid, docId) {
  return `/api/v3/ui/threads/${tid}/decks/${docId}/feedback`;
}

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {Set<number>} later
 * @param {readonly DeckChoice[]} [choice]
 * @param {number} [remaining] the server's count of choices still asked
 * @returns {{ title: string, subtitle: string, later: DeckBlock[] }}
 */
export function stackBottom(blocks, later, choice = DEFAULT_CHOICE, remaining = 0) {
  const b = summary(blocks, choice);
  const remainder = b.counts.to_review;
  if (!b.total) return { title: tp('trv.deck_end'), subtitle: '', later: [] };
  const slice = tn('trv.blocks_decided_of', b.decided, { total: b.total });
  return {
    title: !remainder && !remaining && b.decided > 0 ? tp('trv.all_decided') : tp('trv.deck_end'),
    subtitle: remainder ? tp('trv.deck_end_sub_rest', { tranche: slice, reste: remainder }) : `${slice}.`,
    later: (blocks || []).filter((x) => isToReview(x) && later.has(x.id)),
  };
}

/**
 * @param {string | number} id
 * @returns {string}
 */
export const blockDraftKey = (id) => `odea.remb.${id}`;

/**
 * @param {string | number} id
 * @returns {string}
 */
export const documentDraftKey = (id) => `odea.remd.${id}`;

/**
 * @template {{ keep(id: number, v: unknown): void, has(id: number): boolean }} T
 * @param {T} store
 * @param {(id: number, changed: boolean, typed: boolean) => void} onKeep
 * @returns {T & { type: (id: number, v: unknown) => void }}
 */
export function watchedDrafts(store, onKeep) {
  return {
    ...store,
    keep(id, v) { const had = store.has(id); store.keep(id, v); onKeep(id, had !== store.has(id), false); },
    type(/** @type {number} */ id, /** @type {unknown} */ v) { store.keep(id, v); onKeep(id, false, true); },
  };
}

/**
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
     * @param {number} id
     */
    has: (id) => read(id).trim() !== '',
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
    blocks: () => [...memory].filter(([, t]) => t.trim()).map(([id]) => id),
    /**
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
 * @template T
 * @param {T | null | undefined} current
 * @param {T | null | undefined} guard
 * @returns {T | null}
 */
export function keptBeforeFilter(current, guard) {
  return guard ?? current ?? null;
}

/**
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
  return { empty: false, text: tp('trv.filter_shown', { f: f[1], panels: tn('docs.blocks', shown), total: Math.max(total, shown) }),
    action: tp('trv.show_all') };
}

/**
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
 * @param {unknown} sent
 * @param {unknown} draft
 * @returns {boolean}
 */
export function sendClears(sent, draft) {
  return String(draft || '').trim() === String(sent || '').trim();
}

// Browser fires change when a redraw removes a focused textarea; ignore unchanged
// values so an already-sent remark draft is not resurrected.
/**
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
 * @param {number} dx
 * @param {number} dy
 * @param {number} [threshold]
 * @returns {boolean}
 */
export function isTouch(dx, dy, threshold = 10) {
  return Math.hypot(dx || 0, dy || 0) < threshold;
}


export const PREVIEW_MAX = 220;

const CODE = /^\s{0,3}(```|~~~)/;

/**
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
