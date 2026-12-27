// @ts-check

import { readerOf, whatsNewLabel } from './documents-pure.js';

/**
 * @typedef {{ preview_attachment_ids?: unknown, preview_attachment_id?: unknown,
 *   excerpt?: unknown, deck_state?: unknown, doc_state?: unknown, state?: unknown,
 *   round?: unknown, audience?: unknown, id?: unknown, thread_id?: unknown, title?: unknown,
 *   thread_subject?: unknown, thread_state?: unknown, author?: unknown, author_role?: unknown,
 *   nature?: unknown, turn?: unknown, resuming?: unknown, archived_at?: unknown,
 *   activity_at?: unknown, created_at?: unknown, version_max?: unknown, news?: unknown,
 *   comment?: unknown, blocks?: unknown, total_blocks?: unknown, decided_blocks?: unknown,
 *   decided?: unknown, decisions?: unknown, to_review?: unknown, has_images?: unknown, has_files?: unknown,
 *   has_text?: unknown, images_count?: unknown, files_count?: unknown, kind?: unknown,
 *   context_projects?: unknown, attached_count?: unknown, answered?: unknown, reader?: unknown }} DocItem
 */
/**
 * @typedef {{ vue?: unknown, periode?: unknown, query?: unknown,
 *   filters?: Record<string, string[]> | null, groupe?: unknown }} ViewInput
 */
export const VIEWS = [
  { cle: 'pour_moi', libelle: 'Pour moi' },
  { cle: 'a_trancher', libelle: 'À trancher' },
  { cle: 'notes', libelle: 'Notes des agents' },
  { cle: 'ranges', libelle: 'Rangés' },
  { cle: 'archives', libelle: 'Archivés' },
];
export const DEFAULT_VIEW = 'pour_moi';
// Chip keys are local to the screen (memory/labels); API uses its own view names.
/** @type {Record<string, string>} */
export const API_VIEWS = { pour_moi: 'for_me', a_trancher: 'to_decide', notes: 'notes', ranges: 'filed', archives: 'archived' };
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
/** @param {DocItem | null | undefined} item */
export function docExcerpt(item) {
  const raw = item && typeof item.excerpt === 'string' ? item.excerpt : '';
  return raw.replace(/\s+/g, ' ').trim();
}
/** @param {DocItem | null | undefined} item */
export function isDraftDocument(item) {
  if (!item || !(item.deck_state === 'draft' || item.doc_state === 'draft' || item.state === 'draft')) return false;
  // A deck back in draft for a later round was delivered before, so it stays listed (#130).
  return !(Number(item.round) > 1);
}
/** @param {DocItem | null | undefined} item */
export function isAgentNote(item) {
  return !!(item && item.audience === 'agents');
}
/** @param {Parameters<typeof whatsNewLabel>[0]} n */
export function modified(n) { return whatsNewLabel(n) !== ''; }
/** @param {unknown} natureKind */
export function isReading(natureKind) { return natureKind !== 'decide'; }
// Keep explicit grouping choice only ('' when none) so default grouping is not persisted as a choice.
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

/** @param {any} e */
export function groupOf(e) {
  const x = viewState(e);
  return x.groupe || (x.vue === 'pour_moi' ? 'tour' : 'fil');
}

// Persist groupeChoisi only; legacy stored `groupe` was never an explicit user choice.
/** @param {any} e */
export function memoryOf(e) {
  const x = viewState(e);
  return { vue: x.vue, groupeChoisi: x.groupe || null };
}

/**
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
 * @param {DocItem | null | undefined} item
 */
export function fileable(item) {
  return !!item && !item.archived_at && !isFiledItem(item);
}

/**
 * @param {DocItem} item
 */
export function isFiledItem(item) {
  const reader = readerOf(item);
  return reader ? reader.state === 'filed' : item.state === 'filed';
}

/**
 * @param {unknown} n
 * @returns {number | null}
 */
export function integer(n) {
  const v = typeof n === 'string' && /^\d+$/.test(n) ? Number(n) : n;
  return typeof v === 'number' && Number.isInteger(v) && v > 0 ? v : null;
}

/**
 * @param {unknown} v
 * @returns {string}
 */
export function text(v) {
  return typeof v === 'string' ? v : '';
}

/**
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
 * @param {unknown} v
 * @returns {number | null}
 */
export function countOf(v) {
  return typeof v === 'number' && Number.isInteger(v) ? v : null;
}
