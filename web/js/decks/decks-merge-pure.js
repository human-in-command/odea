// @ts-check
/*
 * Odea v2 — decks-merge-pure.js: the concurrent update of a deck: merging a block update, replacing a block,
 * the version conflict, and the rendering of a deck line in a thread.
 *
 * Pure logic: neither DOM nor network.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { DEFAULT_CHOICE, statusClass, statusLabel } from './decks-choices-pure.js';
import { commentedByHuman, withPanels } from './decks-blocks-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-blocks-pure.js').BlockRemark} BlockRemark */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */

/**
 * The event of a thread message that a deck line carries (`document`, `deck`, `files`, …).
 * @typedef {{ deck?: unknown, files?: unknown, action?: string, archive_action?: unknown, pin_action?: unknown, document_id?: number | null, title?: string, last_at?: string, handoff?: { stage?: string, hibernated?: boolean } | null }} DeckEventData
 */

/**
 * A thread message, as far as the deck lines read it.
 * @typedef {{ id: number, kind?: string, event?: string, created_at?: string, event_data?: DeckEventData | null }} ThreadMessage
 */

/**
 * A thread message that is a deck line: it carries its event data.
 * @typedef {ThreadMessage & { event_data: DeckEventData }} DeckLineMessage
 */

/**
 * A round of a multi-round document, as the document gives it.
 * @typedef {{ n?: number, reviewed_at?: unknown, ready_at?: unknown }} RoundInfo
 */

/**
 * A round tab: its number, whether it is the latest, and whether it is reviewed or ready.
 * @typedef {{ n: number, current: boolean, reviewed: boolean, ready: boolean }} RoundTab
 */

/**
 * A remark as the single list of a document gives it, or as a block send returns it.
 * @typedef {{ id?: number, block?: number | null, block_id?: number | null, body?: string, author?: unknown, by?: unknown, created_at?: string | null, at?: string | null, anchor?: { quote?: unknown } | null, anchor_version?: number | null, anchor_state?: string | null, resolved_at?: string | null, resolved_by?: unknown }} RemarkSource
 */

/**
 * A reply of a 409 refusal: the status and the body that carries the current block.
 * @typedef {{ status?: number, body?: { error?: string, block?: DeckBlock | null } | null } | null | undefined} ConflictRefusal
 */

/**
 * Merges a partial single-block server update onto the known block: single-block endpoints
 * (status change, edit, 409 refusal) often return an empty or missing `remarks` list and
 * omit `previous_verdict` or `open_proposals`. Known values are preserved unless the
 * incoming block carries non-empty replacements.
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
 * Updates a block after posting a remark: merges the returned block (if any) with the known
 * block and ensures the newly created remark is present in `remarks`.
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
 * The list with this block updated in place, preserving known remarks when omitted.
 * @param {DeckBlock[]} blocks
 * @param {DeckBlock | null | undefined} block
 * @returns {DeckBlock[]}
 */
export function replaceBlock(blocks, block) {
  if (!block) return blocks;
  return withPanels(blocks.map((b) => (b.id === block.id ? /** @type {DeckBlock} */ (mergeBlockUpdate(b, block)) : b)));
}


/**
 * A 409 `stale_version` refusal: the current block (the body carries it) and the sentence
 * to show; null for any other refusal. The sentence is the screen's, not the server's `why`
 * (written for agents: identifier, version numbers): who changed the block, by their
 * readable name (`nameIt(modified_by)`, authorName) if known, and its status.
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
 * The block of the refusal to put in place of the known block: the refusal carries the
 * current state but not the remarks (empty or missing list); those known are then kept,
 * rather than showing "no remark" until the reread.
 * @param {DeckBlock | null | undefined} known
 * @param {DeckBlock | null | undefined} refusal
 * @returns {DeckBlock | null | undefined}
 */
export function mergeConflict(known, refusal) {
  return mergeBlockUpdate(known, refusal);
}


/**
 * Whether a thread message is a deck line: "Review deck « … » opened by …"; also the grouped
 * line "X added N files to « … »" (it carries the document number and leads there likewise).
 * @param {ThreadMessage | null | undefined} m
 * @returns {m is DeckLineMessage}
 */
export function isDeckLine(m) {
  return !!m && m.kind === 'system' && m.event === 'document'
    && !!(m.event_data && (m.event_data.deck || m.event_data.files || m.event_data.action === 'ready'))
    && !m.event_data.archive_action && !m.event_data.pin_action;
}


/**
 * Builds the list of round tabs for a multi-round document (`round > 1` or `rounds.length > 1`).
 * Returns `[]` for single-round documents.
 * @param {{ rounds?: RoundInfo[] | null, round?: number | null, state?: string | null } | null | undefined} doc
 * @param {number | null} [latestRoundOverride]
 * @param {RoundInfo[] | null} [roundsOverride]
 * @returns {RoundTab[]}
 */
export function deckRoundTabs(doc, latestRoundOverride = null, roundsOverride = null) {
  /** @type {RoundInfo[]} */
  const rawRounds = Array.isArray(roundsOverride) && roundsOverride.length
    ? roundsOverride
    : (doc && Array.isArray(doc.rounds) ? doc.rounds : []);
  const round = doc ? doc.round : null;
  const docRound = typeof round === 'number' && Number.isInteger(round) && round > 0 ? round : 1;
  const maxFromList = rawRounds.reduce((m, r) => Math.max(m, Number(r && r.n) || 0), 0);
  const latest = Math.max(docRound, maxFromList, Number(latestRoundOverride) || 1);
  if (latest <= 1 && rawRounds.length <= 1) return [];
  /** @type {Map<number, RoundInfo>} */
  const byN = new Map();
  for (const r of rawRounds) {
    const n = Number(r && r.n);
    if (n > 0) byN.set(n, r);
  }
  /** @type {RoundTab[]} */
  const tabs = [];
  for (let n = 1; n <= latest; n += 1) {
    /** @type {RoundInfo} */
    const info = byN.get(n) || {};
    tabs.push({
      n,
      current: n === latest,
      reviewed: !!info.reviewed_at || (n < latest) || (n === latest && !!doc && doc.state === 'reviewed'),
      ready: !!info.ready_at || (n === latest && !!doc && doc.state === 'ready'),
    });
  }
  return tabs;
}


/**
 * Selects the single version badge to show on a document card (`Version N` when a
 * multi-round review is present, otherwise `vN` when `versionMax` is set), or `null`.
 * @param {{ versionMax?: number | null, round?: number | null }} [opts]
 * @returns {{ cls: 'ver' | 'round', text: string } | null}
 */
export function documentVersionBadge({ versionMax = null, round = null } = {}) {
  if (round) return { cls: 'round', text: tp('docs.round_n', { n: round }) };
  if (versionMax) return { cls: 'ver', text: `v${versionMax}` };
  return null;
}


/**
 * The number of the document this line opens: the one it carries; for an older line (without
 * number), the document with the same title opened at the same instant, else the last with
 * the same title; null if nothing matches.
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
 * The progress of a deck: its decided blocks out of its total, as the view gives them.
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
 * The sign shown in place of the status: "Commented" replaces "to see" as soon as a human
 * remarked on the block; a set status stays its own. null: still "to see", nothing to show.
 * `key` is the color class (`neutre` for a choice set by the agent).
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
 * The composer chip: "on block #N". Removing it goes back to the document.
 * @param {number | string} blockId
 * @returns {string}
 */
export function chipLabel(blockId) {
  return tp('trv.on_block', { id: blockId });
}


/**
 * The link of a block remark in the discussion: "on block #N · title".
 * @param {number | string} id
 * @param {unknown} title
 * @returns {string}
 */
export function onBlockLabel(id, title) {
  const t = String(title || '').trim();
  return t ? `${tp('trv.on_block', { id })} · ${t}` : tp('trv.on_block', { id });
}


/**
 * Where a remark goes: the chosen block, else the document.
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
 * The single list of the document, chronological.
 * @param {string | number} tid
 * @param {string | number} docId
 * @returns {string}
 */
export function remarkListPath(tid, docId) {
  return `/api/v3/threads/${tid}/decks/${docId}/remarks`;
}


/**
 * A remark of the list, or the one a block send returns (`by` / `at` / `block_id`), in the
 * same shape. The targeted passage (`anchor`), the block version at placement and its state;
 * null without them.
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
    // "Resolved": without the field, the server cannot resolve
    ...('resolved_at' in r ? { resolved_at: r.resolved_at || null, resolved_by: r.resolved_by || null } : {}),
  };
}


/**
 * "2 / 3": the place of the card among those shown.
 * @template T
 * @param {T[]} ids
 * @param {T} id
 * @returns {string}
 */
export function positionLabel(ids, id) {
  const i = ids.indexOf(id);
  return `${i < 0 ? '—' : i + 1} / ${ids.length}`;
}
