// @ts-check

import { cardTitle, headerBody, isContent } from '../decks/decks-blocks-pure.js';

/**
 * @typedef {{ id?: string | number, panel?: number | null, type?: string, archived?: boolean,
 *   heading?: unknown, content?: unknown, description?: unknown, caption?: unknown }} AdviceBlock
 */

/**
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
 * @param {AdviceBlock | null | undefined} panel
 * @returns {string}
 */
export function panelQuestion(panel) {
  return panel ? (cardTitle(/** @type {*} */ (panel)) || '') : '';
}

/**
 * @param {AdviceBlock | null | undefined} panel
 * @returns {string}
 */
export function panelAdvice(panel) {
  if (!panel || !cardTitle(/** @type {*} */ (panel))) return '';
  return headerBody(/** @type {*} */ (panel));
}

/**
 * @param {AdviceBlock | null | undefined} panel
 * @param {string | number | null | undefined} [slideBlockId]
 * @returns {string}
 */
export function panelSlideAdvice(panel, slideBlockId) {
  const advice = panelAdvice(panel);
  if (advice) return advice;
  if (panel && slideBlockId != null && panel.id !== slideBlockId && panel.type === 'text' && !panelQuestion(panel)) {
    return String(panel.content || '').trim();
  }
  return '';
}

/**
 * @param {{ rank?: number | null, block?: { caption?: unknown } | null } | null | undefined} p
 * @returns {{ kind: 'caption', text: string } | { kind: 'rank', n: number } | null}
 */
export function remarkSubject(p) {
  const caption = p && p.block && typeof p.block.caption === 'string' ? p.block.caption.trim() : '';
  if (caption) return { kind: 'caption', text: caption };
  if (p && typeof p.rank === 'number' && p.rank > 0) return { kind: 'rank', n: p.rank };
  return null;
}
