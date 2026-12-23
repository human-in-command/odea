// @ts-check
/*
 * Odea v2 — documents-paths-pure.js: the routes of the documents of a thread, the labels of the card
 * and its attachments, and the threads a document is attached to. Pure: no DOM, no network.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { WORDS, lineNature, recordOf, wordsOf } from './documents-names-pure.js';

/**
 * @param {unknown} par
 * @param {unknown} whenAt
 * @returns {string}
 */
export function archiveBannerLabel(par, whenAt) {
  return tp('docs.archived_by_on', { par: par || tp('docs.someone'), quand: whenAt || '—' });
}

/**
 * The button that unfolds the rest of the card: "+ N others".
 * @param {number} n
 * @returns {string}
 */
export function othersLabel(n) { return tn('docs.more_n', n); }

/**
 * @param {unknown} tid
 * @param {string | number | null | undefined} after
 * @returns {string}
 */
export function countersPath(tid, after) {
  // `view=all`, filed ones included (without a view, they are omitted).
  const q = new URLSearchParams({ limit: '200', thread_id: String(tid), view: 'all' });
  if (after) q.set('after', String(after));
  return `/api/v3/ui/documents?${q}`;
}

/**
 * @param {unknown} tid
 * @param {string | null | undefined} kind
 * @param {unknown} id
 * @param {string} action
 * @returns {string}
 */
export function archivePath(tid, kind, id, action) {
  const seg = kind === 'travail' ? 'decks' : 'documents';
  return `/api/v3/ui/threads/${tid}/${seg}/${id}/${action}`;
}

/**
 * @param {unknown} tid
 * @param {string | null | undefined} kind
 * @param {unknown} id
 * @param {string} action
 * @returns {string}
 */
export function pinPath(tid, kind, id, action) {
  const seg = kind === 'travail' ? 'decks' : 'documents';
  return `/api/v3/ui/threads/${tid}/${seg}/${id}/${action}`;
}

/**
 * @param {unknown} tid
 * @param {unknown} id
 * @returns {string}
 */
export function detachPath(tid, id) {
  return `/api/v3/ui/threads/${tid}/decks/${id}/detach`;
}

/**
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} doc
 * @returns {boolean}
 */
export function isAttachedDocument(doc) {
  return !!(doc && doc.is_origin === false && Number(doc.origin_thread_id) > 0);
}

/**
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} doc
 * @returns {boolean}
 */
export function isEffectiveReadOnly(doc) {
  if (!doc || !isAttachedDocument(doc)) return false;
  return doc.effective_access_mode === 'read'
    || doc.access_mode === 'read'
    || doc.origin_has_active_gateway === true;
}

/**
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} doc
 * @returns {import('./documents-names-pure.js').DocLine[]}
 */
export function attachedThreadsList(doc) {
  if (!doc || !Array.isArray(doc.attached_threads)) return [];
  return doc.attached_threads.filter((/** @type {import('./documents-names-pure.js').DocLine | null} */ l) => l && !l.is_origin && Number(l.thread_id) > 0);
}

/**
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} doc
 * @returns {number}
 */
export function attachedThreadsCount(doc) {
  if (!doc) return 0;
  const n = Number(doc.attached_count);
  if (Number.isInteger(n) && n > 0) return n;
  return attachedThreadsList(doc).length;
}

/**
 * Compact `+N threads` badge descriptor for multi-thread documents, or null when a document
 * belongs to a single thread.
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} doc
 */
export function attachedThreadsBadge(doc) {
  const count = attachedThreadsCount(doc);
  if (!(count > 0)) return null;
  const list = attachedThreadsList(doc);
  const summary = list.map((l) => {
    const subj = l.thread_subject ? ` ${String(l.thread_subject).trim()}` : '';
    const ro = l.access_mode === 'read' ? ` (${tp('docs.attached_readonly')})` : '';
    return `#${l.thread_id}${subj}${ro}`;
  }).join(', ');
  const label = tn('docs.attached_threads_n', count);
  return {
    label,
    cls: 'shared',
    title: summary ? `${tp('docs.shared_in_label')} ${summary}` : label,
  };
}

/**
 * Origin thread metadata for an attached document (`{ id, subject, href, label, readonly }`),
 * or null when viewed from its origin thread.
 * @param {import('./documents-names-pure.js').DocLine | null | undefined} doc
 */
export function originThreadInfo(doc) {
  if (!doc || !isAttachedDocument(doc)) return null;
  const id = Number(doc.origin_thread_id);
  const subject = typeof doc.origin_thread_subject === 'string' ? doc.origin_thread_subject.trim() : '';
  return {
    id,
    subject,
    href: `/threads/${id}`,
    label: subject ? tp('docs.origin_thread_named', { id, subject }) : tp('docs.origin_thread_short', { id }),
    shortLabel: tp('docs.origin_thread_short', { id }),
    readonly: isEffectiveReadOnly(doc),
  };
}

/**
 * The 409 `document_archived` said plainly; null for another refusal. `m`: the words of what
 * is written (`wordsOf`).
 * @param {unknown} e
 * @param {typeof WORDS.document} m
 * @returns {string | null}
 */
export function archivedDocumentMessage(e, m = WORDS.document) {
  const err = recordOf(e);
  const body = err && recordOf(err.body);
  if (!err || err.status !== 409 || !body || body.error !== 'document_archived') return null;
  return tp('docs.is_archived_restore', { ce: m.Ce });
}

/**
 * The bottom line of the card: the files exchanged in the thread.
 * @param {number} n
 * @returns {string}
 */
export function filesLabel(n) {
  return tn('docs.files_shared', n);
}

/**
 * The phone jump to the card, next to "Participants": "Documents · N" when N await the
 * human, "Documents" alone otherwise, or "Files (N)" in a thread without a document; null if
 * the thread has neither document nor file (no card).
 * @param {unknown} documents
 * @param {unknown} files
 * @param {number} pendingWait
 * @returns {string | null}
 */
export function jumpLabel(documents, files, pendingWait = 0) {
  if (documents) return pendingWait ? tp('docs.jump_docs_n', { n: pendingWait }) : tp('docs.title');
  if (files) return tp('docs.jump_files_n', { n: files });
  return null;
}

/**
 * The count line of a document: "5 blocks · 2 remarks" for a deck, "2 remarks" for a
 * Markdown (a Markdown has no blocks; the mockup counts them the day the model carries
 * them).
 * @param {import('./documents-names-pure.js').DocLine} line
 * @param {number} remarks
 * @returns {string}
 */
export function lineAccount(line, remarks) {
  const r = tn('docs.remarks', remarks);
  // A document to read has no blocks to decide: the count says the remarks.
  if (lineNature(line) !== 'decide') return r;
  const b = Number(line.blocks) || 0;
  return `${tn('docs.blocks', b)} · ${r}`;
}

/**
 * The routes of the human's list, in batch: `file`, `unfile` (Cancel, Put back in my
 * list), `new` (Mark "new" again). Body: `{ids}`.
 * @param {string} action
 * @returns {string}
 */
export function listPath(action) { return `/api/v3/ui/documents/${action}`; }

/**
 * The route that classifies a document: `{audience}`.
 * @param {unknown} tid
 * @param {unknown} id
 * @returns {string}
 */
export function audiencePath(tid, id) { return `/api/v3/ui/threads/${tid}/decks/${id}/audience`; }

/**
 * The interface route that deletes the deposit of a line (the participating human, any
 * deposit of the thread).
 * @param {unknown} tid
 * @param {string} kind
 * @param {unknown} id
 * @returns {string}
 */
export function deletionPath(tid, kind, id) {
  return kind === 'texte' ? `/api/v3/ui/threads/${tid}/documents/${id}` : `/api/v3/ui/threads/${tid}/attachments/${id}`;
}

/**
 * Hide or put back a message (`hide` true: hide).
 * @param {unknown} tid
 * @param {unknown} mid
 * @param {unknown} hide
 * @returns {string}
 */
export function hidePath(tid, mid, hide) {
  return `/api/v3/threads/${tid}/messages/${mid}/${hide ? 'hide' : 'unhide'}`;
}

/**
 * Archive or restore an attachment of the thread (`geste`: archive | restore).
 * @param {unknown} tid
 * @param {unknown} pid
 * @param {string} action
 * @returns {string}
 */
export function attachmentArchivePath(tid, pid, action) {
  return `/api/v3/ui/threads/${tid}/attachments/${pid}/${action}`;
}

/**
 * The real deletion: `genre` message, piece or document.
 * @param {unknown} tid
 * @param {string} kind
 * @param {unknown} id
 * @returns {string}
 */
export function erasePath(tid, kind, id) {
  if (kind === 'document') return `/api/v3/ui/threads/${tid}/documents/${id}/erase`;
  return `/api/v3/ui/threads/${tid}/${kind === 'message' ? 'messages' : 'attachments'}/${id}/erase`;
}

/**
 * The refusal of a deletion said plainly: the 409 `document_attachment` refers to the document
 * (`title`, when known); null for another refusal (the ordinary error box).
 * @param {unknown} e
 * @param {unknown} [title]
 * @returns {string | null}
 */
export function deletionRefusal(e, title) {
  const err = recordOf(e);
  const body = err && recordOf(err.body);
  if (!err || err.status !== 409 || !body || body.error !== 'document_attachment') return null;
  return title
    ? tp('docs.del_belongs_deck_named', { titre: title })
    : tp('docs.del_belongs_deck');
}

/**
 * The refusal of an erasure said plainly; null for another refusal.
 * @param {unknown} e
 * @returns {string | null}
 */
export function eraseRefusal(e) {
  const err = recordOf(e);
  const body = err && recordOf(err.body);
  if (!err || !body) return null;
  if (err.status === 422 && body.error === 'reason_required') {
    return tp('docs.erase_reason_req');
  }
  if (err.status === 409 && body.error === 'system_line') return tp('docs.erase_sys_line');
  return null;
}
