/*
 * Odea v2 — the user's interface, network-pointer.js:
 * what the pointer does in the Network view: hover of a node or a line, the highlight of a
 * node and its neighbours, click and double click, and the finger target on a phone. Owner of
 * the hover state (`graph.hoverNode`, `graph.hoverLink`, `graph.nbrs`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { PICK } from './network-city-threads-pure.js';
import { keptName } from './network-tap-pure.js';
import { cityPick } from './network-city-pick.js';
import { $, navigate } from '../core/core.js';
import { getSceneCtx, graph as sharedGraph } from './network-graph.js';
import { hideTip, placeTip, showTipLink, showTipNode } from './network-tips.js';
import { hoverNeighborhood } from '../threads/neighborhood-pure.js';
import { oneProposeForOne } from './network-one-to-one.js';
import { rendered } from './network-renders.js';

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */
/** @import {SceneLink, SceneNode} from '../../../tests/front/types/network-scene.js' */
/**
 * What the pointer reads and writes in the scene state. `aviz`, `hviz` and `tviz` hold the 3D
 * objects of the nodes, from the untyped vendored bundle.
 * @typedef {{dragging?: boolean, hoverNode: SceneNode|null, hoverLink: SceneLink|null,
 *   hlNode?: SceneNode|null, circuitChoice?: SceneNode|null, nbrs?: Set<string>|null,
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

// `network-graph.js` starts `G` and `V` at `null` and does not declare the hover state
const graph = /** @type {PointerGraph} */ (/** @type {unknown} */ (sharedGraph));

export function hoverHighlight(/** @type {SceneNode|null|undefined} */ node) {
  if (!rendered().circuit || !graph.circuitChoice) highlight(node || null);
}

export function onNodeHover(/** @type {SceneNode|null|undefined} */ node) {
  if (graph.dragging) return; // mid-drag: neither hover nor refresh
  graph.hoverNode = node || null;
  hoverHighlight(node);
  getSceneCtx().hlRow(node); // shared hover: the matching panel line lights up
  if (node) showTipNode(node);
  else if (!graph.hoverLink) hideTip();
}

/**
 * What lies under the pointer in the city, a name read staying the target (`keptName`). A
 * finger does not hover: it takes what it touches.
 *
 * @param {number} cx @param {number} cy @param {boolean} finger
 */
function cityTarget(cx, cy, finger) {
  // `any`: the hit of `cityPick`, whose node and link are the open objects of the city
  const g = graph, hit = /** @type {any} */ (cityPick(cx, cy, finger));
  if (finger) return hit;
  const kept = keptName(hit, g.nameRead, cx, cy, { named: hit?.kind === PICK.name,
    // a name under the pointer has its label
    box: (/** @type {SceneNode} */ node) => /** @type {HTMLElement} */ (g.labels?.get(node.id)).getBoundingClientRect(),
    there: (/** @type {SceneNode} */ node) => g.nodes.get(node.id) === node });
  g.nameRead = kept.read;
  return kept.hit;
}

/**
 * The hover of the city, on screen: a column before anything, then a ring, a name, a line;
 * null coordinates when the pointer leaves.
 *
 * @param {number|null} cx @param {number|null} cy
 */
export function cityHover(cx, cy) {
  const g = graph;
  if (!g.G || !g.V || !g.host) return;
  if (cx === null || cy === null) g.nameRead = null;
  const rested = cx === null || cy === null ? null : restedOn(cx, cy);
  if (rested) {
    if (rested !== g.hoverNode) onNodeHover(rested);
    return;
  }
  const hit = cx === null || cy === null ? null : cityTarget(cx, cy, false);
  const node = hit?.node || null, link = hit?.link || null;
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

/**
 * The neighborhood comes to the foreground, the rest fades (node materials, link colors
 * re-evaluated by refresh()). Thread edges read their state opacity in dressThread. Hovering
 * a thread: its participants stay lit: the hub reads with them. Hovering a session: its
 * threads and their other participants.
 */
export function highlight(/** @type {SceneNode|null|undefined} */ n) {
  // no more G.refresh() at each hover: it rebuilt all lines (and particles) and made the
  // scene blink. Line materials are swapped in place; labels only keep the neighborhood.
  graph.hlNode = n || null;
  if (!n) graph.circuitChoice = null;
  // a session or human also lights the other participants of their threads
  // (neighborhood-pure.js); a thread, as before.
  const see = n ? hoverNeighborhood(n.id, [...graph.links.values()]) : null;
  const counts = see ? see.noeuds : new Set();
  const dim = (/** @type {Lib3d} */ v) => { v.dim = (!!n && !counts.has(v.n.id)) || !!v.n.__absent; return v.dim; };
  // Sessions and humans: `breathe` repaints them each frame according to v.dim and the
  // chosen rendering.
  for (const v of graph.aviz.values()) dim(v);
  for (const v of graph.hviz.values()) dim(v);
  for (const v of graph.tviz.values()) {
    const d = dim(v);
    v.faces.material.opacity = d ? v.opF * 0.25 : v.opF;
    // like `dressThread`, neither view shows the diamond faces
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
 * A click on a thread: its sheet replaces the right panel (the graph stays manipulable); a
 * double click (or the sheet button) opens the thread. A click on a ball highlights its
 * threads and lines (highlight) and opens its sheet on the right, with the actions menu; its
 * double click opens a thread with THAT session (before: the whole agent). With a finger,
 * the click also shows the tooltip: there is no hover. A click in empty space turns off the
 * highlight.
 */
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
    // a "N ended" ball has no sheet; the click opens the list of the period sessions, where
    // each has its own.
    getSceneCtx().doOpenDrawer('sessions');
  } else if (n.sess) {
    // the click opens the session sheet on the right (information and "⋯" actions menu); the
    // double click keeps the 1:1.
    if (double) oneProposeForOne(n.sess);
    else getSceneCtx().openOvSessionSheet(n.sess.session_id);
  }
  graph.circuitChoice = rendered().circuit ? n : null;
  highlight(n);
  getSceneCtx().hlRow(n);
  // a finger gesture has its event
  if (finger && ev) { showTipNode(n, true); placeTip(ev.clientX, ev.clientY); }
}

/**
 * The target of a gesture on screen: what the city picks under the pointer. A line stands for
 * its thread: a click opens its sheet, a double click the thread.
 *
 * @param {number} cx @param {number} cy @param {boolean} finger
 */
export function screenTarget(cx, cy, finger) {
  if (!graph.G || !graph.V || !graph.host) return null;
  const rested = finger ? null : restedOn(cx, cy);
  if (rested) return rested;
  const hit = cityTarget(cx, cy, finger);
  return hit?.node || (hit?.link && graph.nodes.get(hit.link.target.id)) || null;
}
