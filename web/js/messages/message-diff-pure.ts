type DiffAuthor = {
  handle?: string|null;
  name?: string|null;
  display_name?: string|null;
  session_id?: number|null;
  session_code?: string|null;
  session_role?: string|null;
  repo?: string|null;
  machine?: string|null;
  model?: string|null;
  effort?: string|null;
  level?: string|null;
  ref?: string|null;
  agent_type?: string|null;
  external?: boolean|null;
};
type DiffMessage = {
  id?: number|string|null;
  thread_id?: number|null;
  kind?: string|null;
  content?: string|null;
  summary?: string|null;
  deleted?: boolean|null;
  deleted_at?: string|null;
  deleted_by?: string|null;
  deleted_reason?: string|null;
  hidden?: boolean|null;
  hidden_at?: string|null;
  hidden_by?: string|null;
  removed_at?: string|null;
  removal_reason?: string|null;
  reply_to?: number|string|null;
  reply_to_file?: unknown;
  viewed_doc?: number|null;
  viewed_doc_title?: string|null;
  created_at?: string|null;
  stakes?: string|null;
  confidences?: unknown;
  recommended?: number|null;
  options?: unknown;
  request?: unknown;
  for?: unknown;
  external?: unknown;
  author?: DiffAuthor|null;
  attachment?: unknown;
  files?: unknown;
  evidence?: unknown;
  secret?: unknown;
  secret_like?: unknown;
  _local?: boolean|null;
  _localState?: string|null;
};
type DeliveryState = {
  lu?: boolean|null;
  remis?: boolean|null;
  busy?: boolean|null;
};

export function messageRenderSig(m: DiffMessage | null | undefined): string {
  if (!m || typeof m !== 'object') return '';
  const a = m.author;
  return JSON.stringify([
    m.id ?? null,
    m.thread_id ?? null,
    m.kind ?? null,
    m.content ?? null,
    m.summary ?? null,
    !!m.deleted,
    m.deleted_at ?? null,
    m.deleted_by ?? null,
    m.deleted_reason ?? null,
    !!m.hidden,
    m.hidden_at ?? null,
    m.hidden_by ?? null,
    m.removed_at ?? null,
    m.removal_reason ?? null,
    m.reply_to ?? null,
    m.reply_to_file ?? null,
    m.viewed_doc ?? null,
    m.viewed_doc_title ?? null,
    m.created_at ?? null,
    m.stakes ?? null,
    m.confidences ?? null,
    m.recommended ?? null,
    m.options ?? null,
    m.request ?? null,
    m.for ?? null,
    m.external ?? null,
    a ? [a.handle ?? null, a.name ?? null, a.display_name ?? null, a.session_id ?? null,
      a.session_code ?? null, a.session_role ?? null, a.repo ?? null, a.machine ?? null,
      a.model ?? null, a.effort ?? null, a.level ?? null, a.ref ?? null,
      a.agent_type ?? null, !!a.external] : null,
    m.attachment ?? null,
    m.files ?? null,
    m.evidence ?? null,
    m.secret ?? null,
    m.secret_like ?? null,
    !!m._local,
    m._localState ?? null,
  ]);
}

export function shouldRebuildMessage(prev: DiffMessage | string | null | undefined, next: DiffMessage | null | undefined, hasDomNode: boolean): boolean {
  if (!hasDomNode || !prev || !next) return true;
  const prevSig = typeof prev === 'string' ? prev : messageRenderSig(prev);
  return !prevSig || prevSig !== messageRenderSig(next);
}

export function deliverySig(d: DeliveryState | null | undefined): string {
  if (!d || typeof d !== 'object') return '';
  return `${d.lu ? 1 : 0}|${d.remis ? 1 : 0}|${d.busy ? 1 : 0}`;
}

export function shouldReplaceDelivery(prev: DeliveryState | null | undefined, next: DeliveryState | null | undefined, hasDomNode: boolean): boolean {
  if (!next || typeof next !== 'object') return false;
  if (!hasDomNode || !prev) return true;
  return deliverySig(prev) !== deliverySig(next);
}
