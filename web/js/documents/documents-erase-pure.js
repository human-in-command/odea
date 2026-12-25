// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { recordOf } from './documents-names-pure.js';

// Deck files have no carrier message and archive via their block instead of deleting.
/**
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} line
 * @returns {boolean}
 */
export function deletable(line) {
  return !!line && (line.genre === 'texte' || line.message_id !== null && line.message_id !== undefined);
}

/**
 * @param {import('./documents-names-pure.js').DocLine} line
 * @returns {string}
 */
export function deleteLabel(line) { return tp('docs.delete_thing', { quoi: tp(NAMES[String(line.genre)] || 'docs.w_file_le') }); }

/**
 * @param {import('./documents-names-pure.js').DocLine} line
 * @returns {string}
 */
export function deletionQuestion(line) {
  const name = tp(CE[String(line.genre)] || 'docs.w_file_ce');
  return tp('docs.delete_confirm', { nom: name, titre: line.title });
}

/** @type {Record<string, string>} */
const NAMES = { texte: 'docs.w_doc_le', image: 'docs.w_img_le', pdf: 'docs.w_file_le', zip: 'docs.w_file_le' };

/** @type {Record<string, string>} */
const CE = { texte: 'docs.w_doc_ce', image: 'docs.w_img_ce', pdf: 'docs.w_file_ce', zip: 'docs.w_file_ce' };

/**
 * @param {unknown} m
 * @returns {boolean}
 */
export function carriesHide(m) { return !!m && typeof m === 'object' && 'hidden' in m; }

/**
 * @param {unknown} p
 * @returns {boolean}
 */
export function carriesAttachmentArchive(p) { return !!p && typeof p === 'object' && 'archived_at' in p; }

/**
 * @param {unknown} kind
 * @param {unknown} cause
 */
export function eraseBody(kind, cause) {
  return { reason: cause };
}

/**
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
 * @param {unknown} who
 * @param {unknown} whenAt
 * @returns {string}
 */
export function hiddenLabel(who, whenAt) {
  return tp('docs.hidden_by', { qui: who }) + (whenAt ? ` · ${whenAt}` : '');
}

/**
 * @template {{ archived_at?: unknown }} T
 * @param {T[] | null | undefined} items
 */
export function partitionAttachments(items) {
  /** @type {T[]} */
  const aliveOnes = [];
  /** @type {T[]} */
  const archivedOnes = [];
  for (const p of items || []) (p && p.archived_at ? archivedOnes : aliveOnes).push(p);
  return { vivantes: aliveOnes, archivees: archivedOnes };
}

/**
 * @param {number} n
 * @returns {string}
 */
export function archivedOnesLabel(n) { return tp('docs.archived_n', { n }); }

/**
 * @param {unknown} par
 * @param {unknown} whenAt
 * @returns {string}
 */
export function archivedAttachmentLabel(par, whenAt) {
  return tp('docs.piece_archived_by', { qui: hiderName(par) }) + (whenAt ? ` · ${whenAt}` : '');
}

/**
 * @param {unknown} name
 * @returns {string}
 */
export function archiveReturn(name) { return tp('docs.piece_archived_ret', { nom: name || tp('docs.file_noun') }); }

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

// Agent messages cannot be hidden from the UI; remind human when hide/archive is available.
/**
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
