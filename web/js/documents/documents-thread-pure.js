// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';
import { deckStanding, documentSign, isFiledLine, isNew, isNote, lineNature, lineState, listFromDeck, presentLines, readerOf, readKind, recordOf, sign } from './documents-names-pure.js';

/**
 * @typedef {{ byDeck: Map<number, import('./documents-names-pure.js').DocLine>, byDoc: Map<number, import('./documents-names-pure.js').DocLine>,
 *   byTitle: Map<unknown, import('./documents-names-pure.js').DocLine>, complet: boolean }} ThreadIndex
 */

/**
 * @param {import('./documents-names-pure.js').DocLine[] | null | undefined} lines
 * @param {{ recents?: number, total?: number | null }} [opts]
 */
export function documentsCard(lines, { recents: recentOnes = 5, total = null } = {}) {
  const l = lines || [];
  const account = total != null ? total : l.length;
  return {
    count: account,
    montrees: l.slice(0, recentOnes),
    others: Math.max(0, Math.min(account, l.length) - recentOnes),
    tronque: total != null && total > l.length,
  };
}

// `attachments` param ignored (rendered in card footer); kept for legacy callers.
/**
 * @param {Array<import('./documents-names-pure.js').DocLine | null | undefined> | null | undefined} documents
 * @param {unknown} attachments
 * @param {Array<import('./documents-names-pure.js').DocLine | null | undefined> | null | undefined} decks
 * @returns {import('./documents-names-pure.js').DocLine[]}
 */
export function merge(documents, attachments, decks) {
  /** @type {import('./documents-names-pure.js').DocLine[]} */
  const lines = [];
  // Once decks carry nature, GET .../decks is the unified list; older servers send both.
  if (!listFromDeck(decks)) {
    for (const d of presentLines(documents)) {
      /** @type {import('./documents-names-pure.js').DocLine} */
      const line = { genre: 'texte', key: `d${d.id}`, id: d.id, title: d.title,
        author: d.author, created_at: d.created_at,
        archived_at: d.archived_at || null, archived_by: d.archived_by || null,
        pinned_at: d.pinned_at || null, pinned_by: d.pinned_by || null };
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
    const line = { genre: 'travail', key: `t${d.id}`, id: d.id, title: d.title,
      author: d.owner, created_at: d.modified_at || d.created_at, blocks: d.block_count || 0,
      archived_at: d.archived_at || null, archived_by: d.archived_by || null,
      pinned_at: d.pinned_at || null, pinned_by: d.pinned_by || null };
    if (d.nature === 'read' || d.nature === 'decide') line.nature = d.nature;
    if (Number.isInteger(d.to_review)) line.to_review = d.to_review;
    if (typeof d.version_max === 'number' && Number.isInteger(d.version_max) && d.version_max > 1) line.version_max = d.version_max;
    if (d.audience) line.audience = d.audience;
    if (d.human_state) line.human_state = d.human_state;
    if (Number.isInteger(d.remarks)) line.remarks = d.remarks;
    if (Array.isArray(d.preview_attachment_ids)) line.preview_attachment_ids = d.preview_attachment_ids;
    if (typeof d.excerpt === 'string' && d.excerpt) line.excerpt = d.excerpt;
    if (typeof d.has_images === 'boolean') line.has_images = d.has_images;
    if (typeof d.has_text === 'boolean') line.has_text = d.has_text;
    if (typeof d.has_files === 'boolean') line.has_files = d.has_files;
    if (d.state) line.deck_state = d.state;
    if (d.answered) line.answered = true;
    if (d.reader) line.reader = d.reader;
    if (Number.isInteger(d.round)) line.round = d.round;
    lines.push(line);
  }
  const t = (/** @type {import('./documents-names-pure.js').DocLine} */ l) => Date.parse(String(l.created_at)) || 0;
  const docFirst = (/** @type {import('./documents-names-pure.js').DocLine} */ l) => (l.genre === 'texte' ? 0 : 1);
  return lines.sort((a, b) => (t(b) - t(a)) || (Number(b.id) - Number(a.id)) || docFirst(a) - docFirst(b));
}

/**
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
 * @param {import('./documents-names-pure.js').DocLine[] | null | undefined} lines
 * @returns {Map<string, { total: number }>}
 */
export function remarkSummaries(lines) {
  return new Map((lines || []).filter((l) => l && l.key !== undefined && l.key !== null)
    .map((l) => /** @type {[string, { total: number }]} */ ([String(l.key),
      { total: typeof l.remarks === 'number' && Number.isInteger(l.remarks) ? l.remarks : 0 }])));
}

/**
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} m
 * @returns {boolean}
 */
export function isDepositLine(m) {
  const d = m && recordOf(m.event_data);
  return !!m && m.kind === 'system' && m.event === 'document' && !!d && !!d.title
    && !d.deck && !d.deleted && !d.files && !d.archive_action && !d.pin_action;
}

/**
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
 * @param {import('./documents-names-pure.js').DocLine} l
 * @returns {'pending' | 'sent' | 'filed'}
 */
function sectionOf(l) {
  const standing = deckStanding(l);
  if (standing) return standing.section;
  return l.genre === 'travail' && (l.answered || l.deck_state === 'reviewed') ? 'sent' : 'pending';
}

// Answered decks await nothing until redelivered; pinned stay visible even when filed.
/**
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
    if (l.archived_at || isFiledLine(l)) filedOnes.push(l);
    else if (isNote(l)) notes.push(l);
    else (sectionOf(l) === 'sent' ? sent : forYou).push(l);
  }
  pins.sort((a, b) => String(a.pinned_at).localeCompare(String(b.pinned_at)) || (Number(a.id) - Number(b.id)));
  return { epingles: pins, pourToi: forYou, notes, ranges: filedOnes, sent, nouveaux: forYou.filter(isNew).length };
}

/** @type {Record<string, string>} */
const STATE_WORDS = { new: 'docs.state_nouveau', open: 'docs.state_ouvert', modified: 'docs.state_modifie' };

/**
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
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} l
 * @returns {string}
 */
export function filedWord(l) {
  if (l && l.archived_at) return tp('docs.filed_archived_all');
  const standing = deckStanding(l);
  if (standing && standing.section === 'filed') return standing.sign.label;
  const e = lineState(l);
  const c = e && e.comment;
  /** @type {Record<string, string>} */
  const m = { read: 'docs.state_lu', unopened: 'docs.filed_unread', decided: 'docs.sign_tranche', automatic: 'docs.filed_auto' };
  return tp(m[String(c)] || 'docs.state_range');
}

/**
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} l
 * @returns {string | null}
 */
export function dateRange(l) {
  if (l && l.archived_at) return String(l.archived_at);
  const e = lineState(l);
  return (e && e.filed_at) || null;
}

/**
 * @param {number} n
 * @returns {string}
 */
export function newOnesLabel(n) { return n ? tn('docs.new_count', n) : ''; }

/**
 * @param {number} n
 * @returns {string}
 */
export function attachmentsLabel(n) { return tp('docs.card_files', { n }); }

/**
 * @param {unknown[] | null | undefined} titles
 * @returns {string}
 */
export function filingFeedback(titles) {
  const t = titles || [];
  if (t.length === 1) return tp('docs.filed_one_ret', { titre: t[0] });
  return tp('docs.filed_many_ret', { n: t.length });
}

/**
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
 * @param {import('./documents-names-pure.js').DocLine} l
 * @returns {string}
 */
function readerSignature(l) {
  const reader = readerOf(l);
  if (!reader) return '';
  return `:${reader.state}:${reader.remaining}:${reader.unread ? 1 : 0}:${l.answered ? 1 : 0}:${l.deck_state || ''}`;
}

/**
 * @param {import('./documents-names-pure.js').DocLine[] | null | undefined} lines
 * @returns {string}
 */
export function cardSignature(lines) {
  return (lines || []).map((l) => {
    /** @type {{state?: string, comment?: string|null, filed_at?: string|null}} */
    const e = lineState(l) || {};
    return `${l.key}:${l.title}:${l.nature || ''}:${l.audience || ''}:${l.to_review ?? ''}:${e.state || ''}:${e.comment || ''}:`
      + `${e.filed_at || ''}:${l.seen_at ? 1 : 0}:${l.regard || ''}:${l.archived_at || ''}:${l.pinned_at || ''}`
      + readerSignature(l);
  }).join('|');
}

/**
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} doc
 * @returns {'trancher' | 'note' | 'pour_toi'}
 */
export function pageCategory(doc) {
  if (!doc) return 'pour_toi';
  if (doc.nature === 'decide') return 'trancher';
  return isNote(doc) ? 'note' : 'pour_toi';
}

/**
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
    if (l.title && !byTitle.has(l.title)) byTitle.set(l.title, l);
  }
  return { byDeck: byDeck, byDoc: byDoc, byTitle: byTitle, complet: list.length < 200 };
}

/**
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
  if (!l) return index.complet ? { settled: true, label: tp('docs.st_deleted'), classe: 'archive' } : null;
  return documentStatusOf(l);
}

/**
 * @param {import('./documents-names-pure.js').DocLine} l
 */
function documentStatusOf(l) {
  const natureKind = lineNature(l);
  if (l.archived_at) return { settled: true, label: tp('core.palier_archive'), classe: 'archive', nature: natureKind };
  const e = lineState(l);
  const standing = deckStanding(l);
  if (standing && readerOf(l)?.state === 'filed') {
    return { settled: true, label: standing.sign.label, classe: standing.sign.classe, nature: natureKind };
  }
  if (!standing && e && e.state === 'filed' && !l.answered) {
    if (e.comment === 'decided') return { settled: true, label: tp('docs.sign_tranche'), classe: 'tranche', nature: natureKind };
    if (e.comment === 'read') return { settled: true, label: tp('docs.state_lu'), classe: 'lu', nature: natureKind };
    return { settled: true, label: tp('docs.state_range'), classe: 'range', nature: natureKind };
  }
  if (isNote(l)) return { settled: true, label: tp('docs.state_note'), classe: 'note', nature: natureKind };
  // Empty decks (0 blocks) stay discreet until blocks are deposited.
  if (l.genre === 'travail' && !l.blocks) {
    return { settled: true, empty: true, label: tp('docs.st_empty'), classe: 'range', nature: natureKind };
  }
  if (standing) return readerStatus(l, standing, natureKind);
  const signResult = documentSign(natureKind, l.to_review, l, readKind(l));
  if (l.answered || (natureKind === 'decide' && Number(l.blocks) > 0 && signResult.classe === 'tranche')) {
    return { settled: true, label: signResult.label, classe: signResult.classe, nature: natureKind };
  }
  return { settled: false, nature: natureKind };
}

/**
 * @param {import('./documents-names-pure.js').DocLine} l
 * @param {import('./documents-names-pure.js').DeckStanding} standing
 * @param {'read' | 'decide'} natureKind
 */
function readerStatus(l, standing, natureKind) {
  const { label, classe } = standing.sign;
  if (readerOf(l)?.state === 'to_answer') return { settled: false, label, classe, nature: natureKind };
  if (natureKind === 'read' && standing.section === 'pending') return { settled: false, nature: natureKind };
  return { settled: true, label, classe, nature: natureKind };
}

/**
 * @typedef {{ archived_at?: unknown, state?: unknown, comment?: unknown,
 *   to_review?: unknown, blocks?: unknown, audience?: unknown, genre?: unknown, nature?: unknown,
 *   deck_state?: unknown, human_state?: { state?: unknown, comment?: unknown } | null,
 *   reader?: unknown, answered?: unknown }} ThreadDocSignatureInput
 */

/**
 * @param {ThreadDocSignatureInput} l
 * @returns {string}
 */
export function threadDocSignature(l) {
  const e = l.state || (l.human_state && l.human_state.state) || '';
  const c = l.comment || (l.human_state && l.human_state.comment) || '';
  return [l.archived_at ? 1 : 0, e, c, l.to_review ?? '', l.blocks ?? '', l.audience || '',
    l.genre || '', l.nature || '', l.deck_state || ''].join(':') + readerSignature(l);
}
