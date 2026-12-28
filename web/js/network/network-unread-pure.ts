import { unreadSentence } from '../core/unread-pure.ts';


export type NetworkUnreadState = { overview: string[]; recent: string[] };

export function createNetworkUnread(): NetworkUnreadState {
  return { overview: [], recent: [] };
}

function normalizeParts(parts: readonly string[] | null | undefined): string[] {
  if (!Array.isArray(parts) || !parts.length) return [];
  return parts.filter((p) => typeof p === 'string' && p.length > 0);
}

export function updateNetworkUnread(state: NetworkUnreadState, source: 'overview' | 'recent', parts: readonly string[] | null | undefined): string[] {
  state[source] = normalizeParts(parts);
  return combinedNetworkUnread(state);
}

export function combinedNetworkUnread(state: NetworkUnreadState): string[] {
  if (!state.overview.length && !state.recent.length) return [];
  return [...new Set([...state.overview, ...state.recent])];
}

export function networkUnreadSentence(state: NetworkUnreadState, lang: string | null | undefined = undefined): string | null {
  return unreadSentence(combinedNetworkUnread(state), lang);
}
