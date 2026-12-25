// @ts-check

import { hasFilters, pruneFilters } from '../core/filter-bar-pure.js';
import { API_VIEWS, DEFAULT_VIEW, VIEW_KEYS, isAgentNote, isDraftDocument, isReading, viewState } from './all-documents-basics-pure.js';

import { documentDims } from './all-documents-groups-pure.js';

/** @typedef {import('./all-documents-basics-pure.js').DocItem} DocItem */
/** @typedef {import('./all-documents-basics-pure.js').ViewInput} ViewInput */

export { whatsNewLabel } from './documents-pure.js';

export const HEADING = 'Documents';
export const UNDO_MS = 6000;
// Page size cap matching the server ceiling.
const LIMIT = 200;

export const DOC_FILTERS = [
  { cle: 'to_decide', key: 'docs.flt_to_decide' },
  { cle: 'to_read', key: 'docs.flt_to_read' },
  { cle: 'files', key: 'docs.flt_files' },
  { cle: 'agent_notes', key: 'docs.flt_agent_notes' },
  { cle: 'drafts', key: 'docs.flt_drafts' },
  { cle: 'archived', key: 'docs.flt_archived' },
];

/**
 * @param {ViewInput | null | undefined} e
 */
export function activeFilter(e) {
  const x = viewState(e);
  return !!(x.periode || x.query.trim() || hasFilters(x.filters));
}

/**
 * @param {ViewInput | null | undefined} e
 */
export function unfiltered(e) {
  return { ...viewState(e), periode: '', query: '', filters: {} };
}

/**
 * @param {ViewInput | null | undefined} e
 * @param {DocItem[]} items
 */
export function pruneDocumentFilters(e, items) {
  const x = viewState(e);
  return { ...x, filters: pruneFilters(items, documentDims(items), x.filters) };
}

/**
 * @param {string} view
 * @param {{ limit?: number, after?: string | number | null } | null | undefined} page
 */
export function viewPath(view, page) {
  const q = new URLSearchParams();
  q.set('view', API_VIEWS[VIEW_KEYS.has(view) ? view : DEFAULT_VIEW]);
  const p = page || {};
  q.set('limit', String(p.limit || LIMIT));
  if (p.after) q.set('after', String(p.after));
  return `/api/v3/ui/documents?${q}`;
}

// Tab badge counts new docs only (server counts.new excludes notes and modified docs).
export const BADGE_PATH = '/api/v3/ui/documents?view=for_me&limit=1';
/**
 * @param {{ counts?: unknown } | null | undefined} page
 */
export function badge(page) {
  const counts = page && page.counts;
  const n = counts && typeof counts === 'object' && 'new' in counts ? counts.new : undefined;
  return typeof n === 'number' && Number.isInteger(n) && n > 0 ? n : 0;
}

export {
  NO_AUTHOR, CONTENT_TYPES, matchesContentType, docRound, docProgress, contentKinds, documentDims, documentPath, whenAt, day, dayLabel, inPeriod, lineSign, fileable, authorOf, line, lineMeta, lineHelp, filterBy, titleSeriesKey, regroupCopiedVersions, threadStateLabel, groupUp, fileAllLabel, batchActions, actionTargets, batchPath, actionRequests, doneItemLabel, cancellation, archiveQuestion, checkedLabel, nextAfter, range, moveItem, shortcut, SWIPE_PX, swiped, lineSignature, emptyLabel, nextCursor, viewCount,
} from './all-documents-groups-pure.js';

export {
  VIEWS, DEFAULT_VIEW, API_VIEWS, PERIODS, GROUPS, docPreviewAttachmentIds, docExcerpt, isDraftDocument, isAgentNote, isReading, modified, viewState, groupOf, memoryOf, rememberedView,
} from './all-documents-basics-pure.js';
