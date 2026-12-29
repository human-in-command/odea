import { getNetworkLayers, threadLiveliness } from './network-view-state.ts';
import { hasActiveSharing } from '../threads/share-pure.ts';

// Null for solo users without active sharing UI.
export function activeLayers(ov: Parameters<typeof hasActiveSharing>[0]): ReturnType<typeof getNetworkLayers> | null {
  return hasActiveSharing(ov) ? getNetworkLayers() : null;
}

export function livelinessOf(t: ({ __viv?: number } & Parameters<typeof threadLiveliness>[0]) | null | undefined): number {
  if (!t) return 0;
  return t.__viv !== undefined ? t.__viv : threadLiveliness(t);
}
