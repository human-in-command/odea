
import { errorWhy } from '../core/core-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { WORDS, lineNature, recordOf, wordsOf } from './documents-names-pure.ts';

export function archiveBannerLabel(par: unknown, whenAt: unknown): string {
  return tp('docs.archived_by_on', { par: par || tp('docs.someone'), quand: whenAt || '—' });
}

export function othersLabel(n: number): string { return tn('docs.more_n', n); }

export function countersPath(tid: unknown, after: string | number | null | undefined): string {
  // view=all includes filed docs, which are omitted without a view param.
  const q = new URLSearchParams({ limit: '200', thread_id: String(tid), view: 'all' });
  if (after) q.set('after', String(after));
  return `/api/v3/ui/documents?${q}`;
}

export function archivePath(tid: unknown, kind: string | null | undefined, id: unknown, action: string): string {
  const seg = kind === 'travail' ? 'decks' : 'documents';
  return `/api/v3/ui/threads/${tid}/${seg}/${id}/${action}`;
}

export function pinPath(tid: unknown, kind: string | null | undefined, id: unknown, action: string): string {
  const seg = kind === 'travail' ? 'decks' : 'documents';
  return `/api/v3/ui/threads/${tid}/${seg}/${id}/${action}`;
}

export function detachPath(tid: unknown, id: unknown): string {
  return `/api/v3/ui/threads/${tid}/decks/${id}/detach`;
}

export function isAttachedDocument(doc: import('./documents-names-pure.ts').DocLine | null | undefined): boolean {
  return !!(doc && doc.is_origin === false && Number(doc.origin_thread_id) > 0);
}

export function isEffectiveReadOnly(doc: import('./documents-names-pure.ts').DocLine | null | undefined): boolean {
  if (!doc || !isAttachedDocument(doc)) return false;
  return doc.effective_access_mode === 'read'
    || doc.access_mode === 'read'
    || doc.origin_has_active_gateway === true;
}

export function attachedThreadsList(doc: import('./documents-names-pure.ts').DocLine | null | undefined): import('./documents-names-pure.ts').DocLine[] {
  if (!doc || !Array.isArray(doc.attached_threads)) return [];
  return doc.attached_threads.filter((l: import('./documents-names-pure.ts').DocLine | null) => l && !l.is_origin && Number(l.thread_id) > 0);
}

export function attachedThreadsCount(doc: import('./documents-names-pure.ts').DocLine | null | undefined): number {
  if (!doc) return 0;
  const n = Number(doc.attached_count);
  if (Number.isInteger(n) && n > 0) return n;
  return attachedThreadsList(doc).length;
}

export function attachedThreadsBadge(doc: import('./documents-names-pure.ts').DocLine | null | undefined) {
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

export function originThreadInfo(doc: import('./documents-names-pure.ts').DocLine | null | undefined) {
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

export function archivedDocumentMessage(e: unknown, m: typeof WORDS.document = WORDS.document): string | null {
  const err = recordOf(e);
  const body = err && recordOf(err.body);
  if (!err || err.status !== 409 || !body || body.error !== 'document_archived') return null;
  return tp('docs.is_archived_restore', { ce: m.Ce });
}

export function filesLabel(n: number): string {
  return tn('docs.files_shared', n);
}

export function jumpLabel(documents: unknown, files: unknown, pendingWait: number = 0): string | null {
  if (documents) return pendingWait ? tp('docs.jump_docs_n', { n: pendingWait }) : tp('docs.title');
  if (files) return tp('docs.jump_files_n', { n: files });
  return null;
}

export function lineAccount(line: import('./documents-names-pure.ts').DocLine, remarks: number): string {
  const r = tn('docs.remarks', remarks);
  // Read-only docs have no blocks to decide; show remark count only.
  if (lineNature(line) !== 'decide') return r;
  const b = Number(line.blocks) || 0;
  return `${tn('docs.blocks', b)} · ${r}`;
}

export function listPath(action: string): string { return `/api/v3/ui/documents/${action}`; }

export function audiencePath(tid: unknown, id: unknown): string { return `/api/v3/ui/threads/${tid}/decks/${id}/audience`; }

export function deletionPath(tid: unknown, kind: string, id: unknown): string {
  return kind === 'texte' ? `/api/v3/ui/threads/${tid}/documents/${id}` : `/api/v3/ui/threads/${tid}/attachments/${id}`;
}

export function hidePath(tid: unknown, mid: unknown, hide: unknown): string {
  return `/api/v3/threads/${tid}/messages/${mid}/${hide ? 'hide' : 'unhide'}`;
}

export function attachmentArchivePath(tid: unknown, pid: unknown, action: string): string {
  return `/api/v3/ui/threads/${tid}/attachments/${pid}/${action}`;
}

export function erasePath(tid: unknown, kind: string, id: unknown): string {
  if (kind === 'document') return `/api/v3/ui/threads/${tid}/documents/${id}/erase`;
  return `/api/v3/ui/threads/${tid}/${kind === 'message' ? 'messages' : 'attachments'}/${id}/erase`;
}

export function deletionRefusal(e: unknown, title?: unknown): string | null {
  const err = recordOf(e);
  const body = err && recordOf(err.body);
  if (!err || err.status !== 409 || !body || body.error !== 'document_attachment') return null;
  return title
    ? tp('docs.del_belongs_deck_named', { titre: title })
    : tp('docs.del_belongs_deck');
}

export function eraseRefusal(e: unknown): string | null {
  const err = recordOf(e);
  const body = err && recordOf(err.body);
  if (!err || !body) return null;
  if (err.status === 422 && body.error === 'reason_required') {
    return tp('docs.erase_reason_req');
  }
  if (err.status === 409 && body.error === 'system_line') return tp('docs.erase_sys_line');
  return null;
}

export function eraseErrorText(e: unknown): string {
  return eraseRefusal(e) || errorWhy(e) || tp('core.error_dot');
}
