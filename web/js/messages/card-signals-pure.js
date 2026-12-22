// @ts-check
/*
 * Odea v2 — the user's interface, card-signals-pure.js:
 * what an agent declares on a card next to its options: the confidence of each option, an
 * integer from 0 to 100 in option order, and the declared stakes, a value of a closed list.
 * Pure: no DOM, no browser global. A card that carries neither figure displays nothing new.
 */

import { formatPercent } from '../core/formats-pure.js';

/** The closed list of stakes (`apiv3.CardStakes`), in the order the screens know them. */
export const CARD_STAKES = Object.freeze(['none', 'access', 'publication', 'spending', 'deletion', 'max_level', 'other']);

/**
 * Percentage text of option `index` ("62 %" in FR, "62%" in EN), or null when the card
 * carries no valid figure for it.
 * @param {number[]|null|undefined} confidences one integer 0-100 per option, in option order
 * @param {number} index
 * @param {string|null|undefined} languageCode
 * @returns {string|null}
 */
export function optionConfidenceText(confidences, index, languageCode) {
  if (!Array.isArray(confidences)) return null;
  const value = confidences[index];
  if (!Number.isInteger(value) || value < 0 || value > 100) return null;
  return formatPercent(value, 0, languageCode);
}

/**
 * Text key of the declared stakes ("card.stakes.access"), or null when the card declares
 * none or a value outside the closed list.
 * @param {string|null|undefined} stakes
 * @returns {string|null}
 */
export function stakesKey(stakes) {
  return typeof stakes === 'string' && CARD_STAKES.includes(stakes) ? `card.stakes.${stakes}` : null;
}
