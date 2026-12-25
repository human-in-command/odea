
import { getNetworkLayers, threadLiveliness } from './network-view-state.js';
import { hasActiveSharing } from '../threads/share-pure.js';

/**
 * Null for solo users without active sharing UI.
 * @param {Parameters<typeof hasActiveSharing>[0]} ov
 * @returns {ReturnType<typeof getNetworkLayers> | null}
 */
export function activeLayers(ov) {
  return hasActiveSharing(ov) ? getNetworkLayers() : null;
}

/**
 * @param {({ __viv?: number } & Parameters<typeof threadLiveliness>[0]) | null | undefined} t
 * @returns {number}
 */
export function livelinessOf(t) {
  if (!t) return 0;
  return t.__viv !== undefined ? t.__viv : threadLiveliness(t);
}
