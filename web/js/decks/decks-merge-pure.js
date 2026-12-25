// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';
import { DEFAULT_CHOICE, statusClass, statusLabel } from './decks-choices-pure.js';
import { commentedByHuman, withPanels } from './decks-blocks-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-blocks-pure.js').BlockRemark} BlockRemark */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */

/** @typedef {{ deck?: unknown, files?: unknown, action?: string, archive_action?: unknown, pin_action?: unknown, document_id?: number | null, title?: string, last_at?: string, handoff?: { stage?: string, hibernated?: boolean } | null }} DeckEventData */

/** @typedef {{ id: number, kind?: string, event?: string, created_at?: string, event_data?: DeckEventData | null }} ThreadMessage */

/** @typedef {ThreadMessage & { event_data: DeckEventData }} DeckLineMessage */

/** @typedef {{ id?: number, block?: number | null, block_id?: number | null, body?: string, author?: unknown, by?: unknown, created_at?: string | null, at?: string | null, anchor?: { quote?: unknown } | null, anchor_version?: number | null, anchor_state?: string | null, resolved_at?: string | null, resolved_by?: unknown }} RemarkSource */

/** @typedef {{ status?: number, body?: { error?: string, block?: DeckBlock | null } | null } | null | undefined} ConflictRefusal */

// Single-block endpoints omit previous_verdict/open_proposals and send empty remarks;
// preserve known values unless incoming carries non-empty replacements.
/**
 * @param {DeckBlock | null | undefined} known
 * @param {DeckBlock | null | undefined} incoming
 * @param {{ preserveProposals?: boolean }} [options]
 * @returns {DeckBlock | null | undefined}
 */
export function mergeBlockUpdate(known, incoming, { preserveProposals = false } = {}) {
  if (!incoming) return known;
  if (!known || known.id !== incoming.id) return incoming;
  const incomingRemarks = Array.isArray(incoming.remarks) ? incoming.remarks : [];
  const knownRemarks = Array.isArray(known.remarks) ? known.remarks : [];
  /** @type {DeckBlock} */
  const merged = { ...incoming };
  if (!incomingRemarks.length && knownRemarks.length) merged.remarks = knownRemarks;
  if (merged.previous_verdict == null && known.previous_verdict != null) {
    merged.previous_verdict = known.previous_verdict;
  }
  if (preserveProposals) {
    const incomingProps = Array.isArray(incoming.open_proposals) ? incoming.open_proposals : [];
    const knownProps = Array.isArray(known.open_proposals) ? known.open_proposals : [];
    if (!incomingProps.length && knownProps.length) merged.open_proposals = knownProps;
  }
  return merged;
}


/**
 * @param {DeckBlock | null | undefined} known
 * @param {DeckBlock | null | undefined} incomingBlock
 * @param {BlockRemark | null | undefined} remark
 * @returns {DeckBlock | null | undefined}
 */
export function mergeBlockRemark(known, incomingBlock, remark) {
  const base = incomingBlock ? mergeBlockUpdate(known, incomingBlock, { preserveProposals: true }) : known;
  if (!base) return incomingBlock || null;
  if (!remark) return base;
  /** @type {BlockRemark[]} */
  const rs = Array.isArray(base.remarks) ? base.remarks : [];
  if (remark.id != null && rs.some((r) => r && r.id === remark.id)) return base;
  return { ...base, remarks: [...rs, remark] };
}


/**
 * @param {DeckBlock[]} blocks
 * @param {DeckBlock | null | undefined} block
 * @returns {DeckBlock[]}
 */
export function replaceBlock(blocks, block) {
  if (!block) return blocks;
  return withPanels(blocks.map((b) => (b.id === block.id ? /** @type {DeckBlock} */ (mergeBlockUpdate(b, block)) : b)));
}


// Build human-readable copy here instead of showing server why (written for agents).
/**
 * @param {ConflictRefusal} e
 * @param {((who: unknown) => string) | null | undefined} nameIt
 * @param {readonly DeckChoice[]} [choice]
 * @returns {{ block: DeckBlock, message: string } | null}
 */
export function conflict(e, nameIt, choice = DEFAULT_CHOICE) {
  const c = e && e.body;
  if (!e || e.status !== 409 || !c || c.error !== 'stale_version' || !c.block) return null;
  const s = statusLabel(c.block.status || 'to_review', choice);
  let who = '';
  try { who = c.block.modified_by && nameIt ? String(nameIt(c.block.modified_by) || '').trim() : ''; } catch (x) { who = ''; }
  return { block: c.block,
    message: tp('trv.conflict_msg', { qui: who || tp('trv.someone_cap'), s: String(s).toLowerCase() }) };
}


/**
 * @param {DeckBlock | null | undefined} known
 * @param {DeckBlock | null | undefined} refusal
 * @returns {DeckBlock | null | undefined}
 */
export function mergeConflict(known, refusal) {
  return mergeBlockUpdate(known, refusal);
}


/**
 * @param {ThreadMessage | null | undefined} m
 * @returns {m is DeckLineMessage}
 */
export function isDeckLine(m) {
  return !!m && m.kind === 'system' && m.event === 'document'
    && !!(m.event_data && (m.event_data.deck || m.event_data.files || m.event_data.action === 'ready'))
    && !m.event_data.archive_action && !m.event_data.pin_action;
}


/**
 * @param {{ versionMax?: number | null, round?: number | null }} [opts]
 * @returns {{ cls: 'ver' | 'round', text: string } | null}
 */
export function documentVersionBadge({ versionMax = null, round = null } = {}) {
  if (round) return { cls: 'round', text: tp('docs.round_n', { n: round }) };
  if (versionMax) return { cls: 'ver', text: `v${versionMax}` };
  return null;
}


/**
 * @param {ThreadMessage | null | undefined} m
 * @param {{ id: number, title?: string, created_at?: string }[] | null | undefined} docList
 * @returns {number | null}
 */
export function lineDocument(m, docList) {
  if (!isDeckLine(m)) return null;
  if (m.event_data.document_id) return m.event_data.document_id;
  const sameOnes = (docList || []).filter((d) => d.title === m.event_data.title);
  const same = sameOnes.find((d) => d.created_at === m.created_at);
  if (same) return same.id;
  return sameOnes.length ? sameOnes[sameOnes.length - 1].id : null;
}


/**
 * @param {{ decided: number, total: number }} b
 * @returns {string}
 */
export function summaryLabel(b) { return `${b.decided} / ${b.total}`; }


/**
 * @param {number} n
 * @returns {string}
 */
export function remarksLabel(n) {
  if (!n) return tp('trv.no_remark');
  return tn('docs.remarks', n);
}


/**
 * @param {DeckBlock | null | undefined} b
 * @param {readonly DeckChoice[]} [choice]
 * @returns {{ key: string, label: string } | null}
 */
export function blockSign(b, choice = DEFAULT_CHOICE) {
  if (!b || b.archived) return null;
  if (b.status === 'to_review' && commentedByHuman(b)) return { key: 'commente', label: tp('trv.st_commented') };
  if (b.status && b.status !== 'to_review') return { key: statusClass(b.status), label: statusLabel(b.status, choice) };
  return null;
}


/**
 * @param {number | string} blockId
 * @returns {string}
 */
export function chipLabel(blockId) {
  return tp('trv.on_block', { id: blockId });
}


/**
 * @param {number | string} id
 * @param {unknown} title
 * @returns {string}
 */
export function onBlockLabel(id, title) {
  const t = String(title || '').trim();
  return t ? `${tp('trv.on_block', { id })} · ${t}` : tp('trv.on_block', { id });
}


/**
 * @param {string | number} tid
 * @param {string | number} docId
 * @param {string | number | null | undefined} blockId
 * @returns {string}
 */
export function remarkPath(tid, docId, blockId) {
  if (blockId) return `/api/v3/ui/threads/${tid}/blocks/${blockId}/remarks`;
  return `/api/v3/ui/threads/${tid}/decks/${docId}/remarks`;
}


/**
 * @param {string | number} tid
 * @param {string | number} docId
 * @returns {string}
 */
export function remarkListPath(tid, docId) {
  return `/api/v3/threads/${tid}/decks/${docId}/remarks`;
}


/**
 * @param {RemarkSource | null | undefined} r
 * @returns {BlockRemark | null}
 */
export function remarkList(r) {
  if (!r) return null;
  const block = r.block !== undefined && r.block !== null ? r.block
    : (r.block_id !== undefined && r.block_id !== null ? r.block_id : null);
  const anchor = r.anchor && typeof r.anchor.quote === 'string' ? r.anchor : null;
  return {
    id: r.id, block, body: r.body || '',
    author: r.author || r.by || null,
    created_at: r.created_at || r.at || null,
    ...(anchor ? { anchor, anchor_version: r.anchor_version ?? null, anchor_state: r.anchor_state || null } : {}),
    // Preserve resolved_at key presence as the server capability flag.
    ...('resolved_at' in r ? { resolved_at: r.resolved_at || null, resolved_by: r.resolved_by || null } : {}),
  };
}


/**
 * @template T
 * @param {T[]} ids
 * @param {T} id
 * @returns {string}
 */
export function positionLabel(ids, id) {
  const i = ids.indexOf(id);
  return `${i < 0 ? '—' : i + 1} / ${ids.length}`;
}
