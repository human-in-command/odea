// @ts-check
/*
 * Odea v2 — all-documents-basics-pure.js: what a document of the all-threads view
 * is — the vocabulary of its chips and periods, the row basics (kinds, excerpt,
 * modification) and the state of the view. The view module and its line rendering
 * both read it; it reads nothing of theirs. Pure: no DOM, no network.
 */

import { whatsNewLabel } from './documents-pure.js';

/**
 * A document of the all-threads list as these rules read it: the list item's fields that
 * decide its preview, excerpt, state and audience.
 * @typedef {{ preview_attachment_ids?: unknown, preview_attachment_id?: unknown,
 *   excerpt?: unknown, deck_state?: unknown, doc_state?: unknown, state?: unknown,
 *   round?: unknown, audience?: unknown, id?: unknown, thread_id?: unknown, title?: unknown,
 *   thread_subject?: unknown, thread_state?: unknown, author?: unknown, author_role?: unknown,
 *   nature?: unknown, turn?: unknown, resuming?: unknown, archived_at?: unknown,
 *   activity_at?: unknown, created_at?: unknown, version_max?: unknown, news?: unknown,
 *   comment?: unknown, blocks?: unknown, total_blocks?: unknown, decided_blocks?: unknown,
 *   decided?: unknown, to_review?: unknown, has_images?: unknown, has_files?: unknown,
 *   has_text?: unknown, images_count?: unknown, files_count?: unknown, kind?: unknown,
 *   context_projects?: unknown, attached_count?: unknown, answered?: unknown }} DocItem
 */
/**
 * The view state as the URL and the memory give it; any key the rules do not know falls back.
 * @typedef {{ vue?: unknown, periode?: unknown, query?: unknown,
 *   filters?: Record<string, string[]> | null, groupe?: unknown }} ViewInput
 */
/** The five chips, exclusive, in order (`vue=`). */
export const VIEWS = [
  { cle: 'pour_moi', libelle: 'Pour moi' },
  { cle: 'a_trancher', libelle: 'À trancher' },
  { cle: 'notes', libelle: 'Notes des agents' },
  { cle: 'ranges', libelle: 'Rangés' },
  { cle: 'archives', libelle: 'Archivés' },
];
export const DEFAULT_VIEW = 'pour_moi';
// The chip keys are local to the screen (labels, memory of the last chip); the API has its
// own names for the views and their counts.
/** @type {Record<string, string>} */
export const API_VIEWS = { pour_moi: 'for_me', a_trancher: 'to_decide', notes: 'notes', ranges: 'filed', archives: 'archived' };
/** The periods; empty: any date. */
export const PERIODS = [
  { cle: '', libelle: 'Toute date' },
  { cle: 'jour', libelle: 'Aujourd’hui' },
  { cle: '7j', libelle: '7 jours' },
  { cle: '30j', libelle: '30 jours' },
];
export const GROUPS = [
  { cle: 'tour', libelle: 'Par tour' },
  { cle: 'fil', libelle: 'Par fil' },
  { cle: 'date', libelle: 'Par date' },
  { cle: 'auteur', libelle: 'Par auteur' },
];

export const VIEW_KEYS = new Set(VIEWS.map((v) => v.cle));
const PERIOD_KEYS = new Set(PERIODS.map((p) => p.cle));
const GROUP_KEYS = new Set(GROUPS.map((g) => g.cle));

/**
 * Extracts normalized preview image attachment IDs from a document list item.
 * Supports `preview_attachment_ids` (array) or `preview_attachment_id` (single ID).
 */
/** @param {DocItem | null | undefined} item */
export function docPreviewAttachmentIds(item) {
  if (!item) return [];
  if (Array.isArray(item.preview_attachment_ids) && item.preview_attachment_ids.length) {
    return item.preview_attachment_ids.map((id) => Number(id)).filter((id) => Number.isInteger(id) && id > 0);
  }
  const single = Number(item.preview_attachment_id);
  if (Number.isInteger(single) && single > 0) return [single];
  return [];
}
/**
 * Extracts a clean plain-text excerpt from a document list item if available.
 */
/** @param {DocItem | null | undefined} item */
export function docExcerpt(item) {
  const raw = item && typeof item.excerpt === 'string' ? item.excerpt : '';
  return raw.replace(/\s+/g, ' ').trim();
}
/** @param {DocItem | null | undefined} item */
export function isDraftDocument(item) {
  if (!item || !(item.deck_state === 'draft' || item.doc_state === 'draft' || item.state === 'draft')) return false;
  // a deck back in draft for a later round was delivered before: it stays listed (#130)
  return !(Number(item.round) > 1);
}
/** @param {DocItem | null | undefined} item */
export function isAgentNote(item) {
  return !!(item && item.audience === 'agents');
}
/** The "modified" sign: the label of news is not empty. */
/** @param {Parameters<typeof whatsNewLabel>[0]} n */
export function modified(n) { return whatsNewLabel(n) !== ''; }
/** `decide` or, failing that, `read`. */
/** @param {unknown} natureKind */
export function isReading(natureKind) { return natureKind !== 'decide'; }
/**
 * The chip, what narrows it (period, search, filters of the bar) and the grouping the reader
 * chose, never anything else: an unknown key takes back its default value. `groupe` is the
 * explicit choice only, '' when there is none: the default grouping is computed by
 * `groupOf`, at each view, so that it is never saved as if it had been chosen.
 */
/** @param {ViewInput | null | undefined} e */
export function viewState(e) {
  const x = e || {};
  const viewKey = typeof x.vue === 'string' && VIEW_KEYS.has(x.vue) ? x.vue : DEFAULT_VIEW;
  return {
    vue: viewKey,
    periode: typeof x.periode === 'string' && PERIOD_KEYS.has(x.periode) ? x.periode : '',
    query: typeof x.query === 'string' ? x.query : '',
    filters: x.filters && typeof x.filters === 'object' ? x.filters : {},
    groupe: typeof x.groupe === 'string' && GROUP_KEYS.has(x.groupe) ? x.groupe : '',
  };
}

/**
 * The grouping in force: the one the reader chose, else "For me" groups by turn (whose move it
 * is) and the other views by thread.
 */
/** @param {any} e */
export function groupOf(e) {
  const x = viewState(e);
  return x.groupe || (x.vue === 'pour_moi' ? 'tour' : 'fil');
}

/**
 * What one visit leaves for the next: the chip, and the grouping only when the reader chose
 * one (`groupeChoisi`). A `groupe` key written by an earlier version was never a choice.
 */
/** @param {any} e */
export function memoryOf(e) {
  const x = viewState(e);
  return { vue: x.vue, groupeChoisi: x.groupe || null };
}

/**
 * Reads what `memoryOf` wrote (`raw`: the stored text, or null); {} when unreadable.
 * @param {string|null} raw
 */
export function rememberedView(raw) {
  /** @type {any} */
  let stored = null;
  try { stored = JSON.parse(raw || 'null'); } catch (err) { stored = null; }
  if (!stored || typeof stored !== 'object') return {};
  return { vue: stored.vue, groupe: stored.groupeChoisi };
}

/**
 * What the human can file: not already filed, not archived.
 * @param {DocItem | null | undefined} item
 */
export function fileable(item) {
  return !!item && !item.archived_at && item.state !== 'filed';
}

/**
 * A positive whole number, given as a number or as a string of digits; null otherwise.
 * @param {unknown} n
 * @returns {number | null}
 */
export function integer(n) {
  const v = typeof n === 'string' && /^\d+$/.test(n) ? Number(n) : n;
  return typeof v === 'number' && Number.isInteger(v) && v > 0 ? v : null;
}

/**
 * A text field as read: its string, or '' when it is not one.
 * @param {unknown} v
 * @returns {string}
 */
export function text(v) {
  return typeof v === 'string' ? v : '';
}

/**
 * The items of a list that exist: null entries are left out.
 * @param {Array<DocItem | null | undefined> | null | undefined} list
 * @returns {DocItem[]}
 */
export function presentItems(list) {
  /** @type {DocItem[]} */
  const out = [];
  for (const i of list || []) if (i) out.push(i);
  return out;
}

/**
 * A whole number taken from a count field; null when the field is not one.
 * @param {unknown} v
 * @returns {number | null}
 */
export function countOf(v) {
  return typeof v === 'number' && Number.isInteger(v) ? v : null;
}
