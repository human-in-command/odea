// @ts-check

import { isCard } from './decks-blocks-pure.js';
import { blockChoices, STATUS_API_NAMES } from './decks-choices-pure.js';
import { isReadOnlyKind } from './decks-readonly-pure.js';
import { pendingRemarkCount } from './decks-round-pure.js';
import { isEffectiveReadOnly } from '../documents/documents-paths-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */

/**
 * @typedef {{ remarks?: number, draft?: string, typed?: number, blocks?: readonly DeckBlock[] | null }} Answer
 */

/**
 * @typedef {{ id: number, text: string }} TypedText
 */

/**
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @returns {DeckBlock[]}
 */
export function choicePanels(blocks) {
  return (blocks || []).filter((b) => isCard(b) && blockChoices(b).length > 0);
}

/** @param {DeckBlock} b */
const chosen = (b) => blockChoices(b).find((c) => c.key === b.status);

/**
 * @param {DeckBlock} b
 * @param {ReadonlySet<number> | null} inRound
 */
function hasHumanRemark(b, inRound) {
  return [b, ...(b.contents || [])].some((part) => (part.remarks || []).some((r) => !r.resolved_at
    && (!inRound || inRound.has(Number(r.id)))
    && /** @type {import('./decks-blocks-pure.js').RemarkAuthor | undefined} */ (r.author)?.agent_type === 'human'));
}

/**
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @param {readonly number[] | null | undefined} [roundRemarks]
 * @param {readonly number[] | null | undefined} [typedIds]
 * @returns {{ block: DeckBlock, kind: 'choice' | 'remark' | 'empty', label: string, note: string }[]}
 */
export function answerLines(blocks, roundRemarks, typedIds) {
  const inRound = roundRemarks ? new Set(roundRemarks) : null;
  const typed = new Set(typedIds || []);
  return choicePanels(blocks).map((block) => {
    const c = chosen(block);
    const remark = hasHumanRemark(block, inRound) || [block, ...(block.contents || [])].some((part) => typed.has(Number(part.id)));
    if (c) return { block, kind: 'choice', label: c.label, note: remark ? tp('te.answer_line_remark') : '' };
    return remark
      ? { block, kind: 'remark', label: tp('te.answer_line_remark'), note: '' }
      : { block, kind: 'empty', label: tp('te.answer_line_empty'), note: '' };
  });
}

/** @param {readonly DeckBlock[] | null | undefined} blocks */
export function emptyChoices(blocks) { return choicePanels(blocks).filter((b) => !chosen(b)).length; }

/**
 * @param {Answer} [answer]
 * @returns {number}
 */
export function answerCount({ remarks = 0, draft = '', typed = 0, blocks = [] } = {}) {
  return choicePanels(blocks).filter(chosen).length + remarks + typed + (draft.trim() ? 1 : 0);
}

/**
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @param {(id: number) => string} draftOf
 * @returns {TypedText[]}
 */
export function typedAnswers(blocks, draftOf) {
  return (blocks || []).flatMap((b) => {
    const text = b.archived ? '' : draftOf(Number(b.id)).trim();
    return text ? [{ id: Number(b.id), text }] : [];
  });
}

/**
 * @param {any} cardPassage
 * @param {number} blockId
 * @returns {any}
 */
export function passageLeft(cardPassage, blockId) {
  return cardPassage && cardPassage.block === blockId ? null : cardPassage;
}

/**
 * @param {any} cardPassage
 * @param {number} blockId
 * @param {unknown} kept
 * @returns {unknown}
 */
export function anchorToSend(cardPassage, blockId, kept) {
  if (cardPassage && cardPassage.block === blockId) return cardPassage.anchor || null;
  return kept || null;
}

/**
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @param {(id: number) => string} draftOf
 * @returns {number[]}
 */
export function typedBlockIds(blocks, draftOf) {
  return typedAnswers(blocks, draftOf).map((t) => t.id);
}

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3DeckReaderDetail} ReaderDetail */

/**
 * @typedef {{ reader: ReaderDetail | null, gestures: number, gestureMark: number, mustReread: boolean }} ReaderSync
 */

/**
 * @template {{ reader?: ReaderDetail } | null | undefined} T
 * @param {ReaderSync} sync
 * @param {() => unknown} read
 * @param {() => Promise<T>} request
 * @returns {Promise<T>}
 */
export async function readerGesture(sync, read, request) {
  if (sync.gestures > 0) sync.mustReread = true;
  sync.gestures += 1;
  sync.gestureMark += 1;
  try {
    const reply = await request();
    const reader = reply?.reader;
    if (!reader || reader.state !== sync.reader?.state) sync.mustReread = true;
    if (reader) sync.reader = reader;
    return reply;
  } finally {
    sync.gestures -= 1;
    sync.gestureMark += 1;
    if (!sync.gestures && sync.mustReread) {
      sync.mustReread = false;
      // A timer, so the caller has applied the reply before the read builds its request.
      setTimeout(read, 0);
    }
  }
}

/** @param {ReaderSync} sync @param {number} mark `gestureMark` when the read started @param {ReaderDetail | undefined} reader */
export function adoptReadReader(sync, mark, reader) {
  if (mark === sync.gestureMark && !sync.gestures) sync.reader = reader ?? null;
}

/**
 * @param {{ doc: (import('./decks-round-pure.js').RoundDoc & import('../documents/documents-names-pure.js').DocLine) | null | undefined,
 *   reader: ReaderDetail | null, sendReply?: unknown, threadState: string | null }} screen
 * @returns {boolean}
 */
export function answerIsSent({ doc, reader, sendReply, threadState }) {
  if (answerElsewhere(doc)) return !!sendReply && !pendingRemarkCount(doc);
  if (!reader || reader.unsent) return false;
  // Nothing is unsent on a closed or archived deck either: filed, only an open one proves a send.
  return reader.state === 'answered' || (reader.state === 'filed' && threadState === 'open' && !doc?.archived_at);
}

/**
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @returns {string}
 */
export function leftEmptyNote(blocks) {
  const empty = choicePanels(blocks).filter((b) => !chosen(b));
  const n = empty.length;
  if (!n) return '';
  const open = empty.filter((b) => !recommendedKey(b)).length;
  if (!open) return tn('te.left_recommended', n);
  if (open === n) return tn('te.left_asked', n);
  return tn('te.left_mixed', open, { n, m: open });
}

/**
 * @param {{ round?: number, rounds?: readonly { n: number, reviewed_at: string | null }[] } | null | undefined} doc
 * @returns {string | null}
 */
export function answeredAt(doc) {
  return doc?.rounds?.find((r) => r.n === doc.round)?.reviewed_at || null;
}

/**
 * @param {DeckBlock | null | undefined} b
 * @returns {string | null}
 */
export function recommendedKey(b) {
  const c = b && b.recommended && b.choices ? b.choices[b.recommended - 1] : null;
  return c && typeof c.key === 'string' ? STATUS_API_NAMES[c.key] || c.key : null;
}

/** @param {{ kind?: string, archived_at?: string | null } | null | undefined} doc */
export function answerLabels(doc) {
  const isDoc = isReadOnlyKind(doc);
  return {
    placeholder: tp(isDoc ? 'te.review_gen_ph_doc' : 'te.review_gen_ph_deck'),
    ariaLabel: tp(isDoc ? 'te.review_gen_aria_doc' : 'te.review_gen_aria_deck'),
  };
}

/**
 * @param {import('../documents/documents-names-pure.js').DocLine | null | undefined} doc
 * @returns {boolean}
 */
export function choicesElsewhere(doc) { return isEffectiveReadOnly(doc); }

// Never expose the origin thread link or name unless origin_answerable is true.
/**
 * @param {(import('../documents/documents-names-pure.js').DocLine & { id?: unknown, origin_answerable?: boolean }) | null | undefined} doc
 * @returns {{ href: string | null, text: string } | null}
 */
export function answerElsewhere(doc) {
  if (!doc || !choicesElsewhere(doc)) return null;
  return doc.origin_answerable
    ? { href: `/threads/${Number(doc.origin_thread_id)}/doc/t${Number(doc.id)}`, text: tp('te.answer_origin') }
    : { href: null, text: tp('te.answer_ro_here') };
}

/** @param {number | undefined} remaining */
export function sentElsewhere(remaining) {
  return (remaining || 0) > 0 ? `${tp('te.answer_remark_sent')} ${tp('te.answer_still_waits')}` : tp('te.answer_remark_sent');
}

// Clear each draft immediately after recording so a retry never posts it twice.
/**
 * @param {{ drafts: { read(id: number): string, keep(id: number, v: string): void,
 *   readDocument(id: number): string, keepDocument(id: number, v: string): void },
 *   documentId: number, blocks?: readonly DeckBlock[] | null,
 *   postPanelRemark: (blockId: number, text: string, anchor?: unknown) => Promise<unknown>,
 *   anchorOf?: (blockId: number) => unknown,
 *   postRemark: (text: string) => Promise<unknown>,
 *   postFeedback: () => Promise<unknown> }} answer
 */
export async function sendDeckAnswer({ drafts, documentId, blocks, postPanelRemark, postRemark, postFeedback, anchorOf = () => null }) {
  for (const { id, text } of typedAnswers(blocks, (id) => drafts.read(id))) {
    await postPanelRemark(id, text, anchorOf(id));
    if (drafts.read(id).trim() === text) drafts.keep(id, '');
  }
  const text = drafts.readDocument(documentId).trim();
  if (text) {
    await postRemark(text);
    // Preserve text typed while the request was in flight.
    if (drafts.readDocument(documentId).trim() === text) drafts.keepDocument(documentId, '');
  }
  await postFeedback();
}
