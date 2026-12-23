// @ts-check
/*
 * Odea v2 — documents-erase-pure.js: hiding, archiving and erasing a document, a file or a message:
 * the routes, the wording of the windows and the refusals. Pure: no DOM, no network.
 */

import { tp } from '../i18n/i18n-pure.js';
import { recordOf } from './documents-names-pure.js';

/**
 * A file deposited in a deck has no carrier message and cannot be deleted (its block is
 * archived); a document or an attachment of the thread can.
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} line
 * @returns {boolean}
 */
export function deletable(line) {
  return !!line && (line.genre === 'texte' || line.message_id !== null && line.message_id !== undefined);
}

/**
 * The button text: "Delete the document" / "Delete the image" / "Delete the file".
 * @param {import('./documents-names-pure.js').DocLine} line
 * @returns {string}
 */
export function deleteLabel(line) { return tp('docs.delete_thing', { quoi: tp(NAMES[String(line.genre)] || 'docs.w_file_le') }); }

/**
 * The confirmation question: the action is irreversible (content and file erased).
 * @param {import('./documents-names-pure.js').DocLine} line
 * @returns {string}
 */
export function deletionQuestion(line) {
  const name = tp(CE[String(line.genre)] || 'docs.w_file_ce');
  return tp('docs.delete_confirm', { nom: name, titre: line.titre });
}

/** @type {Record<string, string>} */
const NAMES = { texte: 'docs.w_doc_le', image: 'docs.w_img_le', pdf: 'docs.w_file_le', zip: 'docs.w_file_le' };

/** @type {Record<string, string>} */
const CE = { texte: 'docs.w_doc_ce', image: 'docs.w_img_ce', pdf: 'docs.w_file_ce', zip: 'docs.w_file_ce' };

/**
 * Does the server carry hiding on this message?
 * @param {unknown} m
 * @returns {boolean}
 */
export function carriesHide(m) { return !!m && typeof m === 'object' && 'hidden' in m; }

/**
 * Does the server carry archiving on this attachment of the list?
 * @param {unknown} p
 * @returns {boolean}
 */
export function carriesAttachmentArchive(p) { return !!p && typeof p === 'object' && 'archived_at' in p; }

/**
 * The body of a real deletion.
 * @param {unknown} kind
 * @param {unknown} cause
 */
export function eraseBody(kind, cause) {
  return { reason: cause };
}

/**
 * The name of who hid: the author by their name if they hid their own, otherwise the
 * readable part of the handle (`emma@odea` → `emma`).
 * @param {unknown} par
 * @param {string | null | undefined} [authorHandle]
 * @param {string | null | undefined} [authorName]
 * @returns {string}
 */
export function hiderName(par, authorHandle, authorName) {
  if (!par) return tp('docs.someone');
  const rec = recordOf(par);
  if (rec) {
    const handle = typeof rec.handle === 'string' ? rec.handle : '';
    if (authorHandle && handle && handle === authorHandle && authorName) return String(authorName);
    if (rec.display_name) return String(rec.display_name);
    if (rec.name) return String(rec.name);
    if (handle) return handle.split('@')[0] || handle;
    return tp('docs.someone');
  }
  const raw = String(par);
  if (authorHandle && raw === authorHandle && authorName) return String(authorName);
  if (/^operateur:/.test(raw)) return tp('docs.operator');
  return raw.split('@')[0] || raw;
}

/**
 * "Message hidden by X · date"; `quand` is already the readable time.
 * @param {unknown} who
 * @param {unknown} whenAt
 * @returns {string}
 */
export function hiddenLabel(who, whenAt) {
  return tp('docs.hidden_by', { qui: who }) + (whenAt ? ` · ${whenAt}` : '');
}

/**
 * The attachments of the list, live and archived.
 * @param {import('./documents-names-pure.js').DocLine[] | null | undefined} items
 */
export function partitionAttachments(items) {
  /** @type {import('./documents-names-pure.js').DocLine[]} */
  const aliveOnes = [];
  /** @type {import('./documents-names-pure.js').DocLine[]} */
  const archivedOnes = [];
  for (const p of items || []) (p && p.archived_at ? archivedOnes : aliveOnes).push(p);
  return { vivantes: aliveOnes, archivees: archivedOnes };
}

/**
 * The filter of the file grid: "Archived · N".
 * @param {number} n
 * @returns {string}
 */
export function archivedOnesLabel(n) { return tp('docs.archived_n', { n }); }

/**
 * An archived attachment of the grid: "Archived by X · date".
 * @param {unknown} par
 * @param {unknown} whenAt
 * @returns {string}
 */
export function archivedAttachmentLabel(par, whenAt) {
  return tp('docs.piece_archived_by', { qui: hiderName(par) }) + (whenAt ? ` · ${whenAt}` : '');
}

/**
 * The visible feedback after archiving: "« name » archived".
 * @param {unknown} name
 * @returns {string}
 */
export function archiveReturn(name) { return tp('docs.piece_archived_ret', { nom: name || tp('docs.file_noun') }); }

/**
 * The reason of an erasure: mandatory, 500 characters at most. Returns the text to send, or
 * null while it is missing.
 */
export const CAUSE_MAX = 500;

/**
 * @param {unknown} text
 * @returns {string | null}
 */
export function erasureCause(text) {
  const t = String(text || '').trim();
  return t && t.length <= CAUSE_MAX ? t : null;
}

/** @type {Record<string, string>} */
const WHAT_TO_ERASE = { message: 'docs.w_msg_ce', piece: 'docs.w_file_ce', document: 'docs.w_doc_ce' };

/**
 * The title and text of the "Erase permanently…" window. `rangeable`: the human can also
 * hide or archive it, and the notice reminds them (an agent's message cannot be hidden from
 * the interface).
 * @param {string} kind
 * @param {unknown} name
 * @param {boolean} fileable
 */
export function eraseText(kind, name, fileable = true) {
  const what = tp(WHAT_TO_ERASE[kind] || 'docs.w_content_ce');
  const filed = !fileable ? '.' : tp(kind === 'message' ? 'docs.erase_hide_instead' : 'docs.erase_archive_instead');
  return {
    titre: tp('docs.erase_title', { quoi: what }),
    avis: (name ? tp('docs.erase_warn_named', { nom: name }) : tp('docs.erase_warn_plain')) + filed,
  };
}
