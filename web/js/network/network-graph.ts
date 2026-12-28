import { rebuildState } from './network-pure.js';
import type { NetworkGraph, NetworkSceneCtx } from '../../../tests/front/types/network-scene.js';

export type { NetworkGraph, NetworkSceneCtx };

export const graph: NetworkGraph = {
  ok: null,
  G: null, V: null, geo: null, octaEdges: null, boucle: null,
  // Keys: "s:<handle>#<code>" (first code of handoff chain), "t:<id>", "h:<handle>".
  nodes: new Map(),
  links: new Map(),
  aviz: new Map(),
  hviz: new Map(),
  tviz: new Map(),
  byCode: new Map(),
  byHum: new Map(),
  hoverNode: null, hoverLink: null,
  rotT: null,
  thr: null,
  // Max volume across sessions and threads, excluding humans and aggregated balls.
  nmax: 1,
  longue: false,
  permanentes: null,
  decision: rebuildState(),
  differe: false,
  dernierOv: null,
  idsConnus: null,
  nouveaux: new Set(),
  lkeysConnus: new Set(),
  epingles: new Set(),
  mobiles: new Set(),
};

const SCENE_CTX_KEYS: readonly (keyof NetworkSceneCtx)[] = [
  'loadNetwork',
  'renderNetwork',
  'hlRow',
  'openOvSheet',
  'openOvSessionSheet',
  'doOpenDrawer',
  'noteRecentUnread',
];

let sceneCtx: NetworkSceneCtx | null = null;

export function setSceneCtx(next: NetworkSceneCtx): void {
  if (sceneCtx) throw new Error('network scene context already set');
  if (!next || typeof next !== 'object') throw new Error('network scene context required');
  for (const key of SCENE_CTX_KEYS) {
    if (typeof next[key] !== 'function') {
      throw new Error(`network scene context missing ${key}`);
    }
  }
  sceneCtx = next;
}

export function getSceneCtx(): NetworkSceneCtx {
  if (!sceneCtx) throw new Error('network scene context not initialized');
  return sceneCtx;
}
