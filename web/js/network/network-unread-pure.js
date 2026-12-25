// @ts-check
import { unreadSentence } from '../core/unread-pure.js';

/** @typedef {{ overview: string[], recent: string[] }} NetworkUnreadState */

/** @returns {NetworkUnreadState} */
export function createNetworkUnread() {
  return { overview: [], recent: [] };
}

/** @param {readonly string[] | null | undefined} parts @returns {string[]} */
function normalizeParts(parts) {
  if (!Array.isArray(parts) || !parts.length) return [];
  return parts.filter((p) => typeof p === 'string' && p.length > 0);
}

/** @param {NetworkUnreadState} state @param {'overview' | 'recent'} source @param {readonly string[] | null | undefined} parts @returns {string[]} */
export function updateNetworkUnread(state, source, parts) {
  state[source] = normalizeParts(parts);
  return combinedNetworkUnread(state);
}

/** @param {NetworkUnreadState} state @returns {string[]} */
export function combinedNetworkUnread(state) {
  if (!state.overview.length && !state.recent.length) return [];
  return [...new Set([...state.overview, ...state.recent])];
}

/** @param {NetworkUnreadState} state @param {string | null | undefined} [lang] @returns {string | null} */
export function networkUnreadSentence(state, lang = undefined) {
  return unreadSentence(combinedNetworkUnread(state), lang);
}
