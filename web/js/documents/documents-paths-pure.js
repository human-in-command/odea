// @ts-check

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
  // view=all includes filed docs, which are omitted without a view param.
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
 * @param {number} n
 * @returns {string}
 */
export function filesLabel(n) {
  return tn('docs.files_shared', n);
}

/**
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
 * @param {import('./documents-names-pure.js').DocLine} line
 * @param {number} remarks
 * @returns {string}
 */
export function lineAccount(line, remarks) {
  const r = tn('docs.remarks', remarks);
  // Read-only docs have no blocks to decide; show remark count only.
  if (lineNature(line) !== 'decide') return r;
  const b = Number(line.blocks) || 0;
  return `${tn('docs.blocks', b)} · ${r}`;
}

/**
 * @param {string} action
 * @returns {string}
 */
export function listPath(action) { return `/api/v3/ui/documents/${action}`; }

/**
 * @param {unknown} tid
 * @param {unknown} id
 * @returns {string}
 */
export function audiencePath(tid, id) { return `/api/v3/ui/threads/${tid}/decks/${id}/audience`; }

/**
 * @param {unknown} tid
 * @param {string} kind
 * @param {unknown} id
 * @returns {string}
 */
export function deletionPath(tid, kind, id) {
  return kind === 'texte' ? `/api/v3/ui/threads/${tid}/documents/${id}` : `/api/v3/ui/threads/${tid}/attachments/${id}`;
}

/**
 * @param {unknown} tid
 * @param {unknown} mid
 * @param {unknown} hide
 * @returns {string}
 */
export function hidePath(tid, mid, hide) {
  return `/api/v3/threads/${tid}/messages/${mid}/${hide ? 'hide' : 'unhide'}`;
}

/**
 * @param {unknown} tid
 * @param {unknown} pid
 * @param {string} action
 * @returns {string}
 */
export function attachmentArchivePath(tid, pid, action) {
  return `/api/v3/ui/threads/${tid}/attachments/${pid}/${action}`;
}

/**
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
