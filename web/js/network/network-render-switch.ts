
import { agentViz, threadViz, vizHuman } from './network-viz.ts';
import { getSceneCtx, graph } from './network-graph.ts';
import { rendered, selectRendered } from './network-renders.ts';
import { resumeScene } from './network-bundle.ts';
import { sessionSceneState } from './network-session-state.ts';
import { frameLayout, setColumn, setG5 } from './network-g5.ts';
import { backToNow, setCityTexts } from './network-timeline.ts';
import { closePartition } from './network-partition.ts';
import { hideTip } from './network-tips.ts';
import { syncEditorialPbr } from './network-metal.ts';
import { withRedrawCause } from './network-redraw-telemetry.ts';

import type { SceneNode } from './network-facts.ts';
import type { SceneGraph, Three3d } from './network-style-3d.ts';

interface SwitchG {
  scene(): { add(o: unknown): void; remove(o: unknown): void };
  nodeThreeObject(fn: (n: SceneNode) => unknown): SwitchG;
  linkVisibility(v: boolean): SwitchG;
  linkCurvature(v: number): SwitchG;
  refresh(): void;
  d3ReheatSimulation?: () => void;
  renderer(): { setPixelRatio(r: number): void };
}

type SwitchGraph = Omit<SceneGraph, 'G'> & {
  G: SwitchG;
  ilesSig?: string | null;
  decor?: unknown[];
  bloom?: { enabled: boolean; strength: number; radius: number; threshold: number };
  output?: { enabled: boolean };
};

const view = graph as unknown as SwitchGraph;

export interface RenderConf {
  bloom?: number[] | null;
  decor?: unknown[];
  straight?: boolean;
}

export function applyRendered(name: string, reread?: () => void, { keep = true } = {}) {
  const round = !!rendered().circuit, flat = !!rendered().partition;
  if (!selectRendered(name, { keep })) return;
  if (rendered().partition) {
    if (flat) return;
    hideTip();
    resumeScene();
    backToNow();
    getSceneCtx().renderNetwork();
    return;
  }
  if (flat) closePartition();
  setCityTexts(true);
  if (!graph.G) {
    if (flat) getSceneCtx().renderNetwork();
    return;
  }
  adjustGleam(setScene(view.G, view.V));
  graph.aviz.clear(); graph.hviz.clear(); graph.tviz.clear();
  // Wrap threeOf freshly because Kapsule ignores nodeThreeObject when the function ref is unchanged.
  view.G.nodeThreeObject((n: SceneNode) => threeOf(n))
    .linkVisibility(false)
    .linkCurvature(0);
  view.G.refresh();
  if (view.G.d3ReheatSimulation) view.G.d3ReheatSimulation();
  view.ilesSig = null;
  withRedrawCause('filter_or_period', () => setG5());
  const R = rendered(), now = performance.now();
  for (const v of graph.aviz.values()) {
    if (v.n && v.n.sess) R.peindreSession(v, sessionSceneState(v.n), now);
    setColumn(v);
  }
  if (round !== !!rendered().circuit) withRedrawCause('filter_or_period', () => frameLayout(400));
  resumeScene();
  if (flat) void getSceneCtx().loadNetwork();
}

export function setScene(G: SwitchG, V: { THREE: Three3d } & Record<string, unknown>): RenderConf {
  const panel = document.getElementById('graph-wrap');
  if (panel) panel.classList.add('rendered-plain');
  panel?.classList.toggle('rendered-circuit', !!rendered().circuit);
  for (const o of view.decor || []) { G.scene().remove(o); }
  const conf = (rendered().scene(G as unknown as Parameters<ReturnType<typeof rendered>['scene']>[0], V as unknown as Parameters<ReturnType<typeof rendered>['scene']>[1]) || { bloom: null, decor: [] }) as RenderConf;
  syncEditorialPbr(G as unknown as Parameters<typeof syncEditorialPbr>[0], V as unknown as Parameters<typeof syncEditorialPbr>[1], !!rendered().circuit);
  view.decor = conf.decor || [];
  for (const o of view.decor) G.scene().add(o);
  return conf;
}

export function adjustGleam(conf: RenderConf) {
  const b = conf.bloom;
  if (view.bloom) {
    view.bloom.enabled = !!b;
    if (b) { view.bloom.strength = b[0]; view.bloom.radius = b[1]; view.bloom.threshold = b[2]; }
  }
  if (view.output) view.output.enabled = !conf.straight;
  try {
    view.G.renderer().setPixelRatio(window.devicePixelRatio || 1);
  } catch (e) {}
}

export function threeOf(n: SceneNode) {
  if (n.fil) return threadViz(n);
  if (n.humain) return vizHuman(n);
  return agentViz(n);
}
