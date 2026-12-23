// @ts-check
/*
 * Odea v2 — the user's interface, project-auto-answers-pure.js: the automatic answer threshold of
 * a project as the sheet of the Projects screen shows and writes it. A project either follows the
 * global threshold ("same") or sets its own. DOM-free; rules are the server's, this only maps
 * the choice to its wire value.
 */

import { THRESHOLDS } from '../for-you/auto-answers-pure.js';

/**
 * The choices of the sheet, in the order they are offered: follow the global threshold, or one of
 * the four values of the closed list.
 */
export const PROJECT_CHOICES = Object.freeze(['same', ...THRESHOLDS]);

/**
 * The choice a project's own threshold shows: "same" when the project follows the global one (the
 * server sends null), else the threshold itself.
 * @param {unknown} threshold the project's own threshold, or null
 * @returns {string}
 */
export function projectChoice(threshold) {
  return typeof threshold === 'string' && THRESHOLDS.includes(threshold) ? threshold : 'same';
}

/**
 * The body of the write for a choice: a null threshold makes the project follow the global one
 * again. Null for a choice outside the list, which the screen never sends.
 * @param {string} choice
 * @returns {{ threshold: string | null } | null}
 */
export function projectRequest(choice) {
  if (choice === 'same') return { threshold: null };
  if (THRESHOLDS.includes(choice)) return { threshold: choice };
  return null;
}
