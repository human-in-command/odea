// @ts-check

import { THRESHOLDS } from '../for-you/auto-answers-pure.js';

export const PROJECT_CHOICES = Object.freeze(['same', ...THRESHOLDS]);

/**
 * @param {unknown} threshold
 * @returns {string}
 */
export function projectChoice(threshold) {
  return typeof threshold === 'string' && THRESHOLDS.includes(threshold) ? threshold : 'same';
}

/**
 * @param {string} choice
 * @returns {{ threshold: string | null } | null}
 */
export function projectRequest(choice) {
  if (choice === 'same') return { threshold: null };
  if (THRESHOLDS.includes(choice)) return { threshold: choice };
  return null;
}
