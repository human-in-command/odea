import { formatPercent } from '../core/formats-pure.ts';

// Closed list matching apiv3.CardStakes order.
export const CARD_STAKES = Object.freeze(['none', 'access', 'publication', 'spending', 'deletion', 'max_level', 'other']);

export function optionConfidenceText(confidences: number[]|null|undefined, index: number, languageCode: string|null|undefined): string|null {
  if (!Array.isArray(confidences)) return null;
  const value = confidences[index];
  if (!Number.isInteger(value) || value < 0 || value > 100) return null;
  return formatPercent(value, 0, languageCode);
}

export function stakesKey(stakes: string|null|undefined): string|null {
  return typeof stakes === 'string' && CARD_STAKES.includes(stakes) ? `card.stakes.${stakes}` : null;
}
