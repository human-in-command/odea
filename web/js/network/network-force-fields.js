/*
 * Odea v2 — the user's interface, network-force-fields.js:
 * the one force of the Network scene: every node is pinned and slides toward its layout place.
 * Stateless: the force keeps its own nodes.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { graph } from './network-graph.js';

/**
 * @typedef {((alpha?: number) => void) & { initialize?: (nodes: any[]) => void, nodes?: any[] }} D3Force
 * @typedef {D3Force & { t?: number }} D3TimedForce
 */

/** The force `g5`: each node slides toward its layout place, by the clock. */
function g5Force() {
  // each node slides toward its layout place, by the clock (about half a second, whatever
  // the frame rate); `finishG5` places it exactly on stop.
  const g5 = /** @type {D3TimedForce} */ (() => {
    const t = performance.now(), dt = Math.min(250, Math.max(0, t - (g5.t || t)));
    g5.t = t;
    const k = 1 - Math.exp(-dt / 180);
    for (const n of g5.nodes || []) {
      const c = n.__g5;
      if (!c || !Number.isFinite(n.fx)) continue;
      n.fx += (c.x - n.fx) * k; n.fy += (c.y - n.fy) * k; n.fz += (c.z - n.fz) * k;
    }
  });
  g5.initialize = (nodes) => { g5.nodes = nodes; g5.t = performance.now(); };
  return g5;
}

/**
 * Set the forces of the force graph `G` (called once, at scene start).
 * @param {import('./network-style-3d.js').Lib3d} G the force graph, a library object without
 * type declarations (`Lib3d`)
 */
export function installForces(G) {
  // The layout places every node: nothing pushes or pulls. The link force stays, without
  // strength: the library needs it to join the ends of the lines.
  G.d3Force('link').strength(0);
  G.d3Force('charge', null);
  G.d3Force('center', null);
  G.cooldownTime(4000);
  G.d3Force('g5', g5Force());
}
