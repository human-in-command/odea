
import { PICK } from './network-city-threads-pure.js';
import { keptName } from './network-tap-pure.js';
import { cityPick } from './network-city-pick.js';
import { $, navigate } from '../core/core.js';
import { NO_REPOSITORY, insideEllipse } from './network-g5-pure.js';
import { getSceneCtx, graph as sharedGraph } from './network-graph.js';
import { plateUnder } from './network-repo-colors.js';
import { hideTip, placeTip, showTipLink, showTipNode } from './network-tips.js';
import { hoverNeighborhood } from '../threads/neighborhood-pure.js';
import { oneProposeForOne } from './network-one-to-one.js';
import { forestNewHolds } from './network-bundle.js';
import { rendered } from './network-renders.js';

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */
/** @import {SceneLink, SceneNode} from '../../../tests/front/types/network-scene.js' */
/**
 * @typedef {{dragging?: boolean, hoverNode: SceneNode|null, hoverLink: SceneLink|null,
 *   hlNode?: SceneNode|null, circuitChoice?: SceneNode|null, nbrs?: Set<string>|null,
 *   hoverRepo?: string|null, lastEllipses?: Array<{ repo: string, cx: number, cy: number, rx: number, ry: number }>,
 *   tidyGlide?: boolean|null, tidyEnded?: number, hoverAt?: {x: number, y: number, node: SceneNode}|null,
 *   nameRead?: ReturnType<typeof keptName>['read'], G: Lib3d, V: {THREE: Lib3d},
 *   host?: HTMLElement|null, nodes: Map<string, SceneNode>, links: Map<string, SceneLink>,
 *   aviz: Map<string, Lib3d>, hviz: Map<string, Lib3d>, tviz: Map<string, Lib3d>,
 *   labels?: Map<string, import('./network-tags.js').TagElement>}} PointerGraph
 */

const RESTED_PX = 2, RESTED_AFTER = 1000;

function restedOn(/** @type {number} */ cx, /** @type {number} */ cy) {
  const at = graph.hoverAt, lately = graph.tidyGlide || performance.now() - (graph.tidyEnded ?? -Infinity) < RESTED_AFTER;
  return lately && at && Math.hypot(cx - at.x, cy - at.y) <= RESTED_PX && graph.nodes.get(at.node.id) === at.node ? at.node : null;
}

const graph = /** @type {PointerGraph} */ (/** @type {unknown} */ (sharedGraph));

export function hoverHighlight(/** @type {SceneNode|null|undefined} */ node) {
  if (!rendered().circuit || !graph.circuitChoice) highlight(node || null);
}

export function onNodeHover(/** @type {SceneNode|null|undefined} */ node) {
  // Skip hover updates mid-drag so panel rows and tooltips do not flicker.
  if (graph.dragging) return;
  graph.hoverNode = node || null;
  hoverHighlight(node);
  getSceneCtx().hlRow(node);
  if (node) showTipNode(node);
  else if (!graph.hoverLink) hideTip();
}

/**
 * @param {number} cx @param {number} cy @param {boolean} finger
 */
function cityTarget(cx, cy, finger) {
  const g = graph, hit = /** @type {any} */ (cityPick(cx, cy, finger));
  // Touch has no hover; return press target directly without sticky label lock.
  if (finger) return hit;
  const kept = keptName(hit, g.nameRead, cx, cy, { named: hit?.kind === PICK.name,
    box: (/** @type {SceneNode} */ node) => /** @type {HTMLElement} */ (g.labels?.get(node.id)).getBoundingClientRect(),
    there: (/** @type {SceneNode} */ node) => g.nodes.get(node.id) === node });
  g.nameRead = kept.read;
  return kept.hit;
}

/**
 * @param {number|null} cx @param {number|null} cy
 */
export function cityHover(cx, cy) {
  if (forestNewHolds()) {
    graph.hoverRepo = null;
    if (graph.hoverNode) onNodeHover(null);
    if (graph.hoverLink) onLinkHover(null);
    hideTip();
    return;
  }
  const g = graph;
  if (!g.G || !g.V || !g.host) return;
  if (cx === null || cy === null) { g.nameRead = null; g.hoverRepo = null; }
  const rested = cx === null || cy === null ? null : restedOn(cx, cy);
  if (rested) {
    if (rested !== g.hoverNode) onNodeHover(rested);
    return;
  }
  const hit = cx === null || cy === null ? null : cityTarget(cx, cy, false);
  const node = hit?.node || null, link = hit?.link || null;
  let hoverRepo = cx !== null && cy !== null ? plateUnder(cx, cy) : null;
  if (!hoverRepo && !node && !link && rendered().circuit && cx !== null && cy !== null && g.lastEllipses?.length) {
    const frame = g.host.getBoundingClientRect();
    const hitEllipse = g.lastEllipses.find((e) => insideEllipse(e, cx - frame.left, cy - frame.top));
    if (hitEllipse && hitEllipse.repo !== NO_REPOSITORY) hoverRepo = hitEllipse.repo;
  }
  g.hoverRepo = hoverRepo;
  g.hoverAt = node?.sess && cx !== null && cy !== null ? { x: cx, y: cy, node } : null;
  if (node !== g.hoverNode) onNodeHover(node);
  if (link !== g.hoverLink) onLinkHover(link);
}

export function onLinkHover(/** @type {SceneLink|null|undefined} */ link) {
  if (graph.dragging) return;
  graph.hoverLink = link || null;
  if (link) showTipLink(link);
  else if (!graph.hoverNode) hideTip();
}

// Mutate material opacities in place instead of G.refresh() to avoid scene flicker.
export function highlight(/** @type {SceneNode|null|undefined} */ n) {
  graph.hlNode = n || null;
  if (!n) graph.circuitChoice = null;
  const see = n ? hoverNeighborhood(n.id, [...graph.links.values()]) : null;
  const counts = see ? see.noeuds : new Set();
  const dim = (/** @type {Lib3d} */ v) => { v.dim = (!!n && !counts.has(v.n.id)) || !!v.n.__absent; return v.dim; };
  for (const v of graph.aviz.values()) dim(v);
  for (const v of graph.hviz.values()) dim(v);
  for (const v of graph.tviz.values()) {
    const d = dim(v);
    v.faces.material.opacity = d ? v.opF * 0.25 : v.opF;
    // Keep diamond faces hidden, matching dressThread.
    v.faces.visible = false;
    v.edges.material.opacity = d ? Math.min(v.opE, 0.18) : v.opE;
  }
  graph.nbrs = n ? counts : null;
  for (const [key, el] of graph.labels || []) {
    const nd = graph.nodes.get(key);
    el.classList.toggle('voisin', !!n && counts.has(key));
    el.classList.toggle('far', !!n && !counts.has(key));
    el.classList.toggle('absent', !n && !!(nd && nd.__absent));
  }
}

/**
 * @param {SceneNode|null|undefined} n @param {boolean} double
 * @param {PointerEvent|null|undefined} ev
 */
export function activateNode(n, double, ev) {
  const finger = !!(ev && ev.pointerType && ev.pointerType !== 'mouse');
  if (!n || !Number.isFinite(n.x)) {
    highlight(null);
    getSceneCtx().hlRow(null);
    if (finger) hideTip();
    return;
  }
  if (n.fil) {
    if (double) { navigate(`/threads/${n.fil.id}`); return; }
    getSceneCtx().openOvSheet(n.fil.id);
  } else if (n.sess && n.sess.agrege) {
    // Aggregated "N ended" balls have no single sheet; open the sessions drawer instead.
    getSceneCtx().doOpenDrawer('sessions');
  } else if (n.sess) {
    if (double) oneProposeForOne(n.sess);
    else getSceneCtx().openOvSessionSheet(n.sess.session_id);
  }
  graph.circuitChoice = rendered().circuit ? n : null;
  highlight(n);
  getSceneCtx().hlRow(n);
  if (finger && ev) { showTipNode(n, true); placeTip(ev.clientX, ev.clientY); }
}

/**
 * Clicking a link resolves to its thread node.
 * @param {number} cx @param {number} cy @param {boolean} finger
 */
export function screenTarget(cx, cy, finger) {
  if (!graph.G || !graph.V || !graph.host) return null;
  const rested = finger ? null : restedOn(cx, cy);
  if (rested) return rested;
  const hit = cityTarget(cx, cy, finger);
  return hit?.node || (hit?.link && graph.nodes.get(hit.link.target.id)) || null;
}
