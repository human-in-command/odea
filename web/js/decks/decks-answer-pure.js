// @ts-check
/*
 * Odea v2 — decks-answer-pure.js: the answer to a deck, read beside its content: the
 * question, the recommended choice of a panel, what one "Send" does, and which panel the
 * column shows while the deck scrolls.
 *
 * Pure logic: neither DOM nor network.
 */

import { isCard } from './decks-blocks-pure.js';
import { blockChoices, STATUS_API_NAMES } from './decks-choices-pure.js';
import { isReadOnlyKind } from './decks-readonly-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */

/**
 * What an answer carries: the remarks of the round the server already holds, the remark
 * still in the field, and the panels with their verdicts.
 * @typedef {{ remarks?: number, draft?: string, blocks?: readonly DeckBlock[] | null }} Answer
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
 * The one action of "Send": a remark or a panel sent back returns the deck to the agent
 * (`send`); otherwise it is settled and filed (`validate`).
 * @param {Answer} answer
 * @returns {'send' | 'validate'}
 */
export function answerAction({ remarks = 0, draft = '', blocks = [] }) {
  return remarks > 0 || draft.trim() || (blocks || []).some(sendsBack) ? 'send' : 'validate';
}

/**
 * The number on "Send": the verdicts of this visit, the remarks of the round, the draft.
 * @param {{ verdicts?: number, remarks?: number, draft?: string }} [parts]
 * @returns {number}
 */
export function answerCount({ verdicts = 0, remarks = 0, draft = '' } = {}) {
  return verdicts + remarks + (draft.trim() ? 1 : 0);
}

/**
 * The verdicts and the remark on screen have not left yet (they are the human's, in gold).
 * @param {{ state?: string } | null | undefined} doc
 * @param {number} [verdicts] those set during this visit
 * @returns {boolean}
 */
export function unsentAnswer(doc, verdicts = 0) { return !!doc && (doc.state !== 'reviewed' || verdicts > 0); }

/**
 * What the column asks: the deck's question, else its title.
 * @param {{ question?: string | null, title?: string } | null | undefined} doc
 * @returns {string}
 */
export function answerQuestion(doc) { return (doc && (doc.question || '').trim()) || (doc && doc.title) || ''; }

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
 * The panel the column shows: the chosen one while enough of it is in view, else the first
 * one at the reading line (a third of the zone); the chosen one failing that.
 * @param {readonly { id: number, top: number, bottom: number }[]} panels in order, relative to the zone's top
 * @param {number | null} current
 * @param {number} height of the zone
 * @returns {number | null}
 */
export function panelInView(panels, current, height) {
  if (!(height > 0)) return current;
  const chosen = panels.find((p) => p.id === current);
  if (chosen && Math.min(chosen.bottom, height) - Math.max(chosen.top, 0)
    >= Math.min((chosen.bottom - chosen.top) / 2, height / 3)) return current;
  const read = panels.find((p) => p.bottom > height / 3 && p.top < height);
  return read ? read.id : current;
}

/**
 * The one "Send" of a deck, the same from its screen and from "For You": the remark still in
 * the field, then the feedback `answerAction` picks. A refusal stops there and is thrown.
 * The draft is forgotten as soon as the remark is recorded, so that a retry, from either
 * screen or after a reload, does not post it twice.
 * @param {{ drafts: { readDocument(id: number): string, keepDocument(id: number, v: string): void },
 *   documentId: number, blocks?: readonly DeckBlock[] | null,
 *   postRemark: (text: string) => Promise<unknown>,
 *   remarks: () => number,
 *   postFeedback: (action: 'send' | 'validate') => Promise<unknown> }} answer `remarks` is
 *   read once the remark has left: the count of the round with it.
 * @returns {Promise<{ action: 'send' | 'validate', comment: string }>} `comment` is how the
 *   server reads the answered deck.
 */
export async function sendDeckAnswer({ drafts, documentId, blocks, postRemark, remarks, postFeedback }) {
  const text = drafts.readDocument(documentId).trim();
  if (text) {
    await postRemark(text);
    // what was typed while the remark left stays
    if (drafts.readDocument(documentId).trim() === text) drafts.keepDocument(documentId, '');
  }
  const action = answerAction({ remarks: remarks(), draft: text, blocks });
  const recorded = /** @type {{ comment?: string } | undefined} */ (await postFeedback(action));
  return { action, comment: recorded?.comment || 'read' };
}
