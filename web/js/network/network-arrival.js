
import { $ } from '../core/core.ts';
import { arrivalPlan, newIds, outOfFrame } from './network-pure.js';
import { signalOutsideFrame } from './network-frame.ts';
import { sceneGraph } from './network-facts.js';

/** @typedef {import('./network-facts.js').ReadWindow} ReadWindow */

// Retained for applyReplayVolumes during timeline replay.
/**
 * @param {{ series?: number[] | null }} o
 * @param {number[] | null | undefined} series
 */
export function linkSerie(o, series) {
  o.series = series || null;
}

// Pin unpinned existing nodes during rebuild so user/filing pins stay untouched.
/**
 * @param {import('./network-facts.js').SceneNode[]} nodes
 * @param {import('./network-facts.js').SceneLink[]} links
 */
export function setArrival(nodes, links) {
  const { mobiles: movable, positions } = arrivalPlan(
    nodes.map((n) => ({ id: n.id, x: /** @type {number} */ (n.x), y: /** @type {number} */ (n.y), z: /** @type {number} */ (n.z), isThread: !!n.fil, repo: n.sess ? (n.sess.repo || null) : null,
      pinned: n.fx !== undefined && n.fx !== null && !sceneGraph().epingles.has(n.id) })),
    // Link key matches graph.links: thread + source (session or human).
    links.map((l) => ({ a: l.source.id, b: l.target.id, key: `t${l.__tid}|${l.source.id}` })),
    { connus: sceneGraph().idsConnus, knownLinks: sceneGraph().lkeysConnus, enCours: sceneGraph().mobiles });
  for (const id of Array.from(sceneGraph().epingles)) if (!sceneGraph().nodes.has(id)) sceneGraph().epingles.delete(id);
  sceneGraph().mobiles = movable;
  for (const n of nodes) {
    const q = positions.get(n.id);
    if (q) { n.x = q.x; n.y = q.y; n.z = q.z; n.vx = n.vy = n.vz = 0; }
    if (movable.has(n.id)) {
      if (sceneGraph().epingles.delete(n.id)) { delete n.fx; delete n.fy; delete n.fz; }
    } else if (n.fx === undefined || n.fx === null) {
      if (!Number.isFinite(n.x)) continue;
      n.fx = n.x; n.fy = n.y; n.fz = n.z;
      n.vx = n.vy = n.vz = 0;
      sceneGraph().epingles.add(n.id);
    }
  }
}

// Drop arrival pins on stop so dragging restores full simulation forces.
export function releaseArrival() {
  for (const id of sceneGraph().epingles) {
    const n = sceneGraph().nodes.get(id);
    if (n) { delete n.fx; delete n.fy; delete n.fz; }
  }
  sceneGraph().epingles.clear();
  sceneGraph().mobiles.clear();
}


// Skip first rebuild (all nodes are new at open) so initial layout does not trigger out-of-frame.
export function followNew(/** @type {import('./network-facts.js').SceneNode[]} */ nodes) {
  const ids = nodes.map((n) => n.id);
  const known = sceneGraph().idsConnus;
  if (known) {
    for (const id of newIds(known, ids)) sceneGraph().nouveaux.add(id);
  }
  sceneGraph().idsConnus = new Set(ids);
  if (sceneGraph().nouveaux.size) {
    clearTimeout(sceneGraph().nouveauxT1); clearTimeout(sceneGraph().nouveauxT2);
    sceneGraph().nouveauxT1 = setTimeout(verifyNew, 1500);
    sceneGraph().nouveauxT2 = setTimeout(verifyNew, 4800); // after the cooldown (4 s)
  }
}

// Check new nodes after settle; never auto-reframe in city, only light the Reframe pill.
export function verifyNew() {
  if (!sceneGraph().G || !sceneGraph().nouveaux.size) { signalOutsideFrame(false); return; }
  const cam = sceneGraph().G.camera(), V = sceneGraph().V;
  const pts = [];
  for (const id of Array.from(sceneGraph().nouveaux)) {
    const n = sceneGraph().nodes.get(id);
    if (!n) { sceneGraph().nouveaux.delete(id); continue; }
    if (!Number.isFinite(n.x) || !Number.isFinite(n.y) || !Number.isFinite(n.z)) continue;
    const p = new V.THREE.Vector3(n.x, n.y, n.z).project(cam);
    pts.push({ x: p.x, y: p.y, z: p.z });
  }
  if (!pts.length) { if (!sceneGraph().nouveaux.size) signalOutsideFrame(false); return; }
  if (!outOfFrame(pts, 0.03)) { sceneGraph().nouveaux.clear(); signalOutsideFrame(false); return; }
  // Never move the camera on its own in city; the pill signals off-screen arrivals.
  signalOutsideFrame(true);
}
