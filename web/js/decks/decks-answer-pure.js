// @ts-check
/*
 * Odea v2 — decks-answer-pure.js: the answer to a deck, read beside its content: the
 * human's answer panel by panel, the recommended choice of a panel, and what one "Send" does.
 *
 * Pure logic: neither DOM nor network.
 */

import { isCard } from './decks-blocks-pure.js';
import { blockChoices, STATUS_API_NAMES } from './decks-choices-pure.js';
import { isReadOnlyKind } from './decks-readonly-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */

/**
 * @typedef {{ remarks?: number, draft?: string, typed?: number, blocks?: readonly DeckBlock[] | null }} Answer
 */

/**
 * @typedef {{ id: number, text: string }} TypedText
 */

/**
 * The verdict of this panel sends it back to its author, the same rule as the server's.
 * @param {DeckBlock} b
 * @returns {boolean}
 */
export function sendsBack(b) {
  if (!isCard(b) || !b.status) return false;
  return blockChoices(b).some((c) => c.key === b.status && c.resumes);
}

/**
 * The panels that ask a choice.
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @returns {DeckBlock[]}
 */
export function choicePanels(blocks) {
  return (blocks || []).filter((b) => isCard(b) && blockChoices(b).length > 0);
}

/** @param {DeckBlock} b the choice made on this panel, or undefined while it is left empty */
const chosen = (b) => blockChoices(b).find((c) => c.key === b.status);

/**
 * @param {DeckBlock} b
 * @param {ReadonlySet<number> | null} inRound the remarks that count; all of them when null
 */
function hasHumanRemark(b, inRound) {
  return [b, ...(b.contents || [])].some((part) => (part.remarks || []).some((r) => !r.resolved_at
    && (!inRound || inRound.has(Number(r.id)))
    && /** @type {import('./decks-blocks-pure.js').RemarkAuthor | undefined} */ (r.author)?.agent_type === 'human'));
}

/**
 * "Your answers": one line per panel with a choice, saying the choice made, else that a
 * remark stands on it, else that it is left empty.
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @param {readonly number[] | null | undefined} [roundRemarks] the ids of the remarks not
 *   sent yet; without it, every open remark of the human counts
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

/**
 * The panels whose choice is left empty.
 * @param {readonly DeckBlock[] | null | undefined} blocks
 */
export function emptyChoices(blocks) { return choicePanels(blocks).filter((b) => !chosen(b)).length; }

/**
 * The one action of "Send": every choice made, no remark and no panel sent back settles and
 * files the deck (`validate`); anything else, an empty choice included, returns it to the
 * agent (`send`).
 * @param {Answer} answer
 * @returns {'send' | 'validate'}
 */
export function answerAction({ remarks = 0, draft = '', typed = 0, blocks = [] }) {
  return remarks > 0 || typed > 0 || draft.trim() || emptyChoices(blocks) > 0 || (blocks || []).some(sendsBack) ? 'send' : 'validate';
}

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

/**
 * The verdicts and the remark on screen have not left yet (they are the human's, in gold).
 * @param {{ state?: string } | null | undefined} doc
 * @param {number} [verdicts] those set during this visit
 * @returns {boolean}
 */
export function unsentAnswer(doc, verdicts = 0) { return !!doc && (doc.state !== 'reviewed' || verdicts > 0); }

/**
 * The key of the choice the author recommends (`recommended` is the 1-based rank among the
 * panel's choices), or null.
 * @param {DeckBlock | null | undefined} b
 * @returns {string | null}
 */
export function recommendedKey(b) {
  const c = b && b.recommended && b.choices ? b.choices[b.recommended - 1] : null;
  return c && typeof c.key === 'string' ? STATUS_API_NAMES[c.key] || c.key : null;
}

/**
 * The words of the remark field, for a deck or for a document to read.
 * @param {{ kind?: string, archived_at?: string | null } | null | undefined} doc
 */
export function answerLabels(doc) {
  const isDoc = isReadOnlyKind(doc);
  return {
    placeholder: tp(isDoc ? 'te.review_gen_ph_doc' : 'te.review_gen_ph_deck'),
    ariaLabel: tp(isDoc ? 'te.review_gen_aria_doc' : 'te.review_gen_aria_deck'),
  };
}

/**
 * The line under "Send", which says what it will do.
 * @param {'send' | 'validate'} action
 * @param {{ kind?: string, archived_at?: string | null } | null | undefined} doc
 */
export function answerOutcome(action, doc) {
  if (action === 'send') return tp('te.answer_back');
  return tp(isReadOnlyKind(doc) ? 'te.answer_file_doc' : 'te.answer_file_deck');
}

/**
 * screen or after a reload, does not post it twice.
 * @param {{ drafts: { read(id: number): string, keep(id: number, v: string): void,
 *   readDocument(id: number): string, keepDocument(id: number, v: string): void },
 *   documentId: number, blocks?: readonly DeckBlock[] | null,
 *   postPanelRemark: (blockId: number, text: string, anchor?: unknown) => Promise<unknown>,
 *   anchorOf?: (blockId: number) => unknown,
 *   postRemark: (text: string) => Promise<unknown>,
 *   remarks: () => number,
 *   postFeedback: (action: 'send' | 'validate') => Promise<unknown> }} answer `remarks` is
 *   read once the remarks have left: the count of the round with them.
 * @returns {Promise<{ action: 'send' | 'validate', comment: string }>} `comment` is how the
 *   server reads the answered deck.
 */
export async function sendDeckAnswer({ drafts, documentId, blocks, postPanelRemark, postRemark, remarks, postFeedback, anchorOf = () => null }) {
  const typed = typedAnswers(blocks, (id) => drafts.read(id));
  for (const { id, text } of typed) {
    await postPanelRemark(id, text, anchorOf(id));
    if (drafts.read(id).trim() === text) drafts.keep(id, '');
  }
  const text = drafts.readDocument(documentId).trim();
  if (text) {
    await postRemark(text);
    // what was typed while the remark left stays
    if (drafts.readDocument(documentId).trim() === text) drafts.keepDocument(documentId, '');
  }
  const action = answerAction({ remarks: remarks(), draft: text, typed: typed.length, blocks });
  const recorded = /** @type {{ comment?: string } | undefined} */ (await postFeedback(action));
  return { action, comment: recorded?.comment || 'read' };
}
