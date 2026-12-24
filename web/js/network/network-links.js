/*
 * Odea v2 — the user's interface, network-links.js:
 * the liveliness of a thread as the Network view reads it, and the active layers of sharing.
 * The lines of the library are not drawn here: the library is told to hide them.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { getNetworkLayers, threadLiveliness } from './network-view-state.js';
import { hasActiveSharing } from '../threads/share-pure.js';

/** Active Network layer toggles when sharing is active; null for solo users (no sharing UI). */
export function activeLayers(ov) {
  return hasActiveSharing(ov) ? getNetworkLayers() : null;
}

/**
 * The liveliness of a scene thread, computed at each update (`updateGraph`): the diamond,
 * its lines and the legend read the same.
 */
export function livelinessOf(t) {
  if (!t) return 0;
  return t.__viv !== undefined ? t.__viv : threadLiveliness(t);
}
