// @ts-check
/*
 * Odea v2 — for-you-deck-pure.js: the decks of "For You" that wait for the human with a
 * question: which ones they are, their place in the pile of decisions, and what their card
 * shows of the document it opens.
 *
 * Pure logic: neither DOM nor network.
 */

import { asksDecision, isContent, isSection, sections } from '../decks/decks-blocks-pure.js';
import { attachmentKind } from '../decks/decks-attachments-pure.js';
import { isReading } from '../documents/all-documents-basics-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiDeckInboxItemJSON} Deck */

export const DECK_PANELS_SHOWN = 12;
export const DECK_THUMBS_SHOWN = 9;
/** @typedef {import('../decks/decks-blocks-pure.js').DeckBlock} DeckBlock */

/**
 * A deck in the pile. It stands beside the questions, so it carries the fields the pile
 * sorts and places them by; its `request_id` is negative, never that of a request.
 * @typedef {{ request_id: number, created_at: string, thread_id: number, thread_subject: string, deck: Deck }} DeckEntry
 */

/**
 * The deck waits for the human's choices: it is a decision of the pile (the server's rule).
 * @param {Deck} d
 * @returns {boolean}
 */
export function asksHuman(d) { return d.turn === 'human'; }

/** @param {object | null | undefined} read the "For You" read, or what a screen holds of it */
const decksOf = (read) => /** @type {{ decks?: Deck[] | null }} */ (read || {}).decks || [];

/**
 * The decks of the pile, as entries; their age is that of the delivery. The answer is given
 * in the document, so the pile drops one only when the server no longer waits.
 * @param {object | null | undefined} read
 * @returns {DeckEntry[]}
 */
export function deckEntries(read) {
  return decksOf(read).filter(asksHuman)
    .map((d) => ({ request_id: -d.id, created_at: d.ready_at || d.created_at,
      thread_id: d.thread_id, thread_subject: d.thread_subject, deck: d }));
}

/**
 * The decks that keep their own card, outside the pile: those not waiting for a choice.
 * @param {object | null | undefined} read
 * @returns {Deck[]}
 */
export function plainDecks(read) { return decksOf(read).filter((d) => !asksHuman(d)); }

/**
 * The label of what the card opens: the reading rule of the documents lists, the same
 * everywhere.
 * @param {Deck} d
 * @returns {string} an i18n key
 */
export function deckKindKey(d) { return isReading(d.nature) ? 'docs.w_doc_Nom' : 'pt.deck_pill'; }

/**
 * The first image of the document, as the server announces it for its previews.
 * @param {Deck} d
 * @returns {number | null} an attachment id, or null when the document has none
 */
export function deckCoverId(d) {
  const ids = d.preview_attachment_ids;
  return Array.isArray(ids) && Number.isInteger(ids[0]) && /** @type {number} */ (ids[0]) > 0
    ? /** @type {number} */ (ids[0]) : null;
}

/** @param {DeckBlock} b */
export const opensPanel = (b) => isSection(b) && !b.archived;

/** The blocks the panels are read from: chapter headings are not panels. */
/** @param {DeckBlock[] | null | undefined} blocks @returns {DeckBlock[]} */
const panelBlocks = (blocks) => (blocks || []).filter((b) => !(b && b.heading_only));

/**
 * How many panels the document lays its blocks on.
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {number}
 */
export function deckBoardCount(blocks) { return sections(panelBlocks(blocks), opensPanel).length; }

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {Map<number, { panel: number, caption: string }>} panel number and caption of each image, by attachment id
 */
export function deckImageMarks(blocks) {
  const read = panelBlocks(blocks);
  const groups = sections(read, opensPanel);
  const numbers = new Map();
  groups.forEach((g, i) => { if (g.head) numbers.set(g.head.id, i + 1); });
  const marks = new Map();
  const put = (/** @type {DeckBlock} */ b, /** @type {number} */ panel) => {
    if (attachmentKind(b) === 'image' && !marks.has(/** @type {any} */ (b.attachment).id)) {
      marks.set(/** @type {any} */ (b.attachment).id, { panel, caption: (b.caption || '').trim() });
    }
  };
  groups.forEach((g, i) => g.blocks.forEach((b) => put(b, i + 1)));
  for (const b of read) if (isContent(b) && numbers.has(/** @type {number} */ (b.panel))) put(b, /** @type {number} */ (numbers.get(/** @type {number} */ (b.panel))));
  return marks;
}

/**
 * @param {number[]} ids
 * @returns {{ ids: number[], more: number }} the images the card shows, and how many are left
 */
export function thumbWindow(ids) {
  return ids.length > DECK_THUMBS_SHOWN
    ? { ids: ids.slice(0, DECK_THUMBS_SHOWN - 1), more: ids.length - (DECK_THUMBS_SHOWN - 1) }
    : { ids, more: 0 };
}

/**
 * @param {Deck} d
 * @returns {number[]} the images the server announces for the card's previews
 */
export function deckPreviewIds(d) {
  return Array.isArray(d.preview_attachment_ids) ? d.preview_attachment_ids.filter((id) => Number.isInteger(id) && id > 0) : [];
}

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {number[]} the ids of the live images of the document, in order, without repeats
 */
export function deckBlockImageIds(blocks) {
  /** @type {number[]} */
  const ids = [];
  for (const b of blocks || []) {
    const id = attachmentKind(b) === 'image' ? /** @type {any} */ (b).attachment.id : null;
    if (id != null && !ids.includes(id)) ids.push(id);
  }
  return ids;
}

/**
 * @param {Deck} d
 * @returns {string} the start of the document, as the server gives it
 */
export function deckExcerpt(d) { return typeof d.excerpt === 'string' ? d.excerpt.trim() : ''; }

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {{ panels: { title: string, choices: number }[], more: number }}
 */
export function deckPanels(blocks) {
  const all = sections(panelBlocks(blocks), opensPanel).map((s) => ({ title: s.title, choices: s.blocks.filter(asksDecision).length }));
  return all.length > DECK_PANELS_SHOWN
    ? { panels: all.slice(0, DECK_PANELS_SHOWN), more: all.length - DECK_PANELS_SHOWN }
    : { panels: all, more: 0 };
}

/**
 * What a card shows of its deck: what may change its drawing without a new read.
 * @param {Deck} d
 * @returns {string}
 */
export function deckSignature(d) {
  return JSON.stringify([d.id, d.thread_id, d.title, d.round, d.ready_at, d.decisions, d.author, d.thread_subject]);
}
