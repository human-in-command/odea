// @ts-check
/*
 * Odea v2 — viewer-advice-pure.js: what the full-screen panel of a review deck says about the
 * image shown: the panel that holds its block, the question and the advice of that panel, the
 * subject of a remark. The choices and their recommended one are read by the caller, with
 * `recommendedKey` (decks-answer-pure.js): no second rule here.
 *
 * Pure logic: neither DOM nor network.
 */

import { cardTitle, headerBody, isContent } from '../decks/decks-blocks-pure.js';

/**
 * A block of the deck as the viewer reads it (only the fields used here).
 * @typedef {{ id?: string | number, panel?: number | null, type?: string, archived?: boolean,
 *   heading?: unknown, content?: unknown, description?: unknown, caption?: unknown }} AdviceBlock
 */

/**
 * The panel a block belongs to: its own panel for a content of a panel, the block itself for a
 * panel (or a block outside any panel); null when the block is not in the list.
 * @param {AdviceBlock[] | null | undefined} blocks
 * @param {string | number | null | undefined} bid
 * @returns {AdviceBlock | null}
 */
export function panelOfBlock(blocks, bid) {
  if (!Array.isArray(blocks) || bid === null || bid === undefined) return null;
  const b = blocks.find((x) => !!x && x.id === bid);
  if (!b) return null;
  if (!isContent(/** @type {*} */ (b))) return b;
  const panel = /** @type {AdviceBlock} */ (b);
  return blocks.find((x) => !!x && x.id === panel.panel) || null;
}

/**
 * The question of a panel: the title of its heading, or '' (a panel without a title shows no
 * line).
 * @param {AdviceBlock | null | undefined} panel
 * @returns {string}
 */
export function panelQuestion(panel) {
  return panel ? (cardTitle(/** @type {*} */ (panel)) || '') : '';
}

/**
 * The advice of a panel: what its text says after the title. A panel without a title has no
 * advice either (its text is not shown twice).
 * @param {AdviceBlock | null | undefined} panel
 * @returns {string}
 */
export function panelAdvice(panel) {
  if (!panel || !cardTitle(/** @type {*} */ (panel))) return '';
  return headerBody(/** @type {*} */ (panel));
}

/**
 * What a remark is about: the caption of the image when it has one, else the rank of its panel
 * in the deck. Null when neither is known.
 * @param {{ rank?: number | null, block?: { caption?: unknown } | null } | null | undefined} p
 * @returns {{ kind: 'caption', text: string } | { kind: 'rank', n: number } | null}
 */
export function remarkSubject(p) {
  const caption = p && p.block && typeof p.block.caption === 'string' ? p.block.caption.trim() : '';
  if (caption) return { kind: 'caption', text: caption };
  if (p && typeof p.rank === 'number' && p.rank > 0) return { kind: 'rank', n: p.rank };
  return null;
}
