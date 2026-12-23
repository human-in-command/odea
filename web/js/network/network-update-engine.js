/*
 * Odea v2 — the user's interface, network-update-engine.js:
 * the end of a Network scene rebuild: replay volumes, what left, the degree of each node, and
 * the decision to restart the engine (graph data, arrival, opening framing).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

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
 * The scene graph typed for the rebuild (`RebuildGraph`, network-update-read.js): the same
 * object as `graph` (network-graph.js), no copy; the double cast follows `sceneGraph()`
 * (network-facts.js).
 * @type {import('./network-update-read.js').RebuildGraph}
 */
const g = /** @type {import('./network-update-read.js').RebuildGraph} */ (/** @type {unknown} */ (graph));

/**
 * The nodes of a build as the replay volumes read them: `SceneNode`
 * (tests/front/types/network-scene.js) with `__vol`, the volume up to the slice (written
 * below). The build's own type (network-update-nodes.js) types `fil` as a boolean flag while
 * its writer stores the thread record there, which `n.fil.series` reads; the cast goes
 * through `unknown` for that field, the array is the same.
 * @typedef {Array<SceneNode & { __vol?: number | null }>} VolumeNodes
 */

/**
 * The lines of a build as the replay volumes read them: `SceneLink`
 * (tests/front/types/network-scene.js) with the marks of the replay (written below and by
 * network-update-nodes.js). Same double-cast reason as `VolumeNodes`.
 * @typedef {Array<SceneLink & { series?: number[] | null, __vol?: number | null, __absent?: boolean }>} VolumeLinks
 */

/**
 * During a replay each line and thread take their volume up to the slice; returns `fadeAgain`.
 * @param {{ cut?: number | null }} R the read, with its replay slice (`cut`, network-update.js)
 * @param {{ nodes: unknown[], links: unknown[] }} B the build (its arrays, cast to what the volumes read)
 * @returns {boolean}
 */
export function applyReplayVolumes(R, B) {
  const { cut } = R;
  const nodes = /** @type {VolumeNodes} */ (/** @type {unknown} */ (B.nodes));
  const links = /** @type {VolumeLinks} */ (/** @type {unknown} */ (B.links));
  // during a replay, each line carrying its series, session or human, and each thread take
  // their volume up to the chosen slice; what has not spoken over the period dims. Session
  // states (listening, busy) stay those of now.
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
 * The departed: nodes, links, labels.
 * @param {Build} B
 */
export function forgetDeparted(B) {
  const { nodes, lkeys } = B;
  // The departed: nodes, links, labels. Cleanup stays symmetric.
  const seenOnes = new Set(nodes.map((n) => n.id));
  // in the city a session that leaves fades where it stood, while its neighbors move up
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
 * The degree of each node (its links).
 * @param {Build} B
 */
export function countDegrees(B) {
  const { links } = B;
  // The degree of each node (its links): a session of no thread of the period is isolated:
  // the pull force keeps it near the graph, otherwise it stretches framing and shrinks
  // everything (seen in production).
}

/**
 * Restart the engine if the topology changed; returns the decision `d`.
 * @param {{ ov: NetworkOverview }} R the read
 * @param {Build} B
 * @param {ContextNote} C
 */
export function restartEngine(R, B, C) {
  const { ov } = R;
  const { nodes, links, sig, lkeys } = B;
  const { contextChanged, resetLayout } = C;
  // The engine only restarts if topology changed (sessions, threads, participations):
  // volumes, colors and labels update without touching positions: a refresh without a new
  // node shakes nothing, the graph stays exactly there (production: it used to leave).
  const fingerprint = sig.sort().join('|');
  const nodesSig = nodes.map((n) => n.id).sort().join('|');
  // A drag gesture in progress: the rebuild is deferred (objects recreated mid-gesture would
  // break its completion in the library); the gesture end replays it, without having
  // consumed the node signature or period change.
  const d = decide(g.decision, { signature: fingerprint, nodesSig, glissement: !!g.dragging,
    framed: !!g.framed, periodChanged: resetLayout });
  g.decision = d.etat;
  g.differe = !d.reconstruire && !!g.dragging && (fingerprint !== g.sig || contextChanged);
  g.dernierOv = ov;
  if (d.reconstruire) {
    g.sig = fingerprint;
    // outside opening, period change and Islands, an arrival or departure only moves what
    // must move (`setArrival`).
    const discreet = !d.periode && g.framed && !!g.idsConnus && !rendered().g5;
    if (discreet) setArrival(nodes, links);
    g.lkeysConnus = new Set(lkeys);
    followNew(nodes);
    g.G.graphData({ nodes, links });
    g.donneesNeuves = true;   // the engine restarts by itself (`setG5`)
    // Opening framing, only once: when the simulation (4 s cooldown) has finished spreading
    // the graph. Then nothing automatic outside period change: a newcomer out of frame
    // reframes alone (`verifyNew`), not at each arrival.
    clearTimeout(g.fitT);
    if (!g.framed) {
      g.fitT = setTimeout(() => {
        if (g.framed) return;
        frameView();
        g.cadrageProvisoire = true; // redone when the simulation stops
      }, 3200);
    }
    // in the city the camera never moves on its own: only a change of period frames it again
    if (d.recadrer && !discreet && !contextChanged && (d.periode || !rendered().city)) frameView(false, 400);
  }
  return d;
}
