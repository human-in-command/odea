// @ts-check
/*
 * Odea v2 — network-gap-pure.js: the gap between the nodes of the Network scene in the
 * Plain and City renderings (the force `ecart`, network-force-fields.js). DOM-free and
 * graph-free: the radius of a node is given by the caller.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

/** The gap kept between two nodes, beyond the sum of their radii. */
export const GAP = 40;

/**
 * @typedef {{ x: number, y: number, z: number, vx: number, vy: number, vz: number,
 *   fx?: number | null }} GapNode
 */

/**
 * Pushes apart each pair of nodes closer than their radii plus `GAP`, along the line between
 * them, the velocity split between the two. A pair whose two nodes are both pinned (`fx` set:
 * the layout fixed their places) is skipped: the simulation zeroes the velocity of a pinned
 * node, so such a pair would move nothing, and checking it was the costly part of each frame
 * in the city. A pair with a free node is pushed as before.
 *
 * @param {GapNode[]} ns the nodes of the scene
 * @param {(n: GapNode) => number} radiusOf the radius of a node
 */
export function pushApart(ns, radiusOf) {
  for (let i = 0; i < ns.length; i++) {
    const a = ns[i];
    if (!Number.isFinite(a.x)) continue; // not placed yet
    for (let j = i + 1; j < ns.length; j++) {
      const b = ns[j];
      if (!Number.isFinite(b.x)) continue;
      if (a.fx != null && b.fx != null) continue;
      let dx = b.x - a.x, dy = b.y - a.y, dz = b.z - a.z;
      const d = Math.hypot(dx, dy, dz) || 0.01;
      const mini = radiusOf(a) + radiusOf(b) + GAP;
      if (d >= mini) continue;
      const k = ((mini - d) / d) * 0.25;
      dx *= k; dy *= k; dz *= k;
      a.vx -= dx; a.vy -= dy; a.vz -= dz;
      b.vx += dx; b.vy += dy; b.vz += dz;
    }
  }
}
