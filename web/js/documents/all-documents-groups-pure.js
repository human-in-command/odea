// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';
import { applyFilters, holdsWords } from '../core/filter-bar-pure.js';
import { readKind, documentSign, readerOf, whatsNewLabel, attachedThreadsBadge, attachedThreadsCount, attachedThreadsList } from './documents-pure.js';

import { API_VIEWS, countOf, docExcerpt, docPreviewAttachmentIds, fileable, integer, isAgentNote, isFiledItem, isDraftDocument, isReading, modified, presentItems, text, viewState } from './all-documents-basics-pure.js';
import { dayLabel, day, inPeriod, whenAt } from './all-documents-dates-pure.js';

// Re-export split pure modules for existing callers.
export * from './all-documents-dates-pure.js';
export * from './all-documents-keys-pure.js';
export * from './all-documents-batch-pure.js';
export { fileable } from './all-documents-basics-pure.js';

/** @typedef {import('./all-documents-basics-pure.js').DocItem} DocItem */
/** @typedef {import('./all-documents-basics-pure.js').ViewInput} ViewInput */
/** @typedef {import('../core/filter-bar-pure.js').FilterDimension} FilterDimension */
/** @typedef {ReturnType<typeof line>} LineView */
/**
 * @typedef {{ cle: string, titre: string, sous: string, filId: number | null, jour?: string,
 *   rang?: number, items: DocItem[] }} GroupView
 */

/**
 * @param {DocItem | null | undefined} item
 * @param {string | null | undefined} [kind]
 * @returns {{ label: string, classe: string, aide: string }}
 */
export function lineSign(item, kind) {
  const g = kind || itemKind(item);
  const name = tp('docs.kind_document');
  const before = itemSign(item && item.nature, item && item.to_review, item, g);
  const state = item && item.state;
  if (item && item.archived_at) return { label: tp('core.palier_archive'), classe: 'archive', aide: tp('dt.tip_archived', { nom: name }) };
  if (!item || !state) return before;
  if (isFiledItem(item)) {
    if (item.resuming) return { label: tp('dt.with_agents_low'), classe: 'reprise', aide: tp('dt.tip_rework', { nom: name }) };
    if (readerOf(item)) return before;
    const [k, cssClass] = (typeof item.comment === 'string' && HOW[item.comment]) || ['docs.state_range', 'range'];
    const label = tp(k);
    return { label: label, classe: cssClass, aide: tp('dt.tip_filed', { nom: name, libelle: label }) };
  }
  if (!isReading(item.nature)) return before;
  if (item.audience === 'agents') return { label: tp('docs.state_note'), classe: 'note', aide: tp('dt.tip_note', { nom: name }) };
  if (state === 'new') return isAnswered(item) ? before : { label: tp('docs.state_nouveau'), classe: 'neuf', aide: tp('dt.tip_new', { nom: name }) };
  if (state === 'modified') return { label: tp('docs.state_modifie'), classe: 'modifie', aide: tp('dt.tip_mod', { nom: name }) };
  return { label: tp('docs.state_ouvert'), classe: 'ouvert', aide: tp('dt.tip_open', { nom: name }) };
}

/**
 * @param {DocItem} item
 */
function isAnswered(item) {
  const reader = readerOf(item);
  return reader ? reader.state === 'answered' : !!item.answered;
}

/**
 * @param {DocItem} item
 */
function isFiledByReader(item) {
  return readerOf(item)?.state === 'filed';
}

/**
 * @param {DocItem} item
 * @returns {string}
 */
function turnOf(item) {
  const turn = typeof item.turn === 'string' && TURN_ORDER.includes(item.turn) ? item.turn : 'none';
  const reader = readerOf(item);
  if (!reader) return turn;
  if (reader.state === 'to_answer') return 'human';
  return turn === 'human' ? 'none' : turn;
}

/**
 * @param {DocItem | null | undefined} item
 */
export function authorOf(item) {
  return (item && typeof item.author === 'string' && item.author.trim()) || '';
}

/**
 * @param {DocItem | null | undefined} item
 * @returns {number | null}
 */
function versionOf(item) {
  const v = item && item.version_max;
  return typeof v === 'number' && Number.isInteger(v) && v > 1 ? v : null;
}

/**
 * @param {DocItem | null | undefined} item
 * @param {Date} now
 */
export function line(item, now) {
  const n = (item && item.news) || {};
  // Modified diff applies only after first visit; unseen docs use the "new" badge.
  const state = item && item.state;
  const whatsNew = !state || state === 'modified' ? whatsNewLabel(n) : '';
  const kind = itemKind(item);
  const sg = lineSign(item, kind);
  const roleName = (item && typeof item.author_role === 'string' && item.author_role.trim()) || '';
  return {
    id: integer(item && item.id),
    filId: integer(item && item.thread_id),
    titre: text(item && item.title),
    genre: kind,
    fil: text(item && item.thread_subject),
    auteur: authorOf(item),
    role: roleName,
    signe: sg.label,
    classe: sg.classe,
    aide: sg.aide,
    lecture: isReading(item && item.nature),
    // Bold/dot only for unseen human docs (excludes agent notes and answered decks).
    nouveau: !!item && item.state === 'new' && item.audience !== 'agents' && !item.archived_at && !isAnswered(item) && !isFiledByReader(item),
    modifie: modified(n),
    nouveautes: whatsNew,
    quand: whenAt(item && item.activity_at, now),
    cree: item && item.created_at ? whenAt(item.created_at, now) : '',
    chemin: documentPath(item),
    rangeable: fileable(item),
    versionMax: versionOf(item),
    enReprise: !!(item && item.resuming),
    round: docRound(item),
    draft: isDraftDocument(item),
    progress: docProgress(item),
    previewIds: docPreviewAttachmentIds(item),
    excerpt: docExcerpt(item),
    attachedBadge: attachedThreadsBadge(item),
    attachedCount: attachedThreadsCount(item),
    attachedThreads: attachedThreadsList(item),
  };
}

/**
 * @param {LineView} l
 * @param {string | null | undefined} group
 */
export function lineMeta(l, group) {
  return [
    group === 'auteur' ? '' : l && l.auteur,
    group === 'fil' ? '' : l && l.fil,
    l && l.quand,
  ].filter(Boolean);
}

/**
 * @param {LineView} l
 */
export function lineHelp(l) {
  const who = l.auteur ? tp('dt.by_author', { a: l.auteur }) + (l.role ? ` (${l.role})` : '') : '';
  const dates = [l.cree ? tp('dt.posted_at', { d: l.cree }) : '', l.quand && l.quand !== '—' ? tp('dt.active_at', { d: l.quand }) : ''].filter(Boolean).join(', ');
  return [`${l.titre} — ${l.aide}`, who, dates].filter(Boolean).join(' · ');
}

/**
 * @param {Array<DocItem | null | undefined> | null | undefined} items
 * @param {ViewInput | null | undefined} e
 * @param {Date} [now]
 * @returns {DocItem[]}
 */
export function filterBy(items, e, now = new Date()) {
  const x = viewState(e);
  const shown = presentItems(items).filter((i) => !isDraftDocument(i)
    && (x.vue === 'notes' || !isAgentNote(i))
    && inPeriod(i.activity_at, x.periode, now)
    && holdsWords([i.title, i.thread_subject, i.author, docExcerpt(i)].join(' '), x.query));
  // applyFilters types rows as object[] and returns the same items.
  return /** @type {DocItem[]} */ (applyFilters(shown, documentDims(shown), x.filters));
}

// Group historical copies ("Mail X, v1".."v15") under the latest one.
const RE_VERSION_COPY = /^(.*?)(?:\s*[,—–·(-]+\s*|\s+)v(\d+)\)?\s*$/i;

/**
 * @param {unknown} title
 * @returns {string | null}
 */
export function titleSeriesKey(title) {
  const m = String(title || '').trim().match(RE_VERSION_COPY);
  if (!m) return null;
  const base = m[1].trim().toLowerCase().replace(/\s+/g, ' ');
  return base.length >= 4 ? base : null;
}

/**
 * @param {Array<DocItem | null | undefined> | null | undefined} items
 */
export function regroupCopiedVersions(items) {
  const out = [];
  const byKey = new Map();
  for (const it of items || []) {
    const base = it ? titleSeriesKey(it.title) : null;
    const key = it && base && it.thread_id ? `${it.thread_id}|${base}` : null;
    if (!key) {
      out.push({ principal: it, precedents: [] });
      continue;
    }
    let entry = byKey.get(key);
    if (!entry) {
      entry = { principal: it, precedents: [] };
      byKey.set(key, entry);
      out.push(entry);
    } else {
      entry.precedents.push(it);
    }
  }
  return out;
}

/**
 * @param {unknown} state
 */
export function threadStateLabel(state) {
  if (state === 'closed') return tp('docs.state_ferme');
  if (state === 'open') return tp('docs.state_ouvert');
  return state ? String(state) : '';
}

export const TURN_ORDER = ['human', 'agent', 'none'];

/**
 * @param {Array<DocItem | null | undefined> | null | undefined} items
 * @param {string} [group]
 * @param {Date} [now]
 * @returns {GroupView[]}
 */
export function groupUp(items, group = 'fil', now = new Date()) {
  /** @type {Map<string, GroupView>} */
  const g = new Map();
  /**
   * @param {string} key
   * @param {() => Omit<GroupView, 'items'>} newItem
   * @param {DocItem} i
   */
  const append = (key, newItem, i) => {
    let entry = g.get(key);
    if (!entry) {
      entry = { ...newItem(), items: [] };
      g.set(key, entry);
    }
    entry.items.push(i);
  };
  for (const i of presentItems(items)) {
    if (group === 'date') {
      const j = day(i.activity_at);
      append(`j${j}`, () => ({ cle: `j${j}`, titre: dayLabel(j, now), sous: '', filId: null, jour: j }), i);
    } else if (group === 'auteur') {
      const a = authorOf(i) || NO_AUTHOR;
      append(`a${a}`, () => ({ cle: `a${a}`, titre: a, sous: '', filId: null }), i);
    } else if (group === 'tour') {
      const t = turnOf(i);
      append(`t${t}`, () => ({ cle: `t${t}`, titre: tp(`docs.tour_${t}`), sous: '', filId: null, rang: TURN_ORDER.indexOf(t) }), i);
    } else {
      const id = integer(i.thread_id) || 0;
      append(`f${id}`, () => ({
        cle: `f${id}`, titre: text(i.thread_subject) || tp('dt.untitled_thread'), filId: id || null,
        sous: [id ? `#${id}` : '', threadStateLabel(i.thread_state)].filter(Boolean).join(' · '),
      }), i);
    }
  }
  const out = [...g.values()];
  if (group === 'date') out.sort((a, b) => (b.jour || '').localeCompare(a.jour || ''));
  if (group === 'auteur') out.sort((a, b) => a.titre.localeCompare(b.titre, 'fr'));
  if (group === 'tour') out.sort((a, b) => (a.rang ?? 0) - (b.rang ?? 0));
  return out;
}

// Key drives in-place DOM reuse so unchanged rows keep their nodes.
/**
 * @param {LineView} l
 * @param {string | null | undefined} group
 * @param {unknown} checked
 * @param {unknown} cursor
 */
export function lineSignature(l, group, checked, cursor) {
  return [l.titre, l.signe, l.classe, l.nouveau, l.nouveautes, l.quand, l.auteur, l.fil, l.rangeable,
    l.attachedCount || 0, group, checked ? 1 : 0, cursor ? 1 : 0].join('\u0001');
}

/**
 * @param {string | null | undefined} view
 * @param {unknown} filter
 * @returns {string}
 */
export function emptyLabel(view, filter) {
  if (filter) return tp('dt.empty_filters');
  switch (view) {
    case 'pour_moi': return tp('dt.empty_for_me');
    case 'a_trancher': return tp('dt.empty_decide');
    case 'notes': return tp('dt.empty_notes');
    case 'ranges': return tp('dt.empty_filed');
    case 'archives': return tp('dt.empty_archived');
    default: return tp('dt.empty_default');
  }
}

/**
 * @param {{ has_more?: unknown, next_cursor?: unknown } | null | undefined} page
 * @returns {string | null}
 */
export function nextCursor(page) {
  if (!page || !page.has_more || !page.next_cursor) return null;
  return String(page.next_cursor);
}

/**
 * @param {DocItem | null | undefined} item
 */
function itemKind(item) {
  const natureKind = isReading(item && item.nature) ? 'read' : 'decide';
  return readKind({ nature: natureKind, block_count: item && item.blocks });
}

/**
 * @param {unknown} natureKind
 * @param {unknown} toReview
 * @param {DocItem | null | undefined} seen
 * @param {string | null | undefined} kind
 */
function itemSign(natureKind, toReview, seen, kind) {
  const n = isReading(natureKind) ? 'read' : 'decide';
  return documentSign(n, toReview, seen, kind || readKind({ nature: n }));
}

/** @type {Record<string, [string, string]>} */
const HOW = {
  read: ['docs.state_lu', 'lu'],
  unopened: ['docs.filed_unread', 'range'],
  decided: ['docs.sign_tranche', 'tranche'],
  automatic: ['docs.filed_auto', 'range'],
};

/**
 * @param {Record<string, unknown> | null | undefined} accounts
 * @param {string} view
 * @returns {string}
 */
export function viewCount(accounts, view) {
  const n = accounts && accounts[API_VIEWS[view]];
  return Number.isInteger(n) ? String(n) : '';
}

export const NO_AUTHOR = 'Auteur inconnu';
export const CONTENT_TYPES = [
  { cle: '', key: 'docs.ct_all' },
  { cle: 'images', key: 'docs.ct_images' },
  { cle: 'text', key: 'docs.ct_text' },
  { cle: 'files', key: 'docs.ct_files' },
];
/**
 * @param {DocItem | null | undefined} item
 * @param {string | null | undefined} contentType
 * @returns {boolean}
 */
export function matchesContentType(item, contentType) {
  if (!contentType) return true;
  if (!item) return false;
  const previewIds = docPreviewAttachmentIds(item);
  const hasImages = item.has_images === true || previewIds.length > 0 || Number(item.images_count) > 0;
  const hasFiles = item.has_files === true || item.kind === 'file' || Number(item.files_count) > 0 || hasImages;
  const hasText = item.has_text === true || docExcerpt(item).length > 0 || (isReading(item.nature) && !hasImages);
  if (contentType === 'images') return hasImages;
  if (contentType === 'text') return hasText;
  if (contentType === 'files') return hasFiles;
  return true;
}
/**
 * @param {DocItem | null | undefined} item
 * @returns {number | null}
 */
export function docRound(item) {
  const r = item && item.round;
  return typeof r === 'number' && Number.isInteger(r) && r > 1 ? r : null;
}
/**
 * @param {DocItem | null | undefined} item
 */
export function docProgress(item) {
  if (!item || isReading(item.nature)) return null;
  const total = countOf(item.decisions) ?? countOf(item.total_blocks) ?? countOf(item.blocks) ?? 0;
  if (!(total > 0)) return null;
  const reader = readerOf(item);
  let decided = reader?.state === 'to_answer' ? total - reader.remaining : countOf(item.decided_blocks) ?? countOf(item.decided);
  const toReview = countOf(item.to_review);
  if (decided === null && toReview !== null) decided = Math.max(0, total - toReview);
  if (decided === null) return null;
  const clamped = Math.min(total, Math.max(0, decided));
  return { decided: clamped, total, pct: Math.round((clamped / total) * 100) };
}
/**
 * @param {DocItem | null | undefined} item
 * @returns {string[]}
 */
export function contentKinds(item) {
  return CONTENT_TYPES.map((c) => c.cle).filter((k) => k && matchesContentType(item, k));
}
/**
 * @param {Array<DocItem | null | undefined> | null | undefined} items
 * @returns {FilterDimension[]}
 */
export function documentDims(items) {
  const subjects = new Map(presentItems(items).map((i) => /** @type {[number | null, string]} */ ([integer(i.thread_id), text(i.thread_subject)])));
  // Saved view filters hold numeric thread IDs, hence the cast through unknown.
  const threadDim = /** @type {unknown} */ ({ key: 'thread', label: tp('dt.flt_thread'),
    of: (/** @type {DocItem | null | undefined} */ i) => integer(i && i.thread_id),
    name: (/** @type {number | null} */ id) => `#${id} ${subjects.get(id) || ''}`.trim() });
  return [
    { key: 'kind', label: tp('docs.ct_aria'), inline: true, of: contentKinds, name: (/** @type {string} */ k) => tp(`docs.ct_${k}`) },
    { key: 'project', label: tp('usage.repo'),
      of: (/** @type {DocItem | null | undefined} */ i) => {
        const projects = i && i.context_projects;
        return Array.isArray(projects) ? projects : [];
      }, name: String },
    { key: 'author', label: tp('dt.flt_author'), of: authorOf, name: String },
    /** @type {FilterDimension} */ (threadDim),
  ];
}
/**
 * @param {DocItem | null | undefined} item
 * @returns {string | null}
 */
export function documentPath(item) {
  const thread = integer(item && item.thread_id);
  const id = integer(item && item.id);
  if (!thread || !id) return null;
  return `/threads/${thread}/doc/t${id}`;
}
