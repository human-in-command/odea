// @ts-check
/*
 * Odea v2 — documents-names-pure.js: the names of a document and of a review deck (`readKind`,
 * `WORDS`), the sign of a line and its state in the viewer's list. Pure: no DOM, no network.
 */

import { tn, tp } from '../i18n/i18n-pure.js';

/**
 * A line of the thread's card or of a list, or a document or deck of the API: read field by
 * field, the rules below narrow each field they use.
 * @typedef {Record<string, unknown>} DocLine
 */

/**
 * The value read as a record of fields, or null: an API object is read field by field.
 * @param {unknown} v
 * @returns {DocLine | null}
 */
export function recordOf(v) {
  return v && typeof v === 'object' ? /** @type {DocLine} */ (v) : null;
}

/**
 * A text field kept as text, or null when it is empty.
 * @param {unknown} v
 * @returns {string | null}
 */
function strOrNull(v) {
  return v ? String(v) : null;
}

/**
 * The entries of a list that are objects: null entries, and values that are not objects, are left out.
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
 * `assemblage` or `document`: to decide, or more than one block, it is a deck; a Markdown,
 * or a `lire` of at most one block (a deposit), a document. `x`: a card line, an item of the
 * Documents view (without a block count: its nature alone) or a document of the API.
 * @param {unknown} v
 * @returns {'document' | 'assemblage'}
 */
export function readKind(v) {
  const x = recordOf(v);
  if (!x || x.genre === 'texte') return 'document';
  if (x.nature === 'decide' || (x.genre === 'travail' && x.nature !== 'read')) return 'assemblage';
  const n = typeof x.block_count === 'number' && Number.isInteger(x.block_count) ? x.block_count
    : typeof x.blocks === 'number' && Number.isInteger(x.blocks) ? x.blocks : 0;
  return n > 1 ? 'assemblage' : 'document';
}

/**
 * The two names and their articles; both masculine in French, so agreements ("archivé",
 * "tranché", "lu") do not change.
 */
export const WORDS = {
  document: {
    get nom() { return tp('docs.kind_document'); }, get Nom() { return tp('docs.w_doc_Nom'); },
    get le() { return tp('docs.w_doc_le'); }, get Le() { return tp('docs.w_doc_Le'); },
    get ce() { return tp('docs.w_doc_ce'); }, get Ce() { return tp('docs.w_doc_Ce'); },
    get du() { return tp('docs.w_doc_du'); }, get au() { return tp('docs.w_doc_au'); },
    get un() { return tp('docs.w_doc_un'); },
  },
  assemblage: {
    get nom() { return tp('docs.kind_assemblage'); }, get Nom() { return tp('docs.w_deck_Nom'); },
    get le() { return tp('docs.w_deck_le'); }, get Le() { return tp('docs.w_deck_Le'); },
    get ce() { return tp('docs.w_deck_ce'); }, get Ce() { return tp('docs.w_deck_Ce'); },
    get du() { return tp('docs.w_deck_du'); }, get au() { return tp('docs.w_deck_au'); },
    get un() { return tp('docs.w_deck_un'); },
  },
};

/**
 * The words of `x` (see `readKind`).
 * @param {unknown} x
 */
export function wordsOf(x) { return WORDS[readKind(x)]; }

/**
 * 'image', 'pdf', 'zip', 'video', 'audio' or 'texte', 'fichier' (generic) from the type of
 * an attachment; null if unknown.
 * @param {string | null | undefined} type
 */
export function attachmentKind(type) {
  if (type === 'application/pdf') return 'pdf';
  if (type === 'application/zip') return 'zip';
  if (type === 'application/octet-stream') return 'fichier';
  // Video, played in the thread.
  if (type === 'video/mp4' || type === 'video/webm') return 'video';
  // Audio and text, likewise.
  if (/^audio\/(mpeg|wav|mp4|ogg|flac)$/.test(type || '')) return 'audio';
  if (type === 'text/plain') return 'texte';
  return /^image\/(png|jpeg|gif|webp)$/.test(type || '') ? 'image' : null;
}

/**
 * `read` or `decide`. `nature` wins; without it, a deck is to decide and everything else
 * (a Markdown) is to read.
 * @param {DocLine | null | undefined} line
 * @returns {'read' | 'decide'}
 */
export function lineNature(line) {
  if (line && (line.nature === 'read' || line.nature === 'decide')) return line.nature;
  return line && line.genre === 'travail' ? 'decide' : 'read';
}

/**
 * The sign of a document says what remains: to decide, "to decide · N" if N blocks remain to
 * see (`to_review`), "decided" at 0, "to decide" without the count (older server), "sent" once the answer left
 * (`deck_state` reviewed, line not filed); to read,
 * "read" once opened with nothing new since (`seen` carries `seen_at` and `news` of GET
 * /api/v3/ui/documents), "to read" otherwise. `aide` ends the line tooltip. The thread card,
 * the Documents view and the document screen all go through here. `genre` names what is read
 * in the tooltip; failing that, "to decide" is a deck.
 * @param {string | null | undefined} natureKind
 * @param {unknown} toReview
 * @param {DocLine | null | undefined} seen
 * @param {string | null | undefined} kind
 * @returns {{ libelle: string, classe: string, aide: string }}
 */
export function documentSign(natureKind, toReview, seen, kind) {
  const name = (kind === 'document' || kind === 'assemblage') ? kind : natureKind === 'decide' ? 'assemblage' : 'document';
  const said = tp(`docs.kind_${name}`);
  if (natureKind !== 'decide') {
    // Opening no longer files; "read" once the human has filed it (`state` of GET
    // /api/v3/ui/documents, `human_state` of a read document). An older server, without a
    // state: the visit, as before.
    const humanState = seen && recordOf(seen.human_state);
    const state = seen && (seen.state || (humanState && humanState.state));
    const seenAndFiled = state ? state === 'filed' : !!(seen && seen.seen_at);
    if (seen && seenAndFiled && !whatsNewLabel(seen.news)) {
      return { libelle: tp('docs.sign_lu'), classe: 'lu', aide: tp('docs.sign_lu_tip', { nom: said }) };
    }
    return { libelle: tp('docs.sign_lire'), classe: 'lire', aide: tp('docs.sign_lire_tip', { nom: said }) };
  }
  // The answer left: nothing is awaited from the human until the author delivers again. Filing
  // without answering marks the deck reviewed too, so a filed line makes no such claim.
  const human = seen && recordOf(seen.human_state);
  const filed = !!seen && (seen.state || (human && human.state)) === 'filed';
  const sent = !!seen && seen.deck_state === 'reviewed' && !filed;
  const counted = typeof toReview === 'number' && Number.isInteger(toReview) && toReview >= 0;
  if (!sent && !counted) {
    return { libelle: tp('docs.sign_trancher'), classe: 'trancher', aide: tp('docs.sign_trancher_tip', { nom: said }) };
  }
  if (sent || !toReview) {
    const [word, tip] = sent ? ['docs.sign_sent', 'docs.sign_sent_tip'] : ['docs.sign_tranche', 'docs.sign_tranche_tip'];
    return { libelle: tp(word), classe: 'tranche', aide: tp(tip, { nom: said }) };
  }
  const left = /** @type {number} */ (toReview);
  return { libelle: tp('docs.sign_n', { n: left }), classe: 'trancher',
    aide: tn('docs.sign_n_tip', left, { nom: said }) };
}

/**
 * What changed since the visit. Zeros are omitted, plurals are right, the order is fixed.
 * Empty string if nothing, or if `n` is missing: the "modified" sign is this non-empty
 * string.
 */
const WHATS_NEW = [
  ['added', 'docs.new_added'],
  ['modified', 'docs.new_edited'],
  ['remarks', 'docs.remarks'],
  ['replies', 'docs.new_replies'],
];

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
 * The label of the sign of a card line.
 * @param {DocLine} line
 * @returns {string}
 */
export function sign(line) { return lineSignOf(line).libelle; }

/**
 * The tooltip of a line: "title — decided document, nothing left to see".
 * @param {DocLine} line
 * @returns {string}
 */
export function lineHelp(line) { return `${line.titre} — ${lineSignOf(line).aide}`; }

/**
 * The badge class: `trancher`, `tranche` or `lire`.
 * @param {DocLine} line
 * @returns {string}
 */
export function signClass(line) { return lineSignOf(line).classe; }

/**
 * A document that is read, without status buttons or counters. An API document without
 * `nature` (older server) is not a reading: the `genre` field only exists on a card line.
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

/**
 * The state of the line in the viewing human's list: `state` (`new`, `open`, `modified`,
 * `filed`), `comment` (filed: `read`, `unopened`, `decided`, `automatic`), `filed_at`. Their
 * own list (`state` of GET /api/v3/ui/documents) wins over `human_state` (the thread's human,
 * which agents read); null if neither is known.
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
 * A note between agents; a deck to decide is never one.
 * @param {DocLine | null | undefined} x
 * @returns {boolean}
 */
export function isNote(x) { return !!x && x.audience === 'agents' && x.nature !== 'decide'; }

/**
 * Never opened by the human (without a known state: never visited).
 * @param {DocLine | null | undefined} l
 * @returns {boolean}
 */
export function isNew(l) {
  const e = lineState(l);
  return e ? e.state === 'new' : !(l && l.seen_at);
}

/**
 * Where an old number opens. `deck_id` (GET documents/{d}, or the response of a deposit)
 * leads to the block screen; without it, Markdown reading.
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

/**
 * The server has already merged the documents when at least one deck carries `nature`
 * (`read` or `decide`). While the field is absent, the double list (Markdown + decks)
 * stays.
 * @param {Array<DocLine | null | undefined> | null | undefined} decks
 * @returns {boolean}
 */
export function listFromDeck(decks) {
  return (decks || []).some((d) => d && (d.nature === 'read' || d.nature === 'decide'));
}
