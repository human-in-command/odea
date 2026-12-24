// @ts-check
/*
 * Odea v2 — documents-thread-pure.js: the Documents card of a thread, the system lines that deposit
 * or file a document, and the status of a document in the thread. Pure: no DOM, no network.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { isNew, isNote, lineNature, lineState, listFromDeck, presentLines, recordOf, sign } from './documents-names-pure.js';

/**
 * The index of the thread's lines by deck, by document, and by title.
 * @typedef {{ byDeck: Map<number, import('./documents-names-pure.js').DocLine>, byDoc: Map<number, import('./documents-names-pure.js').DocLine>,
 *   byTitle: Map<unknown, import('./documents-names-pure.js').DocLine>, complet: boolean }} ThreadIndex
 */

/**
 * The Documents card of the rail: the documents of the thread (already sorted by
 * `fusionner`), its `recents` most recent shown and how many remain hidden behind "+ N
 * others". `total` (the whole count returned by the API) wins over the list length when the
 * source is truncated (more than 200 documents: the displayed count is then a minimum,
 * `tronque` says so).
 * @param {import('./documents-names-pure.js').DocLine[] | null | undefined} lines
 * @param {{ recents?: number, total?: number | null }} [opts]
 */
export function documentsCard(lines, { recents: recentOnes = 5, total = null } = {}) {
  const l = lines || [];
  const account = total != null ? total : l.length;
  return {
    compte: account,
    montrees: l.slice(0, recentOnes),
    autres: Math.max(0, Math.min(account, l.length) - recentOnes),
    tronque: total != null && total > l.length,
  };
}

/**
 * The single list of the thread's documents: Markdown and review decks (dated by their last
 * modification), most recent first. At equal date, the greater id; at equal id, the document
 * before the deck. Attachments no longer go in (they have their own line at the bottom of
 * the card); `pieces` is still accepted and ignored, until all former callers have moved
 * over.
 * @param {Array<import('./documents-names-pure.js').DocLine | null | undefined> | null | undefined} documents
 * @param {unknown} attachments
 * @param {Array<import('./documents-names-pure.js').DocLine | null | undefined> | null | undefined} decks
 * @returns {import('./documents-names-pure.js').DocLine[]}
 */
export function merge(documents, attachments, decks) {
  /** @type {import('./documents-names-pure.js').DocLine[]} */
  const lines = [];
  // Once `nature` is there, GET …/travail is the only list. Before the deployment, Markdown
  // and decks stay side by side.
  if (!listFromDeck(decks)) {
    for (const d of presentLines(documents)) {
      /** @type {import('./documents-names-pure.js').DocLine} */
      const line = { genre: 'texte', cle: `d${d.id}`, id: d.id, titre: d.title,
        auteur: d.author, created_at: d.created_at,
        archived_at: d.archived_at || null, archived_by: d.archived_by || null,
        pinned_at: d.pinned_at || null, pinned_by: d.pinned_by || null };
      // The remark count comes from the server.
      if (Number.isInteger(d.remarks)) line.remarks = d.remarks;
      if (typeof d.version === 'number' && Number.isInteger(d.version) && d.version > 1) line.version_max = d.version;
      if (Array.isArray(d.preview_attachment_ids)) line.preview_attachment_ids = d.preview_attachment_ids;
      if (typeof d.excerpt === 'string' && d.excerpt) line.excerpt = d.excerpt;
      if (typeof d.has_images === 'boolean') line.has_images = d.has_images;
      if (typeof d.has_text === 'boolean') line.has_text = d.has_text;
      if (typeof d.has_files === 'boolean') line.has_files = d.has_files;
      lines.push(line);
    }
  }
  for (const d of presentLines(decks)) {
    /** @type {import('./documents-names-pure.js').DocLine} */
    const line = { genre: 'travail', cle: `t${d.id}`, id: d.id, titre: d.title,
      auteur: d.owner, created_at: d.modified_at || d.created_at, blocks: d.block_count || 0,
      archived_at: d.archived_at || null, archived_by: d.archived_by || null,
      pinned_at: d.pinned_at || null, pinned_by: d.pinned_by || null };
    if (d.nature === 'read' || d.nature === 'decide') line.nature = d.nature;
    if (Number.isInteger(d.to_review)) line.to_review = d.to_review;
    if (typeof d.version_max === 'number' && Number.isInteger(d.version_max) && d.version_max > 1) line.version_max = d.version_max;
    // For whom, and where the thread's human stands.
    if (d.audience) line.audience = d.audience;
    if (d.human_state) line.human_state = d.human_state;
    // The remark count comes from the server.
    if (Number.isInteger(d.remarks)) line.remarks = d.remarks;
    if (Array.isArray(d.preview_attachment_ids)) line.preview_attachment_ids = d.preview_attachment_ids;
    if (typeof d.excerpt === 'string' && d.excerpt) line.excerpt = d.excerpt;
    if (typeof d.has_images === 'boolean') line.has_images = d.has_images;
    if (typeof d.has_text === 'boolean') line.has_text = d.has_text;
    if (typeof d.has_files === 'boolean') line.has_files = d.has_files;
    if (d.state) line.deck_state = d.state;
    if (Number.isInteger(d.round)) line.round = d.round;
    lines.push(line);
  }
  const t = (/** @type {import('./documents-names-pure.js').DocLine} */ l) => Date.parse(String(l.created_at)) || 0;
  const docFirst = (/** @type {import('./documents-names-pure.js').DocLine} */ l) => (l.genre === 'texte' ? 0 : 1);
  return lines.sort((a, b) => (t(b) - t(a)) || (Number(b.id) - Number(a.id)) || docFirst(a) - docFirst(b));
}

/**
 * Links a `read` deck to the old number (`documents[].deck_id`), so that `regarde_doc`
 * remarks still count on its line.
 * @param {Array<import('./documents-names-pure.js').DocLine | null | undefined> | null | undefined} lines
 * @param {Array<import('./documents-names-pure.js').DocLine | null | undefined> | null | undefined} documents
 */
export function linkOldOnes(lines, documents) {
  /** @type {Map<unknown, unknown>} */
  const par = new Map();
  for (const d of presentLines(documents)) {
    const t = Number(d.deck_id);
    if (Number.isInteger(t) && t > 0) par.set(t, d.id);
  }
  const all = presentLines(lines);
  if (!par.size) return all;
  return all.map((l) => (l.genre === 'travail' && par.has(l.id) ? { ...l, regard: par.get(l.id) } : l));
}

/**
 * The remark summary of each line, by key: the count is carried by the line (`remarks`,
 * computed in SQL by the server: the rule `bilanRemarques` applied when rereading the
 * thread). Absent (older server): 0.
 * @param {import('./documents-names-pure.js').DocLine[] | null | undefined} lines
 * @returns {Map<string, { total: number }>}
 */
export function remarkSummaries(lines) {
  return new Map((lines || []).filter((l) => l && l.cle !== undefined && l.cle !== null)
    .map((l) => /** @type {[string, { total: number }]} */ ([String(l.cle),
      { total: typeof l.remarks === 'number' && Number.isInteger(l.remarks) ? l.remarks : 0 }])));
}

/**
 * The system line of a Markdown document deposit (neither the opening of a deck, nor a
 * deletion, nor files added to a deck, nor an archiving).
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} m
 * @returns {boolean}
 */
export function isDepositLine(m) {
  const d = m && recordOf(m.event_data);
  return !!m && m.kind === 'system' && m.event === 'document' && !!d && !!d.title
    && !d.deck && !d.deleted && !d.files && !d.archive_action && !d.pin_action;
}

/**
 * The silent line of an archiving or restoring: `event_data.archive_action` is `archive` or
 * `restore`. It is not a deposit, even when it carries a title.
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} m
 * @returns {boolean}
 */
export function isArchiveLine(m) {
  const d = m && recordOf(m.event_data);
  const g = d && d.archive_action;
  return !!m && m.kind === 'system' && m.event === 'document'
    && (g === 'archive' || g === 'restore');
}

/**
 * The silent line of a pinning or unpinning: `event_data.pin_action` is `pin` or
 * `unpin`.
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} m
 * @returns {boolean}
 */
export function isPinLine(m) {
  const d = m && recordOf(m.event_data);
  const g = d && d.pin_action;
  return !!m && m.kind === 'system' && m.event === 'document'
    && (g === 'pin' || g === 'unpin');
}

/**
 * The number of the document this line deposits: the one it carries if present; otherwise
 * the document with the same title deposited at the same instant (same transaction,
 * `db/documents.create`), otherwise the last with the same title deposited before the line;
 * null if nothing matches (deleted document).
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} m
 * @param {import('./documents-names-pure.js').DocLine[] | null | undefined} docList
 * @returns {unknown}
 */
export function depositDocument(m, docList) {
  const d = m && recordOf(m.event_data);
  if (!m || !d || !isDepositLine(m)) return null;
  if (d.document_id) return d.document_id;
  const sameOnes = (docList || []).filter((x) => x.title === d.title);
  const same = sameOnes.find((x) => x.created_at === m.created_at);
  if (same) return same.id;
  const before = sameOnes.filter((x) => String(x.created_at) <= String(m.created_at))
    .sort((a, b) => (String(a.created_at) < String(b.created_at) ? 1 : -1));
  return before.length ? before[0].id : null;
}

/**
 * The sign of a system line that opens a document. `nature` wins; a deck or added files are
 * to decide; a Markdown deposit is to read.
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} m
 * @returns {string}
 */
export function threadLineSign(m) {
  const d = m && recordOf(m.event_data);
  if (d && (d.nature === 'lire' || d.nature === 'read')) return tp('msg.to_read');
  if (d && (d.nature === 'trancher' || d.nature === 'decide' || d.deck || d.files)) return tp('msg.to_decide');
  return tp('msg.to_read');
}

/**
 * The card lines in four groups: `epingles` (live and pinned at the top of the thread,
 * sorted by pin date, never swept by "File all" even once read or filed), `pourToi` (for the
 * human, neither filed nor pinned: to read and to decide), `notes` (between agents, neither
 * filed nor pinned), `ranges` (filed by them or automatically, and those archived for
 * everyone); `nouveaux`: the never opened of `pourToi`. A deck whose answer left waits for
 * nothing from the human: it is in none of the groups until the author delivers again, and
 * stays listed in all the thread's documents.
 * @param {import('./documents-names-pure.js').DocLine[] | null | undefined} lines
 */
export function classifyCard(lines) {
  /** @type {import('./documents-names-pure.js').DocLine[]} */
  const pins = [];
  /** @type {import('./documents-names-pure.js').DocLine[]} */
  const forYou = [];
  /** @type {import('./documents-names-pure.js').DocLine[]} */
  const sent = [];
  /** @type {import('./documents-names-pure.js').DocLine[]} */
  const notes = [];
  /** @type {import('./documents-names-pure.js').DocLine[]} */
  const filedOnes = [];
  for (const l of lines || []) {
    if (!l) continue;
    if (!l.archived_at && l.pinned_at) { pins.push(l); continue; }
    const e = lineState(l);
    if (l.archived_at || (e && e.state === 'filed')) filedOnes.push(l);
    else if (isNote(l)) notes.push(l);
    else (l.genre === 'travail' && l.deck_state === 'reviewed' ? sent : forYou).push(l);
  }
  pins.sort((a, b) => String(a.pinned_at).localeCompare(String(b.pinned_at)) || (Number(a.id) - Number(b.id)));
  return { epingles: pins, pourToi: forYou, notes, ranges: filedOnes, sent, nouveaux: forYou.filter(isNew).length };
}

/** @type {Record<string, string>} */
const STATE_WORDS = { new: 'docs.state_nouveau', open: 'docs.state_ouvert', modified: 'docs.state_modifie' };

/**
 * The state word of a "For you" line, at the start of its count line: "new", "opened",
 * "modified"; nothing for one to decide (its sign says so) nor without a known state.
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} l
 * @returns {string}
 */
export function stateWord(l) {
  if (lineNature(l) === 'decide') return '';
  const e = lineState(l);
  if (!e) return '';
  return STATE_WORDS[e.state] ? tp(STATE_WORDS[e.state]) : '';
}

/**
 * How a line left the list: "archived for everyone", "read", "filed unopened", "decided",
 * "filed automatically", "filed".
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} l
 * @returns {string}
 */
export function filedWord(l) {
  if (l && l.archived_at) return tp('docs.filed_archived_all');
  const e = lineState(l);
  const c = e && e.comment;
  /** @type {Record<string, string>} */
  const m = { read: 'docs.state_lu', unopened: 'docs.filed_unread', decided: 'docs.sign_tranche', automatic: 'docs.filed_auto' };
  return tp(m[String(c)] || 'docs.state_range');
}

/**
 * The date of a filed one: the archive, or the filing (automatically: none).
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} l
 * @returns {string | null}
 */
export function dateRange(l) {
  if (l && l.archived_at) return String(l.archived_at);
  const e = lineState(l);
  return (e && e.filed_at) || null;
}

/**
 * "2 new"; empty at 0.
 * @param {number} n
 * @returns {string}
 */
export function newOnesLabel(n) { return n ? tn('docs.new_count', n) : ''; }

/**
 * The line under the card: the images and files exchanged in the thread, which open the grid
 * of the layer. No longer at the bottom of the card.
 * @param {number} n
 * @returns {string}
 */
export function attachmentsLabel(n) { return tp('docs.card_files', { n }); }

/**
 * The feedback of a filing, with "Cancel" beside it: "« title » filed", "3 documents filed".
 * @param {unknown[] | null | undefined} titles
 * @returns {string}
 */
export function filingFeedback(titles) {
  const t = titles || [];
  if (t.length === 1) return tp('docs.filed_one_ret', { titre: t[0] });
  return tp('docs.filed_many_ret', { n: t.length });
}

/**
 * The tooltip of the ✓ of a line: what the author will know.
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} l
 * @returns {string}
 */
export function fileAwayHelp(l) {
  const opened = !isNew(l);
  if (lineNature(l) === 'decide') {
    return tp(opened ? 'docs.file_tip_decide_open' : 'docs.file_tip_decide_unread');
  }
  return opened ? tp('docs.file_tip_read')
    : tp('docs.file_tip_unread');
}

/**
 * The fingerprint of the card: the state of each line in addition to `signature`.
 * @param {import('./documents-names-pure.js').DocLine[] | null | undefined} lines
 * @returns {string}
 */
export function cardSignature(lines) {
  return (lines || []).map((l) => {
    /** @type {{state?: string, comment?: string|null, filed_at?: string|null}} */
    const e = lineState(l) || {};
    return `${l.cle}:${l.titre}:${l.nature || ''}:${l.audience || ''}:${l.to_review ?? ''}:${e.state || ''}:${e.comment || ''}:`
      + `${e.filed_at || ''}:${l.seen_at ? 1 : 0}:${l.regard || ''}:${l.archived_at || ''}:${l.pinned_at || ''}`;
  }).join('|');
}

/**
 * What is expected of the human on the page: `trancher`, `note` or `pour_toi`.
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} doc
 * @returns {'trancher' | 'note' | 'pour_toi'}
 */
export function pageCategory(doc) {
  if (!doc) return 'pour_toi';
  if (doc.nature === 'decide') return 'trancher';
  return isNote(doc) ? 'note' : 'pour_toi';
}

/**
 * The banner of a filed document, at the top of its page; "Put back in my list" is the
 * button beside it. `quand` is already the readable time (when).
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} e
 * @param {unknown} whenAt
 * @returns {string}
 */
export function filedBannerLabel(e, whenAt) {
  const c = e && e.comment;
  /** @type {Record<string, string>} */
  const labels = { read: tp('docs.banner_read'), unopened: tp('docs.banner_unread'),
    decided: tp('docs.banner_decided'), automatic: tp('docs.banner_auto') };
  const t = labels[String(c)] || tp('docs.banner_filed');
  return whenAt && c !== 'automatic' ? `${t} · ${whenAt}` : t;
}

/**
 * "Next ›": the next one of "For me" after document `cle` (`${thread_id}:${id}`). `avant`:
 * the list known before the action, to keep order once the document is out; `apres`: the
 * fresh list. The first of `apres` that followed it in `avant`, otherwise the first other;
 * null if the list is empty.
 * @template {{ thread_id?: unknown, id?: unknown }} T
 * @param {T[] | null | undefined} before
 * @param {T[] | null | undefined} after
 * @param {string} key
 * @returns {T | null}
 */
export function nextInList(before, after, key) {
  /** @type {(x: T) => string} */
  const k = (x) => `${x.thread_id}:${x.id}`;
  const remainingOnes = (after || []).filter((x) => x && k(x) !== key);
  if (!remainingOnes.length) return null;
  const a = before || [];
  const i = a.findIndex((x) => x && k(x) === key);
  if (i >= 0) {
    for (const x of a.slice(i + 1)) {
      const y = remainingOnes.find((r) => k(r) === k(x));
      if (y) return y;
    }
  }
  return remainingOnes[0];
}

/**
 * Indexes the current documents/decks of a thread (the list `lignes` produced by
 * `documents.js`) so that the thread pills know whether a document is still to be handled or
 * already decided / filed / archived.
 * @param {import('./documents-names-pure.js').DocLine[] | null | undefined} lines
 * @returns {ThreadIndex}
 */
export function indexThreadDocuments(lines) {
  /** @type {Map<number, import('./documents-names-pure.js').DocLine>} */
  const byDeck = new Map();
  /** @type {Map<number, import('./documents-names-pure.js').DocLine>} */
  const byDoc = new Map();
  /** @type {Map<unknown, import('./documents-names-pure.js').DocLine>} */
  const byTitle = new Map();
  const list = lines || [];
  for (const l of list) {
    if (!l) continue;
    if (l.genre === 'travail') {
      byDeck.set(Number(l.id), l);
      if (l.regard != null) byDoc.set(Number(l.regard), l);
    } else {
      byDoc.set(Number(l.id), l);
    }
    if (l.titre && !byTitle.has(l.titre)) byTitle.set(l.titre, l);
  }
  return { byDeck: byDeck, byDoc: byDoc, byTitle: byTitle, complet: list.length < 200 };
}

/**
 * Current status of the document targeted by a `document` system line of the thread, from
 * the index produced by `indexThreadDocuments`. Returns `{ regle: false }` if the document
 * still awaits the human, `{ regle: true, libelle, classe }` if it is already decided /
 * filed / read / archived / agent note (or deleted), or `null` if the index is not loaded
 * yet. Pure.
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} m
 * @param {ThreadIndex | null | undefined} index
 */
export function threadLineDocumentStatus(m, index) {
  if (!index || !m || m.event !== 'document') return null;
  const d = recordOf(m.event_data) || /** @type {import('./documents-names-pure.js').DocLine} */ ({});
  let l = null;
  if (d.document_id != null) {
    const id = Number(d.document_id);
    l = (d.deck || d.files)
      ? (index.byDeck.get(id) || index.byDoc.get(id))
      : (index.byDoc.get(id) || index.byDeck.get(id));
  }
  if (!l && d.title) l = index.byTitle.get(d.title) || null;
  if (!l) return index.complet ? { regle: true, libelle: tp('docs.st_deleted'), classe: 'archive' } : null;
  return documentStatusOf(l);
}

/**
 * The status of a listed document: what `threadLineDocumentStatus` says of its line.
 * @param {import('./documents-names-pure.js').DocLine} l
 */
function documentStatusOf(l) {
  const natureKind = lineNature(l);
  if (l.archived_at) return { regle: true, libelle: tp('core.palier_archive'), classe: 'archive', nature: natureKind };
  const e = lineState(l);
  if (e && e.state === 'filed') {
    if (e.comment === 'decided') return { regle: true, libelle: tp('docs.sign_tranche'), classe: 'tranche', nature: natureKind };
    if (e.comment === 'read') return { regle: true, libelle: tp('docs.state_lu'), classe: 'lu', nature: natureKind };
    return { regle: true, libelle: tp('docs.state_range'), classe: 'range', nature: natureKind };
  }
  if (isNote(l)) return { regle: true, libelle: tp('docs.state_note'), classe: 'note', nature: natureKind };
  // A deck opened and still empty (0 blocks) does not yet await action from the human: it
  // stays a discreet pill as long as nothing is deposited.
  if (l.genre === 'travail' && !l.blocks) {
    return { regle: true, vide: true, libelle: tp('docs.st_empty'), classe: 'range', nature: natureKind };
  }
  const sent = l.deck_state === 'reviewed';
  if (natureKind === 'decide' && Number(l.blocks) > 0 && (sent || l.to_review === 0)) {
    return { regle: true, libelle: tp(sent ? 'docs.sign_sent' : 'docs.sign_tranche'), classe: 'tranche', nature: natureKind };
  }
  return { regle: false, nature: natureKind };
}

/**
 * The fields of a thread-document line that its pill signature reads: the ones
 * `documentStatusOf` reads, through the state of the line and its nature.
 * @typedef {{ archived_at?: unknown, state?: unknown, comment?: unknown,
 *   to_review?: unknown, blocks?: unknown, audience?: unknown, genre?: unknown, nature?: unknown,
 *   deck_state?: unknown, human_state?: { state?: unknown, comment?: unknown } | null }} ThreadDocSignatureInput
 */

/**
 * The part of a thread-document line's signature that its status depends on, without its key
 * (the caller adds the key). When it changes, the line's pill is read again. Every field
 * `documentStatusOf` reads is in it (the test checks it), so a sent deck that stays unfiled
 * redraws its card.
 * @param {ThreadDocSignatureInput} l
 * @returns {string}
 */
export function threadDocSignature(l) {
  const e = l.state || (l.human_state && l.human_state.state) || '';
  const c = l.comment || (l.human_state && l.human_state.comment) || '';
  return [l.archived_at ? 1 : 0, e, c, l.to_review ?? '', l.blocks ?? '', l.audience || '',
    l.genre || '', l.nature || '', l.deck_state || ''].join(':');
}
