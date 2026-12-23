// @ts-check
/*
 * Odea v2 — all-documents-groups-pure.js: the lines, grouping and labels of the
 * Documents-of-all-threads view: the sign and author of a card, grouping by thread / date /
 * author with copied-version merging, and the batch action labels. Pure: no DOM, no network.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { formatDayMonth, formatHourMinute, formatWeekday, parisDayKey } from '../core/formats-pure.js';
import { applyFilters, holdsWords } from '../core/filter-bar-pure.js';
import { readKind, documentSign, whatsNewLabel, attachedThreadsBadge, attachedThreadsCount, attachedThreadsList } from './documents-pure.js';

import { API_VIEWS, docExcerpt, docPreviewAttachmentIds, isAgentNote, isDraftDocument, isReading, modified, viewState } from './all-documents-basics-pure.js';

/** @typedef {import('./all-documents-basics-pure.js').DocItem} DocItem */
/** @typedef {import('./all-documents-basics-pure.js').ViewInput} ViewInput */
/** @typedef {import('../core/filter-bar-pure.js').FilterDimension} FilterDimension */
/**
 * One request of a batch action: its route and its body (`ids` in batch, `audience` for a note).
 * @typedef {{ chemin: string, corps?: { ids?: Array<number | null>, audience?: string } }} ActionRequest
 */
/** @typedef {ReturnType<typeof line>} LineView */
/**
 * A group of the list: its key, its title and sub-title, the thread it stands for, its sort
 * key for the date and turn groupings, and its items.
 * @typedef {{ cle: string, titre: string, sous: string, filId: number | null, jour?: string,
 *   rang?: number, items: DocItem[] }} GroupView
 */



/**
 * The sign of a line: its label, its class and its tooltip.
 * @param {DocItem | null | undefined} item
 * @param {string | null | undefined} [kind]
 * @returns {{ libelle: string, classe: string, aide: string }}
 */
export function lineSign(item, kind) {
  const g = kind || itemKind(item);
  const name = tp(g === 'assemblage' ? 'docs.kind_assemblage' : 'docs.kind_document');
  const before = itemSign(item && item.nature, item && item.to_review, item, g);
  const state = item && item.state;
  if (item && item.archived_at) return { libelle: tp('core.palier_archive'), classe: 'archive', aide: tp('dt.tip_archived', { nom: name }) };
  if (!item || !state) return before;
  if (state === 'filed') {
    if (item.resuming) return { libelle: tp('dt.with_agents_low'), classe: 'reprise', aide: tp('dt.tip_rework', { nom: name }) };
    const [k, cssClass] = (typeof item.comment === 'string' && HOW[item.comment]) || ['docs.state_range', 'range'];
    const label = tp(k);
    return { libelle: label, classe: cssClass, aide: tp('dt.tip_filed', { nom: name, libelle: label }) };
  }
  if (!isReading(item.nature)) return before;
  if (item.audience === 'agents') return { libelle: tp('docs.state_note'), classe: 'note', aide: tp('dt.tip_note', { nom: name }) };
  if (state === 'new') return { libelle: tp('docs.state_nouveau'), classe: 'neuf', aide: tp('dt.tip_new', { nom: name }) };
  if (state === 'modified') return { libelle: tp('docs.state_modifie'), classe: 'modifie', aide: tp('dt.tip_mod', { nom: name }) };
  return { libelle: tp('docs.state_ouvert'), classe: 'ouvert', aide: tp('dt.tip_open', { nom: name }) };
}

/**
 * What the human can file: not already filed, not archived.
 * @param {DocItem | null | undefined} item
 */
export function fileable(item) {
  return !!item && !item.archived_at && item.state !== 'filed';
}

/**
 * The author as read: the agent; the role of its session goes in the tooltip.
 * @param {DocItem | null | undefined} item
 */
export function authorOf(item) {
  return (item && typeof item.author === 'string' && item.author.trim()) || '';
}

/**
 * The version number of a copy, when it has several (more than one).
 * @param {DocItem | null | undefined} item
 * @returns {number | null}
 */
function versionOf(item) {
  const v = item && item.version_max;
  return typeof v === 'number' && Number.isInteger(v) && v > 1 ? v : null;
}

/**
 * An item of GET /api/v3/ui/documents, grouped into what the line shows.
 * @param {DocItem | null | undefined} item
 * @param {Date} now
 */
export function line(item, now) {
  const n = (item && item.news) || {};
  // The gap since the visit: for a modified document. Never opened, everything in it counts
  // as new ("1 bloc ajouté"): the "new" sign is enough.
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
    signe: sg.libelle,
    classe: sg.classe,
    aide: sg.aide,
    lecture: isReading(item && item.nature),
    // The dot and bold: never opened, for the human (not a note).
    nouveau: !!item && item.state === 'new' && item.audience !== 'agents' && !item.archived_at,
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
 * The meta of a line of the view: author, thread (except when grouped by thread: it is on
 * the group line), activity date.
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
 * The tooltip: title, sign, author and role, dates.
 * @param {LineView} l
 */
export function lineHelp(l) {
  const who = l.auteur ? tp('dt.by_author', { a: l.auteur }) + (l.role ? ` (${l.role})` : '') : '';
  const dates = [l.cree ? tp('dt.posted_at', { d: l.cree }) : '', l.quand && l.quand !== '—' ? tp('dt.active_at', { d: l.quand }) : ''].filter(Boolean).join(', ');
  return [`${l.titre} — ${l.aide}`, who, dates].filter(Boolean).join(' · ');
}

// -- filtering and grouping
// --------------------------------------------------------------------

/**
 * The items that pass what is set (period, search, filters of the bar), drafts left out, and
 * the notes of agents too outside their chip.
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
  // applyFilters types its rows as object[]; it returns the very rows it was given.
  return /** @type {DocItem[]} */ (applyFilters(shown, documentDims(shown), x.filters));
}

// Grouping without losing historical copies ("Mail X, v1" .. "Mail X, v15") under the most
// recent one, with its previous versions unfoldable in one click.
const RE_VERSION_COPY = /^(.*?)(?:\s*[,—–·(-]+\s*|\s+)v(\d+)\)?\s*$/i;

/**
 * The title without its version suffix, lowercased, for a copied document; null when the title
 * has no version suffix or the rest is too short.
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
 * Groups, within a list of items (of one group or thread), the numbered copies of the same
 * thread (`thread_id` + same `titleSeriesKey`): returns `[{ principal, precedents }]` in
 * order of first encounter, without losing any older document (they remain accessible under
 * `precedents`).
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
 * The state of a thread on the group line.
 * @param {unknown} state
 */
export function threadStateLabel(state) {
  if (state === 'closed') return tp('docs.state_ferme');
  if (state === 'open') return tp('docs.state_ouvert');
  return state ? String(state) : '';
}

/** The turns, in the order of the groups of "By turn": waiting for you, then the agent, then nothing. */
export const TURN_ORDER = ['human', 'agent', 'none'];

/**
 * The groups of the list, in order: by thread (the most recently active first: the server's
 * order), by date (the day of the last activity, most recent first), by author
 * (alphabetical). Each group: `{cle, titre, sous, filId, items}`; items keep the order
 * received (activity).
 * @param {Array<DocItem | null | undefined> | null | undefined} items
 * @param {string} [group]
 * @param {Date} [now]
 * @returns {GroupView[]}
 */
export function groupUp(items, group = 'fil', now = new Date()) {
  /** @type {Map<string, GroupView>} */
  const g = new Map();
  /**
   * Adds an item to the group of `key`, made from `newItem` when first met.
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
      const t = typeof i.turn === 'string' && TURN_ORDER.includes(i.turn) ? i.turn : 'none';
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

/**
 * "Tout ranger (3)": the fileable lines of a group; nothing for one alone, which has its own button.
 * @param {number} n
 * @returns {string}
 */
export function fileAllLabel(n) { return n > 1 ? tp('docs.file_all', { n }) : ''; }

// -- batch actions
// -----------------------------------------------------------------------------

/**
 * The actions of the batch bar, according to the chip and what is checked: `{cle, libelle,
 * danger?}`. File (what is not), Unfile (Filed), Mark new, It is a note / It is for me (not
 * a deck to decide: that one is always for the human), Archive for everyone… (confirmed;
 * Restore in Archived).
 * @param {string | null | undefined} view
 * @param {Array<DocItem | null | undefined> | null | undefined} chosenList
 */
export function batchActions(view, chosenList) {
  const xs = presentItems(chosenList);
  if (!xs.length) return [];
  if (view === 'archives') return [{ cle: 'restaurer', libelle: tp('dt.restore_all') }];
  const out = [];
  if (xs.some(fileable)) out.push({ cle: 'ranger', libelle: tp('docs.dismiss') });
  if (xs.some((i) => i.state === 'filed')) out.push({ cle: 'deranger', libelle: tp('dt.put_back') });
  out.push({ cle: 'nouveau', libelle: tp('dt.mark_new') });
  const reclassifiable = xs.filter((i) => isReading(i.nature));
  if (reclassifiable.some((i) => i.audience !== 'agents')) out.push({ cle: 'note', libelle: tp('dt.is_note') });
  if (reclassifiable.some((i) => i.audience === 'agents')) out.push({ cle: 'pour_moi', libelle: tp('dt.is_for_me') });
  out.push({ cle: 'archiver', libelle: tp('dt.archive_all_dots'), danger: true });
  return out;
}

/**
 * The items concerned by an action (the others are left).
 * @param {string} key
 * @param {Array<DocItem | null | undefined> | null | undefined} chosenList
 * @returns {DocItem[]}
 */
export function actionTargets(key, chosenList) {
  const xs = presentItems(chosenList);
  if (key === 'ranger') return xs.filter(fileable);
  if (key === 'deranger') return xs.filter((i) => i.state === 'filed');
  if (key === 'note') return xs.filter((i) => isReading(i.nature) && i.audience !== 'agents');
  if (key === 'pour_moi') return xs.filter((i) => isReading(i.nature) && i.audience === 'agents');
  if (key === 'archiver') return xs.filter((i) => !i.archived_at);
  if (key === 'restaurer') return xs.filter((i) => i.archived_at);
  return xs;
}

/**
 * The batch route of an action of the human's list; null for any other action.
 * @param {string} key
 * @returns {string | null}
 */
export function batchPath(key) {
  /** @type {Record<string, string>} */
  const ACTIONS = { ranger: 'file', deranger: 'unfile', nouveau: 'new' };
  const action = ACTIONS[key];
  return action ? `/api/v3/ui/documents/${action}` : null;
}

/**
 * The request of an action: a single one for filing, unfiling and "new" (in batch); one per
 * document for the rest (`{methode, chemin, corps}`).
 * @param {string} key
 * @returns {ActionRequest[]}
 * @param {Array<DocItem | null | undefined> | null | undefined} targets
 */
export function actionRequests(key, targets) {
  const xs = presentItems(targets);
  const ids = xs.map((i) => integer(i.id)).filter(Boolean);
  if (!ids.length) return [];
  const batch = batchPath(key);
  if (batch) return [{ chemin: batch, corps: { ids } }];
  return xs.filter((i) => integer(i.id) && integer(i.thread_id)).map((i) => {
    const base = `/api/v3/ui/threads/${integer(i.thread_id)}/decks/${integer(i.id)}`;
    if (key === 'note' || key === 'pour_moi') {
      return { chemin: `${base}/audience`, corps: { audience: key === 'note' ? 'agents' : 'human' } };
    }
    if (key === 'archiver') return { chemin: `${base}/archive`, corps: undefined };
    if (key === 'restaurer') return { chemin: `${base}/restore`, corps: undefined };
    return null;
  }).filter((r) => r !== null);
}

/**
 * The banner after an action: "6 rangés", "2 remis nouveaux"…
 * @param {string} key
 * @param {number} n
 * @returns {string}
 */
export function doneItemLabel(key, n) {
  /** @type {Record<string, string>} */
  const m = { ranger: 'dt.done_filed', deranger: 'dt.done_unfiled', nouveau: 'dt.done_new',
    note: 'dt.done_note', pour_moi: 'dt.done_for_me', archiver: 'dt.done_archived', restaurer: 'dt.done_restored' };
  return m[key] ? tn(m[key], n) : '';
}

/**
 * The action that cancels, if it exists: filing is undone by deranger.
 * @param {string} key
 */
export function cancellation(key) { return key === 'ranger' ? 'deranger' : null; }

/**
 * The question before archiving for everyone.
 * @param {number} n
 * @returns {string}
 */
export function archiveQuestion(n) {
  return tn('dt.archive_confirm', n);
}

/** @param {number} n @returns {string} */
export function checkedLabel(n) { return tn('dt.checked', n); }

// -- selection and keyboard
// --------------------------------------------------------------------

/**
 * After filing by keyboard: the line that follows `courant` and remains, else the one that
 * precedes it; null if nothing is left.
 * @template T
 * @param {T[]} ids
 * @param {T} current
 * @param {T[]} departed
 * @returns {T | null}
 */
export function nextAfter(ids, current, departed) {
  /** @type {(id: T) => boolean} */
  const remainder = (id) => !departed.includes(id);
  const i = ids.indexOf(current);
  if (i >= 0 && remainder(current)) return current;
  if (i < 0) return ids.find(remainder) ?? null;
  return ids.slice(i + 1).find(remainder) ?? ids.slice(0, i).reverse().find(remainder) ?? null;
}

/**
 * Shift+click: the ids between `de` and `a` (inclusive) in the displayed order.
 * @template T
 * @param {T[]} ids
 * @param {T} de
 * @param {T} a
 * @returns {T[]}
 */
export function range(ids, de, a) {
  const i = ids.indexOf(de);
  const j = ids.indexOf(a);
  if (i < 0 || j < 0) return j < 0 ? [] : [a];
  const [lo, hi] = i <= j ? [i, j] : [j, i];
  return ids.slice(lo, hi + 1);
}

/**
 * j / k: next or previous line; without a cursor, the first.
 * @template T
 * @param {T[]} ids
 * @param {T} current
 * @param {number} delta
 * @returns {T | null}
 */
export function moveItem(ids, current, delta) {
  if (!ids.length) return null;
  const i = ids.indexOf(current);
  if (i < 0) return delta < 0 ? ids[ids.length - 1] : ids[0];
  return ids[Math.max(0, Math.min(ids.length - 1, i + delta))];
}

/**
 * The key of a shortcut, or null: nothing when typing in a field, nor with Ctrl, Alt or
 * Meta.
 * @param {{ key: string, ctrlKey?: boolean, metaKey?: boolean, altKey?: boolean, target?: unknown }} ev
 */
export function shortcut(ev) {
  if (!ev || ev.ctrlKey || ev.metaKey || ev.altKey) return null;
  // The target of a key event is the element typed into: its fields are read here only.
  const target = /** @type {{ tagName?: string, type?: string, isContentEditable?: boolean } | null | undefined} */ (ev.target);
  const t = target && target.tagName;
  if (t === 'INPUT' && target && target.type !== 'checkbox') return null;
  if (t === 'TEXTAREA' || t === 'SELECT' || (target && target.isContentEditable)) return null;
  return SHORTCUT_KEYS[ev.key] || null;
}

/**
 * The action of each shortcut key.
 * @type {Record<string, string>}
 */
const SHORTCUT_KEYS = { j: 'bas', k: 'haut', x: 'cocher', e: 'ranger', Enter: 'ouvrir', Escape: 'vider' };

/** The distance of a swipe to the left, in pixels. */
export const SWIPE_PX = 80;
/**
 * Swiping on a phone: to the left, decided and flat, files.
 * @param {number} dx
 * @param {number} dy
 */
export function swiped(dx, dy) {
  return dx <= -SWIPE_PX && Math.abs(dy) < Math.abs(dx) / 2;
}

/**
 * What a line shows and what makes it redraw (an in-place update only redoes what changed).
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
 * The sentence of an empty list: according to the chip, and whether filters are set.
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
 * The cursor of the next page, or null if the list is over.
 * @param {{ has_more?: unknown, next_cursor?: unknown } | null | undefined} page
 * @returns {string | null}
 */
export function nextCursor(page) {
  if (!page || !page.has_more || !page.next_cursor) return null;
  return String(page.next_cursor);
}

/**
 * To decide, or more than one block (`blocks`): a review deck; otherwise a document. A server
 * without `blocks`: the nature alone.
 * @param {DocItem | null | undefined} item
 */
function itemKind(item) {
  const natureKind = isReading(item && item.nature) ? 'read' : 'decide';
  return readKind({ nature: natureKind, block_count: item && item.blocks });
}

/**
 * The sign from before: without `toReview`, the old one; `seen` (the item) carries `seen_at`
 * and `news`, hence "lu".
 * @param {unknown} natureKind
 * @param {unknown} toReview
 * @param {unknown} seen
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
 * "12" under the chip; nothing if the server does not count.
 * @param {Record<string, unknown> | null | undefined} accounts
 * @param {string} view
 * @returns {string}
 */
export function viewCount(accounts, view) {
  const n = accounts && accounts[API_VIEWS[view]];
  return Number.isInteger(n) ? String(n) : '';
}

/**
 * A positive whole number, given as a number or as a string of digits; null otherwise.
 * @param {unknown} n
 * @returns {number | null}
 */
function integer(n) {
  const v = typeof n === 'string' && /^\d+$/.test(n) ? Number(n) : n;
  return typeof v === 'number' && Number.isInteger(v) && v > 0 ? v : null;
}

/**
 * A text field as read: its string, or '' when it is not one.
 * @param {unknown} v
 * @returns {string}
 */
function text(v) {
  return typeof v === 'string' ? v : '';
}

/**
 * The items of a list that exist: null entries are left out.
 * @param {Array<DocItem | null | undefined> | null | undefined} list
 * @returns {DocItem[]}
 */
function presentItems(list) {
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
function countOf(v) {
  return typeof v === 'number' && Number.isInteger(v) ? v : null;
}

// -- the row, its dates and its filters, read from the basics

export const NO_AUTHOR = 'Auteur inconnu';
/** Content-type sub-filter options for the Documents view. */
export const CONTENT_TYPES = [
  { cle: '', key: 'docs.ct_all' },
  { cle: 'images', key: 'docs.ct_images' },
  { cle: 'text', key: 'docs.ct_text' },
  { cle: 'files', key: 'docs.ct_files' },
];
/**
 * Returns true if a document list item matches the selected content-type sub-filter.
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
 * The round of a deck sent back for a later round, or null for the first round.
 * @param {DocItem | null | undefined} item
 * @returns {number | null}
 */
export function docRound(item) {
  const r = item && item.round;
  return typeof r === 'number' && Number.isInteger(r) && r > 1 ? r : null;
}
/**
 * Progress of a `to_decide` document: `{ decided, total, pct }` or null when not applicable.
 * @param {DocItem | null | undefined} item
 */
export function docProgress(item) {
  if (!item || isReading(item.nature)) return null;
  const total = countOf(item.total_blocks) ?? countOf(item.blocks) ?? 0;
  if (!(total > 0)) return null;
  let decided = countOf(item.decided_blocks) ?? countOf(item.decided);
  const toReview = countOf(item.to_review);
  if (decided === null && toReview !== null) decided = Math.max(0, total - toReview);
  if (decided === null) return null;
  const clamped = Math.min(total, Math.max(0, decided));
  return { decided: clamped, total, pct: Math.round((clamped / total) * 100) };
}
/**
 * The kinds of content of a document: images, text, files (several at once).
 * @param {DocItem | null | undefined} item
 * @returns {string[]}
 */
export function contentKinds(item) {
  return CONTENT_TYPES.map((c) => c.cle).filter((k) => k && matchesContentType(item, k));
}
/**
 * What the filter bar filters on, for a list of documents.
 * @param {Array<DocItem | null | undefined> | null | undefined} items
 * @returns {FilterDimension[]}
 */
export function documentDims(items) {
  const subjects = new Map(presentItems(items).map((i) => /** @type {[number | null, string]} */ ([integer(i.thread_id), text(i.thread_subject)])));
  // The bar compares the values of a dimension as they come, and the filters saved for the
  // view hold thread ids as numbers: the value stays a number, which the dimension typedef
  // (`string`) does not name, hence the cast through `unknown`.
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
 * The screen already in place: /fils/<thread_id>/doc/t<id>.
 * @param {DocItem | null | undefined} item
 * @returns {string | null}
 */
export function documentPath(item) {
  const thread = integer(item && item.thread_id);
  const id = integer(item && item.id);
  if (!thread || !id) return null;
  return `/threads/${thread}/doc/t${id}`;
}
/**
 * The instant of an ISO date, or null when it is not one.
 * @param {unknown} iso
 * @returns {Date | null}
 */
function parseIso(iso) {
  if (!iso) return null;
  const d = new Date(String(iso).replace(/(\.\d{3})\d+/, '$1'));
  return isNaN(d.getTime()) ? null : d;
}
/**
 * The reference instant: `now` when it is a date, else the current time.
 * @param {unknown} now
 * @returns {Date}
 */
function ref(now) {
  return now instanceof Date && !isNaN(now.getTime()) ? now : new Date();
}
/**
 * "09:04" the same day, otherwise "09/10 18:30", Paris time.
 * @param {unknown} iso
 * @param {Date} [now]
 * @returns {string}
 */
export function whenAt(iso, now = new Date()) {
  const d = parseIso(iso);
  if (!d) return '—';
  return parisDayKey(d) === parisDayKey(ref(now)) ? formatHourMinute(d) : `${formatDayMonth(d)} ${formatHourMinute(d)}`;
}
/**
 * The Paris day of an instant, "2026-10-30"; '' without a date.
 * @param {unknown} iso
 * @returns {string}
 */
export function day(iso) {
  const d = parseIso(iso);
  return d ? parisDayKey(d) : '';
}
/**
 * The divider of a day: "Aujourd’hui", "Hier", otherwise "jeudi 28/10".
 * @param {string | null | undefined} key
 * @param {Date} [now]
 * @returns {string}
 */
export function dayLabel(key, now = new Date()) {
  if (!key) return tp('dt.no_date');
  const r = ref(now);
  if (key === parisDayKey(r)) return tp('docs.periode_jour');
  if (key === parisDayKey(new Date(r.getTime() - 86400e3))) return tp('dt.yesterday');
  const d = new Date(`${key}T12:00:00Z`);
  const t = formatWeekday(d);
  return t.charAt(0).toUpperCase() + t.slice(1);
}
/**
 * Does the activity fall within the period? `jour`: the Paris day; `7j`, `30j`: the last 24
 * h × N. Without a date: only "all".
 * @param {unknown} iso
 * @param {string | null | undefined} period
 * @param {Date} [now]
 * @returns {boolean}
 */
export function inPeriod(iso, period, now = new Date()) {
  if (!period) return true;
  const d = parseIso(iso);
  if (!d) return false;
  const r = ref(now);
  if (period === 'jour') return parisDayKey(d) === parisDayKey(r);
  const n = period === '7j' ? 7 : period === '30j' ? 30 : null;
  return n === null ? true : r.getTime() - d.getTime() <= n * 86400e3;
}
