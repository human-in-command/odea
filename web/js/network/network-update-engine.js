
import { fadeInPlace } from './network-birth.js';
import { decide, volumeUpTo } from './network-pure.js';
import { followNew, setArrival } from './network-arrival.js';
import { frameView } from './network-frame.js';
import { graph } from './network-graph.js';
import { highlight } from './network-pointer.js';
import { radiusOf } from './network-sizes.js';
import { rendered } from './network-renders.js';

/** @typedef {import('./network-update-nodes.js').Build} Build */
/** @typedef {import('./network-update-read.js').ContextNote} ContextNote */
/** @typedef {import('./network-view-state.js').NetworkOverview} NetworkOverview */
/** @import {SceneNode, SceneLink} from '../../../tests/front/types/network-scene.js' */
/**
 * @type {import('./network-update-read.js').RebuildGraph}
 */
const g = /** @type {import('./network-update-read.js').RebuildGraph} */ (/** @type {unknown} */ (graph));

/**
 * @typedef {Array<SceneNode & { __vol?: number | null }>} VolumeNodes
 */

/**
 * @typedef {Array<SceneLink & { series?: number[] | null, __vol?: number | null, __absent?: boolean }>} VolumeLinks
 */

/**
 * @param {{ cut?: number | null }} R
 * @param {{ nodes: unknown[], links: unknown[] }} B
 * @returns {boolean}
 */
export function applyReplayVolumes(R, B) {
  const { cut } = R;
  const nodes = /** @type {VolumeNodes} */ (/** @type {unknown} */ (B.nodes));
  const links = /** @type {VolumeLinks} */ (/** @type {unknown} */ (B.links));
  const byNode = new Map();
  for (const l of links) {
    l.__vol = null; l.__absent = false;
    if (cut === null || cut === undefined || l.membre || !l.series) continue;
    l.__vol = volumeUpTo(l.series, cut);
    l.__absent = l.__vol === 0;
    byNode.set(l.source.id, (byNode.get(l.source.id) || 0) + l.__vol);
  }
  let absents = 0;
  for (const n of nodes) {
    n.__vol = null; n.__absent = false;
    if (cut !== null && cut !== undefined && n.fil && n.fil.series) n.__vol = volumeUpTo(n.fil.series, cut);
    else if (cut !== null && cut !== undefined && byNode.has(n.id)) n.__vol = byNode.get(n.id);
    n.__absent = n.__vol === 0;
    if (n.__absent) absents += 1;
    const v = g.aviz.get(n.id) || g.hviz.get(n.id) || g.tviz.get(n.id);
    if (v) v.base = radiusOf(n);
  }
  const fadeAgain = absents > 0 || g.absents > 0;
  g.absents = absents;
  return fadeAgain;
}

/**
 * @param {Build} B
 */
export function forgetDeparted(B) {
  const { nodes, lkeys } = B;
  const seenOnes = new Set(nodes.map((n) => n.id));
  if (rendered().city && g.G) g.aviz.forEach((v, key) => {
    if (!seenOnes.has(key)) fadeInPlace(g.G.scene(), v.grp);
  });
  for (const key of Array.from(g.nodes.keys())) if (!seenOnes.has(key)) g.nodes.delete(key);
  if (g.hlNode && !g.nodes.has(g.hlNode.id)) highlight(null);
  for (const lkey of Array.from(g.links.keys())) if (!lkeys.has(lkey)) g.links.delete(lkey);
  for (const key of Array.from(g.tviz.keys())) if (!seenOnes.has(key)) g.tviz.delete(key);
  for (const key of Array.from(g.aviz.keys())) if (!seenOnes.has(key)) g.aviz.delete(key);
  for (const key of Array.from(g.hviz.keys())) if (!seenOnes.has(key)) g.hviz.delete(key);
}

/**
 * @param {{ ov: NetworkOverview }} R
 * @param {Build} B
 * @param {ContextNote} C
 */
export function restartEngine(R, B, C) {
  const { ov } = R;
  const { nodes, links, sig, lkeys } = B;
  const { contextChanged, resetLayout } = C;
  // Reheat only on topology change so volume/color refreshes never shake existing positions.
  const fingerprint = sig.sort().join('|');
  const nodesSig = nodes.map((n) => n.id).sort().join('|');
  // Defer rebuild mid-drag without consuming nodesSig or periodChanged.
  const d = decide(g.decision, { signature: fingerprint, nodesSig, glissement: !!g.dragging,
    framed: !!g.framed, periodChanged: resetLayout });
  g.decision = d.state;
  g.differe = !d.reconstruire && !!g.dragging && (fingerprint !== g.sig || contextChanged);
  g.dernierOv = ov;
  if (d.reconstruire) {
    g.sig = fingerprint;
    const discreet = !d.period && g.framed && !!g.idsConnus && !rendered().g5;
    if (discreet) setArrival(nodes, links);
    g.lkeysConnus = new Set(lkeys);
    followNew(nodes);
    g.G.graphData({ nodes, links });
    g.donneesNeuves = true;
    // Frame once after the 4 s initial cooldown; later newcomers only reframe via verifyNew.
    clearTimeout(g.fitT);
    if (!g.framed) {
      g.fitT = setTimeout(() => {
        if (g.framed) return;
        frameView();
        g.cadrageProvisoire = true;
      }, 3200);
    }
    // City camera stays anchored; only period changes reframe automatically.
    if (d.recadrer && !discreet && !contextChanged && (d.period || !rendered().city)) frameView(false, 400);
  }
  return d;
}
