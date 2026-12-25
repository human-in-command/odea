// @ts-check

import { formatPercent } from '../core/formats-pure.js';

// Closed list matching apiv3.CardStakes order.
export const CARD_STAKES = Object.freeze(['none', 'access', 'publication', 'spending', 'deletion', 'max_level', 'other']);

/**
 * @param {number[]|null|undefined} confidences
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
 * @param {string|null|undefined} stakes
 * @returns {string|null}
 */
export function stakesKey(stakes) {
  return typeof stakes === 'string' && CARD_STAKES.includes(stakes) ? `card.stakes.${stakes}` : null;
}
