// @ts-check

/**
 * @typedef {object} DiffAuthor
 * @property {string|null} [handle]
 * @property {string|null} [name]
 * @property {string|null} [display_name]
 * @property {number|null} [session_id]
 * @property {string|null} [session_code]
 * @property {string|null} [session_role]
 * @property {string|null} [repo]
 * @property {string|null} [machine]
 * @property {string|null} [model]
 * @property {string|null} [effort]
 * @property {string|null} [level]
 * @property {string|null} [ref]
 * @property {string|null} [agent_type]
 * @property {boolean|null} [external]
 *
 * @typedef {object} DiffMessage
 * @property {number|string|null} [id]
 * @property {number|null} [thread_id]
 * @property {string|null} [kind]
 * @property {string|null} [content]
 * @property {string|null} [summary]
 * @property {boolean|null} [deleted]
 * @property {string|null} [deleted_at]
 * @property {string|null} [deleted_by]
 * @property {string|null} [deleted_reason]
 * @property {boolean|null} [hidden]
 * @property {string|null} [hidden_at]
 * @property {string|null} [hidden_by]
 * @property {string|null} [removed_at]
 * @property {string|null} [removal_reason]
 * @property {number|string|null} [reply_to]
 * @property {unknown} [reply_to_file]
 * @property {number|null} [viewed_doc]
 * @property {string|null} [viewed_doc_title]
 * @property {string|null} [created_at]
 * @property {string|null} [stakes]
 * @property {unknown} [confidences]
 * @property {number|null} [recommended]
 * @property {unknown} [options]
 * @property {unknown} [request]
 * @property {unknown} [for]
 * @property {unknown} [external]
 * @property {DiffAuthor|null} [author]
 * @property {unknown} [attachment]
 * @property {unknown} [files]
 * @property {unknown} [evidence]
 * @property {unknown} [secret]
 * @property {unknown} [secret_like]
 * @property {boolean|null} [_local]
 * @property {string|null} [_localState]
 *
 * @typedef {object} DeliveryState
 * @property {boolean|null} [lu]
 * @property {boolean|null} [remis]
 * @property {boolean|null} [busy]
 */

/**
 * @param {DiffMessage | null | undefined} m
 * @returns {string}
 */
export function messageRenderSig(m) {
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

/**
 * @param {DiffMessage | string | null | undefined} prev
 * @param {DiffMessage | null | undefined} next
 * @param {boolean} hasDomNode
 * @returns {boolean}
 */
export function shouldRebuildMessage(prev, next, hasDomNode) {
  if (!hasDomNode || !prev || !next) return true;
  const prevSig = typeof prev === 'string' ? prev : messageRenderSig(prev);
  return !prevSig || prevSig !== messageRenderSig(next);
}

/**
 * @param {DeliveryState | null | undefined} d
 * @returns {string}
 */
export function deliverySig(d) {
  if (!d || typeof d !== 'object') return '';
  return `${d.lu ? 1 : 0}|${d.remis ? 1 : 0}|${d.busy ? 1 : 0}`;
}

/**
 * @param {DeliveryState | null | undefined} prev
 * @param {DeliveryState | null | undefined} next
 * @param {boolean} hasDomNode
 * @returns {boolean}
 */
export function shouldReplaceDelivery(prev, next, hasDomNode) {
  if (!next || typeof next !== 'object') return false;
  if (!hasDomNode || !prev) return true;
  return deliverySig(prev) !== deliverySig(next);
}
