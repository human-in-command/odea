
import { $, h } from '../core/core.ts';
import { drawnHumanThreadCount, drawnSessionThreadCount, drawnThreadCounts } from './network-pure.js';
import { graph } from './network-graph.js';
import { replayCut } from './network-timeline.js';
import { tn } from '../i18n/i18n-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThresholds} UiThresholds */
/** @typedef {import('./network-birth.js').VizEntry} VizEntry */
/**
 * @typedef {{ il: IslandLayout, grp: any, ground: any, built: any, opacities: any, plaque: any, onScreen?: {g: number, d: number, h2: number, b: number}|null, sieveFade?: number, w: number, h: number, perimeter?: undefined }} PlateIsland
 * @typedef {{ repo: string, fade?: number, working?: number, n?: number, members?: string[], [key: string]: any }} IslandLayout
 * @typedef {{ il?: null, grp: any, onScreen?: null, sieveFade?: undefined, plaque?: undefined, w?: undefined, h?: undefined, ground?: undefined, built?: undefined, opacities?: undefined, perimeter?: { showTeams: boolean, showOrg: boolean } }} FloorIsland
 * @typedef {PlateIsland | FloorIsland} Island
 */
/** @typedef {{ update: (counts: Record<string, number>, replaying: boolean) => void }} FilterBar */
/**
 * @typedef {any} ReadWindow
 */
/**
 * @typedef {any} ReadSession
 */

/**
 * @typedef {UiSession & { __then?: { works: boolean, unborn?: boolean }, __inOpenSharedThread?: boolean }} SceneSession
 */

/**
 * @typedef {object} SceneNode
 * @property {string} id
 * @property {number} x
 * @property {number} y
 * @property {number} z
 * @property {number} [vx]
 * @property {number} [vy]
 * @property {number} [vz]
 * @property {number|null} [fx]
 * @property {number|null} [fy]
 * @property {number|null} [fz]
 * @property {SceneSession | null} [sess]
 * @property {boolean} [fil]
 * @property {boolean} [humain]
 * @property {boolean} [invite]
 * @property {boolean} [teammate]
 * @property {boolean} [__inOpenSharedThread]
 * @property {boolean} [__lit]
 * @property {{ x: number, z: number }} [__g5]
 */

/**
 * @typedef {object} SceneLink
 * @property {SceneNode} source
 * @property {SceneNode} target
 * @property {number} [__tid]
 */

/**
 * @typedef {object} SceneGraph
 * @property {Map<string, SceneNode>} nodes
 * @property {Map<string, SceneLink>} links
 * @property {Set<string>} epingles
 * @property {Set<string>} mobiles
 * @property {Set<string>} nouveaux
 * @property {Set<string>|null} idsConnus
 * @property {Set<string>} lkeysConnus
 * @property {number|undefined} nouveauxT1
 * @property {number|undefined} nouveauxT2
 * @property {boolean|undefined} userMoved
 * @property {boolean|undefined} dragging
 * @property {UiThread[]|null} sceneThreads
 * @property {Partial<UiThresholds>|undefined} thr
 * @property {SceneNode|null} hoverNode
 * @property {SceneNode|null|undefined} [hlNode]
 * @property {string|null|undefined} [hoverRepo]
 * @property {number|undefined} [visibleProjects]
 * @property {Array<{ repo: string, cx: number, cy: number, rx: number, ry: number }>|undefined} [lastEllipses]
 * @property {Array<{ handle: string, active?: boolean, thread_id?: number }>|undefined} invites
 * @property {Map<string, HTMLElement>} labels
 * @property {HTMLElement} labelLayer
 * @property {UiSession[]|undefined} sessionsEtiquetees
 * @property {boolean|undefined} updating
 * @property {ReturnType<typeof import('../threads/share-pure.js').collectB2SharingModel> | null | undefined} b2Model
 * @property {HTMLElement|null|undefined} b2OrgEl
 * @property {Array<{ sprite: any, w: number, h: number }>} b2Badges
 * @property {{ grp: any, els: any[], x: number, z: number } | null | undefined} regleG5
 * @property {Array<Island>} iles
 * @property {any} g5
 * @property {Map<string, VizEntry & Record<string, any>>} aviz
 * @property {Map<string, VizEntry & Record<string, any>>} hviz
 * @property {Map<string, VizEntry & Record<string, any>>} tviz
 * @property {FilterBar} filterBar
 * @property {any} G
 * @property {any} V
 * @property {HTMLElement|null|undefined} host
 */
// Cast through unknown because network-graph.js initializes runtime fields lazily.
/**
 * @returns {SceneGraph}
 */
export function sceneGraph() { return /** @type {SceneGraph} */ (/** @type {unknown} */ (graph)); }

let linked = { threads: /** @type {UiThread[]|null} */ (null), isReplay: false, counts: /** @type {Map<string, number>} */ (new Map()) };

/**
 * @param {UiSession} s
 * @returns {any}
 */
export function sessionDrawnThreads(s) {
  const threads = sceneGraph().sceneThreads, isReplay = replayCut() !== null;
  if (!threads || !s?.code) return drawnSessionThreadCount(s, threads, isReplay);
  // Overview poll produces a fresh threads array each time.
  if (linked.threads !== threads || linked.isReplay !== isReplay) linked = { threads, isReplay, counts: drawnThreadCounts(threads, isReplay) };
  return linked.counts.get(s.code) || 0;
}

/**
 * @param {{ handle?: string, threads?: Array<{ thread_id?: number, member?: boolean }> | null }} x
 * @returns {number}
 */
export function humanDrawnThreads(x) {
  return drawnHumanThreadCount(x, sceneGraph().sceneThreads, replayCut() !== null);
}

// Chain key keeps handoff successors on the same node without popping.
/**
 * @param {Pick<UiSession, 'agent_handle' | 'chain' | 'code' | 'session_id'>} s
 * @returns {string}
 */
export function sessKey(s) { return `s:${s.agent_handle}#${s.chain || s.code || s.session_id}`; }

// Include |clos when guest access is revoked so Three.js rebuilds the node dimmed.
/**
 * @param {{ handle: string, invite?: boolean }} x
 * @returns {string}
 */
export function humKey(x) {
  const inv = x && x.invite ? (sceneGraph().invites || []).find((i) => i.handle === x.handle) : null;
  return `h:${x.handle}${inv && !inv.active ? '|clos' : ''}`;
}

/**
 * @param {Pick<UiSession, 'handed_off'>} s
 * @returns {string}
 */
export function relayedText(s) {
  const n = s.handed_off || 0;
  return n ? tn('net.relayed_times', n) : '';
}

/**
 * @returns {number}
 */
export function recentMin() {
  const thr = sceneGraph().thr || {};
  return thr.recent_min != null ? thr.recent_min : 10;
}
