// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';

/**
 * @typedef {Record<string, unknown>} DocLine
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3DeckReaderSummary} DeckReader
 * @typedef {{ label: string, classe: string, aide: string }} DocSign
 * @typedef {{ section: 'pending' | 'sent' | 'filed', sign: DocSign }} DeckStanding
 */

/**
 * @param {unknown} v
 * @returns {DocLine | null}
 */
export function recordOf(v) {
  return v && typeof v === 'object' ? /** @type {DocLine} */ (v) : null;
}

/**
 * @param {unknown} v
 * @returns {string | null}
 */
function strOrNull(v) {
  return v ? String(v) : null;
}

/**
 * @param {unknown[] | null | undefined} list
 * @returns {DocLine[]}
 */
export function presentLines(list) {
  /** @type {DocLine[]} */
  const out = [];
  for (const v of list || []) {
    const l = recordOf(v);
    if (l) out.push(l);
  }
  return out;
}

/**
 * @param {unknown} _v
 * @returns {'document'}
 */
export function readKind(_v) {
  return 'document';
}

export const WORDS = {
  document: {
    get noun() { return tp('docs.kind_document'); }, get Noun() { return tp('docs.w_doc_Nom'); },
    get le() { return tp('docs.w_doc_le'); }, get Le() { return tp('docs.w_doc_Le'); },
    get ce() { return tp('docs.w_doc_ce'); }, get Ce() { return tp('docs.w_doc_Ce'); },
    get du() { return tp('docs.w_doc_du'); }, get au() { return tp('docs.w_doc_au'); },
    get un() { return tp('docs.w_doc_un'); },
  },
};

/**
 * @param {unknown} _x
 */
export function wordsOf(_x) { return WORDS.document; }

/**
 * @param {string | null | undefined} type
 */
export function attachmentKind(type) {
  if (type === 'application/pdf') return 'pdf';
  if (type === 'application/zip') return 'zip';
  if (type === 'application/octet-stream') return 'fichier';
  if (type === 'video/mp4' || type === 'video/webm') return 'video';
  if (/^audio\/(mpeg|wav|mp4|ogg|flac)$/.test(type || '')) return 'audio';
  if (type === 'text/plain') return 'texte';
  return /^image\/(png|jpeg|gif|webp)$/.test(type || '') ? 'image' : null;
}

/**
 * @param {DocLine | null | undefined} line
 * @returns {'read' | 'decide'}
 */
export function lineNature(line) {
  if (line && (line.nature === 'read' || line.nature === 'decide')) return line.nature;
  return line && line.genre === 'travail' ? 'decide' : 'read';
}

/**
 * @param {DocLine | null | undefined} line
 * @returns {DeckReader | null}
 */
export function readerOf(line) {
  return /** @type {DeckReader | null} */ (/** @type {unknown} */ (recordOf(line && line.reader)));
}

/**
 * @param {string} label
 * @param {string} cssClass
 * @param {string} tip
 * @returns {DocSign}
 */
function signOf(label, cssClass, tip) {
  return { label, classe: cssClass, aide: tip };
}

/**
 * @param {string} key
 * @param {string} cssClass
 * @param {string} tip
 */
function said(key, cssClass, tip) {
  return signOf(tp(key), cssClass, tp(tip, { nom: tp('docs.kind_document') }));
}

/**
 * @param {number} left
 */
function saidLeft(left) {
  return signOf(tp('docs.sign_n', { n: left }), 'trancher', tn('docs.sign_n_tip', left, { nom: tp('docs.kind_document') }));
}

/** @type {Record<string, [string, string]>} */
const FILED_WORDS = {
  read: ['docs.state_lu', 'lu'],
  unopened: ['docs.filed_unread', 'range'],
  decided: ['docs.sign_tranche', 'tranche'],
  automatic: ['docs.filed_auto', 'range'],
};

/**
 * @param {string} key
 * @param {string} cssClass
 * @returns {DeckStanding}
 */
function filedStanding(key, cssClass) {
  const label = tp(key);
  return { section: 'filed', sign: signOf(label, cssClass, tp('dt.tip_filed', { nom: tp('docs.kind_document'), libelle: label })) };
}

/**
 * @param {DocLine | null | undefined} line
 * @returns {DeckStanding | null}
 */
export function deckStanding(line) {
  const reader = readerOf(line);
  if (!line || !reader) return null;
  if (line.answered || reader.state === 'answered') {
    return { section: reader.state === 'filed' ? 'filed' : 'sent', sign: said('docs.sign_sent', 'tranche', 'docs.sign_sent_tip') };
  }
  if (reader.state === 'filed') {
    const state = lineState(line);
    return filedStanding(...(FILED_WORDS[String(state && state.comment)] || /** @type {[string, string]} */ (['docs.state_range', 'range'])));
  }
  if (reader.state === 'to_answer') {
    if (!reader.remaining) return { section: 'pending', sign: said('docs.sign_to_send', 'trancher', 'docs.sign_to_send_tip') };
    return { section: 'pending', sign: saidLeft(reader.remaining) };
  }
  if (lineNature(line) === 'decide' && line.deck_state === 'reviewed') return filedStanding('docs.state_range', 'range');
  return { section: 'pending', sign: said('docs.sign_lire', 'lire', 'docs.sign_lire_tip') };
}

/**
 * @param {DocLine | null | undefined} line
 * @returns {boolean}
 */
export function isFiledLine(line) {
  const standing = deckStanding(line);
  if (standing) return standing.section === 'filed';
  const e = lineState(line);
  return !!e && e.state === 'filed';
}

/**
 * @param {string | null | undefined} natureKind
 * @param {unknown} toReview
 * @param {DocLine | null | undefined} seen
 * @param {string | null | undefined} _kind
 * @returns {{ label: string, classe: string, aide: string }}
 */
export function documentSign(natureKind, toReview, seen, _kind) {
  const standing = deckStanding(seen);
  if (standing) return standing.sign;
  if (natureKind !== 'decide' && !seen?.answered) {
    // Opening no longer files; "read" requires explicit filing (or seen_at on older servers).
    const humanState = seen && recordOf(seen.human_state);
    const state = seen && (seen.state || (humanState && humanState.state));
    const seenAndFiled = state ? state === 'filed' : !!(seen && seen.seen_at);
    if (seen && seenAndFiled && !whatsNewLabel(seen.news)) return said('docs.sign_lu', 'lu', 'docs.sign_lu_tip');
    return said('docs.sign_lire', 'lire', 'docs.sign_lire_tip');
  }
  // Answered deck awaits nothing until redelivered; filed decks show sent only if answered.
  const human = seen && recordOf(seen.human_state);
  const filed = !!seen && (seen.state || (human && human.state)) === 'filed';
  const sent = !!seen && (!!seen.answered || (seen.deck_state === 'reviewed' && !filed));
  const counted = typeof toReview === 'number' && Number.isInteger(toReview) && toReview >= 0;
  if (sent) return said('docs.sign_sent', 'tranche', 'docs.sign_sent_tip');
  if (!counted) return said('docs.sign_trancher', 'trancher', 'docs.sign_trancher_tip');
  if (!toReview) return said('docs.sign_to_send', 'trancher', 'docs.sign_to_send_tip');
  return saidLeft(/** @type {number} */ (toReview));
}

const WHATS_NEW = [
  ['added', 'docs.new_added'],
  ['modified', 'docs.new_edited'],
  ['remarks', 'docs.remarks'],
  ['replies', 'docs.new_replies'],
];

// Empty string means no changes; drives the "modified" badge.
/**
 * @param {unknown} n
 * @returns {string}
 */
export function whatsNewLabel(n) {
  if (!n || typeof n !== 'object') return '';
  const shares = [];
  for (const [key, k] of WHATS_NEW) {
    const v = Math.trunc(Number(Reflect.get(n, key)));
    if (!v || v < 0) continue;
    shares.push(tn(k, v));
  }
  return shares.join(', ');
}

/**
 * @param {DocLine | null | undefined} line
 */
function lineSignOf(line) {
  const empty = line && line.genre === 'travail' && line.blocks === 0;
  return documentSign(lineNature(line), empty ? undefined : line && line.to_review, line, readKind(line));
}

/**
 * @param {DocLine} line
 * @returns {string}
 */
export function sign(line) { return lineSignOf(line).label; }

/**
 * @param {DocLine} line
 * @returns {string}
 */
export function lineHelp(line) { return `${line.title} — ${lineSignOf(line).aide}`; }

/**
 * @param {DocLine} line
 * @returns {string}
 */
export function signClass(line) { return lineSignOf(line).classe; }

// Older servers omit nature; genre only exists on card lines.
/**
 * @param {DocLine | null | undefined} x
 * @returns {boolean}
 */
export function isReading(x) {
  if (!x) return false;
  if (x.nature === 'read') return true;
  if (x.nature === 'decide') return false;
  return x.genre === 'texte';
}

/** @returns {string} */
export function finishedLabel() { return tp('docs.done_btn'); }

/** @returns {string} */
export function doneHelp() { return tp('docs.done_tip'); }

// Top-level state wins over thread-human human_state.
/**
 * @param {DocLine | null | undefined} l
 * @returns {{ state: string, comment: string | null, filed_at: string | null } | null}
 */
export function lineState(l) {
  if (!l) return null;
  if (l.state) return { state: String(l.state), comment: strOrNull(l.comment), filed_at: strOrNull(l.filed_at) };
  const e = recordOf(l.human_state);
  if (e && e.state) return { state: String(e.state), comment: strOrNull(e.comment), filed_at: strOrNull(e.filed_at) };
  return null;
}

/**
 * @param {DocLine | null | undefined} x
 * @returns {boolean}
 */
export function isNote(x) { return !!x && x.audience === 'agents' && x.nature !== 'decide'; }

/**
 * @param {DocLine | null | undefined} l
 * @returns {boolean}
 */
export function isNew(l) {
  const reader = readerOf(l);
  if (reader && reader.state !== 'to_answer' && reader.state !== 'to_read') return false;
  const e = lineState(l);
  return e ? e.state === 'new' : !(l && l.seen_at);
}

/**
 * @param {unknown} documentId
 * @param {unknown} deckId
 * @returns {string | null}
 */
export function openingRef(documentId, deckId) {
  const t = Number(deckId);
  if (Number.isInteger(t) && t > 0) return `t${t}`;
  const d = Number(documentId);
  if (Number.isInteger(d) && d > 0) return `d${d}`;
  return null;
}

// Older servers send both lists until decks carry nature.
/**
 * @param {Array<DocLine | null | undefined> | null | undefined} decks
 * @returns {boolean}
 */
export function listFromDeck(decks) {
  return (decks || []).some((d) => d && (d.nature === 'read' || d.nature === 'decide'));
}
