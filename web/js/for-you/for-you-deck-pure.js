// @ts-check
/*
 * Odea v2 — for-you-deck-pure.js: the decks of "For You" that wait for the human with a
 * question: which ones they are, their place in the pile of decisions, what their card
 * offers, and what makes a card stale.
 *
 * Pure logic: neither DOM nor network.
 */

import { isCard } from '../decks/decks-blocks-pure.js';
import { blockChoices } from '../decks/decks-choices-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiDeckInboxItemJSON} Deck */
/** @typedef {import('../decks/decks-blocks-pure.js').DeckBlock} DeckBlock */

/**
 * A deck in the pile. It stands beside the questions, so it carries the fields the pile
 * sorts and places them by; its `request_id` is negative, never that of a request.
 * @typedef {{ request_id: number, created_at: string, thread_id: number, thread_subject: string, deck: Deck }} DeckEntry
 */

/**
 * The deck waits for the human and asks its question: it is a decision of the pile.
 * @param {Deck} d
 * @returns {boolean}
 */
export function asksHuman(d) { return d.turn === 'human' && !!(d.question || '').trim(); }

/**
 * What "answered here" is remembered by: the delivery, so a next round shows again.
 * @param {Deck} d
 * @returns {string}
 */
export function deckDoneKey(d) { return `d${d.id}@${d.ready_at || ''}`; }

/** @param {object | null | undefined} read the "For You" read, or what a screen holds of it */
const decksOf = (read) => /** @type {{ decks?: Deck[] | null }} */ (read || {}).decks || [];

/**
 * The decks of the pile not answered here, as entries; their age is that of the delivery.
 * @param {object | null | undefined} read
 * @param {{ has(key: string): boolean }} [done]
 * @returns {DeckEntry[]}
 */
export function deckEntries(read, done) {
  return decksOf(read).filter((d) => asksHuman(d) && !(done && done.has(deckDoneKey(d))))
    .map((d) => ({ request_id: -d.id, created_at: d.ready_at || d.created_at,
      thread_id: d.thread_id, thread_subject: d.thread_subject, deck: d }));
}

/**
 * The decks that keep their own card, outside the pile: those without a question.
 * @param {object | null | undefined} read
 * @returns {Deck[]}
 */
export function plainDecks(read) { return decksOf(read).filter((d) => !asksHuman(d)); }

/**
 * A deck of one decision is answered on its card; several are answered in the document.
 * @param {Deck} d
 * @returns {'answer' | 'open'}
 */
export function deckCardMode(d) { return d.decisions === 1 ? 'answer' : 'open'; }

/**
 * The panel that asks the decision of a deck of one, the same rule as the server's count.
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @returns {DeckBlock | null}
 */
export function decisionBlock(blocks) {
  return (blocks || []).find((b) => isCard(b) && b.panel == null && blockChoices(b).length > 0) || null;
}

/**
 * What a card shows of its deck. A choice set on the card moves neither: the node stays,
 * with the text typed in it.
 * @param {Deck} d
 * @returns {string}
 */
export function deckSignature(d) {
  return JSON.stringify([d.id, d.thread_id, d.question, d.round, d.ready_at, d.decisions, d.author, d.thread_subject]);
}
