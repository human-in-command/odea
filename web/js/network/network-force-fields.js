
import { graph } from './network-graph.js';

/**
 * @typedef {((alpha?: number) => void) & { initialize?: (nodes: any[]) => void, nodes?: any[] }} D3Force
 * @typedef {D3Force & { t?: number }} D3TimedForce
 */

function g5Force() {
  // Wall-clock exponential ease (~500ms); finishG5 snaps on stop.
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
 * @param {import('./network-style-3d.js').Lib3d} G
 */
export function installForces(G) {
  // Layout positions all nodes; keep link force at 0 strength so library still connects endpoints.
  G.d3Force('link').strength(0);
  G.d3Force('charge', null);
  G.d3Force('center', null);
  G.cooldownTime(4000);
  G.d3Force('g5', g5Force());
}
