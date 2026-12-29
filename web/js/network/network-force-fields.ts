
import { graph } from './network-graph.ts';

interface G5Node {
  fx?: number;
  fy?: number;
  fz?: number;
  __g5?: { x: number; y: number; z: number };
}

type D3Force = ((alpha?: number) => void) & { initialize?: (nodes: G5Node[]) => void; nodes?: G5Node[] };
type D3TimedForce = D3Force & { t?: number };

function g5Force() {
  // Wall-clock exponential ease (~500ms); finishG5 snaps on stop.
  const g5: D3TimedForce = () => {
    const t = performance.now(), dt = Math.min(250, Math.max(0, t - (g5.t || t)));
    g5.t = t;
    const k = 1 - Math.exp(-dt / 180);
    for (const n of g5.nodes || []) {
      const c = n.__g5;
      if (!c || !Number.isFinite(n.fx)) continue;
      n.fx! += (c.x - n.fx!) * k; n.fy! += (c.y - n.fy!) * k; n.fz! += (c.z - n.fz!) * k;
    }
  };
  g5.initialize = (nodes) => { g5.nodes = nodes; g5.t = performance.now(); };
  return g5;
}

export function installForces(G: {
  d3Force(name: string, fn?: unknown): { strength(n: number): void } | void;
  cooldownTime(ms: number): void;
}) {
  // Layout positions all nodes; keep link force at 0 strength so library still connects endpoints.
  (G.d3Force('link') as { strength(n: number): void }).strength(0);
  G.d3Force('charge', null);
  G.d3Force('center', null);
  G.cooldownTime(4000);
  G.d3Force('g5', g5Force());
}
