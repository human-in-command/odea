
import { rebuildState } from './network-pure.js';

export const graph = {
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

/**
 * @typedef {object} NetworkSceneCtx
 * @property {(opts?: unknown) => Promise<void>} loadNetwork
 * @property {() => void} renderNetwork
 * @property {(node: unknown) => void} hlRow
 * @property {(id: number) => void} openOvSheet
 * @property {(sid: number | null | undefined) => void} openOvSessionSheet
 * @property {(what: string) => void} doOpenDrawer
 * @property {(parts: readonly string[] | null | undefined) => void} noteRecentUnread
 */

/** @type {readonly (keyof NetworkSceneCtx)[]} */
const SCENE_CTX_KEYS = [
  'loadNetwork',
  'renderNetwork',
  'hlRow',
  'openOvSheet',
  'openOvSessionSheet',
  'doOpenDrawer',
  'noteRecentUnread',
];

/** @type {NetworkSceneCtx | null} */
let sceneCtx = null;

/**
 * @param {NetworkSceneCtx} next
 */
export function setSceneCtx(next) {
  if (sceneCtx) throw new Error('network scene context already set');
  if (!next || typeof next !== 'object') throw new Error('network scene context required');
  for (const key of SCENE_CTX_KEYS) {
    if (typeof next[key] !== 'function') {
      throw new Error(`network scene context missing ${key}`);
    }
  }
  sceneCtx = next;
}

/** @returns {NetworkSceneCtx} */
export function getSceneCtx() {
  if (!sceneCtx) throw new Error('network scene context not initialized');
  return sceneCtx;
}
