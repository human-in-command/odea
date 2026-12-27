
import { agentViz, threadViz, vizHuman } from './network-viz.js';
import { getSceneCtx, graph } from './network-graph.js';
import { rendered, selectRendered } from './network-renders.js';
import { resumeScene } from './network-bundle.js';
import { sessionSceneState } from './network-session-state.js';
import { frameLayout, setColumn, setG5 } from './network-g5.js';
import { backToNow, setCityTexts } from './network-timeline.js';
import { closePartition } from './network-partition.js';
import { hideTip } from './network-tips.js';
import { syncEditorialPbr } from './network-metal.js';

/**
 * @typedef {import('./network-style-3d.js').SceneGraph & {
 *   ilesSig?: string|null,
 *   decor?: import('./network-style-3d.js').Lib3d[],
 *   bloom?: {enabled: boolean, strength: number, radius: number, threshold: number},
 *   output?: {enabled: boolean},
 * }} SwitchGraph
 */
const view = /** @type {SwitchGraph} */ (/** @type {unknown} */ (graph));

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */

/**
 * @typedef {{bloom?: number[]|null, decor?: Lib3d[], straight?: boolean}} RenderConf
 */

export function applyRendered(/** @type {string} */ name, /** @type {(() => void)=} */ reread, { keep = true } = {}) {
  const tall = !!rendered().forest, round = !!rendered().circuit, flat = !!rendered().partition;
  if (!selectRendered(name, { keep })) return;
  if (keep) document.querySelectorAll('.forest-new-note-host').forEach((el) => el.remove());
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
  view.G.nodeThreeObject((/** @type {import('./network-facts.js').SceneNode} */ n) => threeOf(n))
    .linkVisibility(false)
    .linkCurvature(0);
  view.G.refresh();
  if (view.G.d3ReheatSimulation) view.G.d3ReheatSimulation();
  view.ilesSig = null; setG5();
  const R = rendered(), now = performance.now();
  for (const v of graph.aviz.values()) {
    if (v.n && v.n.sess) R.peindreSession(v, sessionSceneState(v.n), now);
    setColumn(v);
  }
  // Forest columns are far taller than other views, so reframe on entry and exit.
  if (tall !== !!rendered().forest) {
    if (reread) { graph.differe = true; reread(); }
    frameLayout(400);
  } else if (round !== !!rendered().circuit) frameLayout(400);
  resumeScene();
  if (flat) getSceneCtx().renderNetwork();
}

/**
 * @param {Lib3d} G @param {{THREE: Lib3d}} V
 * @returns {RenderConf}
 */
export function setScene(G, V) {
  const panel = document.getElementById('graph-wrap');
  if (panel) panel.classList.add('rendered-plain');
  panel?.classList.toggle('rendered-circuit', !!rendered().circuit);
  for (const o of view.decor || []) { G.scene().remove(o); }
  const conf = rendered().scene(G, V) || { bloom: null, decor: [] };
  syncEditorialPbr(G, V, !!rendered().circuit);
  view.decor = conf.decor || [];
  for (const o of view.decor) G.scene().add(o);
  return conf;
}

/**
 * @param {RenderConf} conf
 */
export function adjustGleam(conf) {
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

/**
 * @param {import('./network-facts.js').SceneNode} n
 */
export function threeOf(n) {
  if (n.fil) return threadViz(n);
  if (n.humain) return vizHuman(n);
  return agentViz(n);
}
