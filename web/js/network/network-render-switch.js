/*
 * Odea v2 — the user's interface, network-render-switch.js:
 * what the rendering of the Network scene needs around the table of renderings: switching
 * from one rendering to another in place, pinning the human of the Plain rendering, the
 * background and glow of a rendering, and the three.js group of a node by kind.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { agentViz, threadViz, vizHuman } from './network-viz.js';
import { graph } from './network-graph.js';
import { linkColor, linkMaterial, linkWidth, updateGlows } from './network-links.js';
import { rendered, selectRendered } from './network-renders.js';
import { resumeScene } from './network-bundle.js';
import { sessionSceneState } from './network-session-state.js';
import { frameLayout, setColumn, setG5 } from './network-g5.js';
import { setCityTexts } from './network-timeline.js';
import { syncEditorialPbr } from './network-metal.js';

/**
 * `graph` as this module reads it: the drawing fields of `SceneGraph`, plus the fields the
 * render switch resets or reads: the link material cache (`linkMats`, network-links.js),
 * the signature of the last drawn islands (`ilesSig`, network-islands.js), the decor objects
 * of the current rendering (`decor`, set in `setScene` below) and the bloom pass (`bloom`,
 * network-init.js).
 * @typedef {import('./network-style-3d.js').SceneGraph & {
 *   linkMats?: Map<string, import('./network-style-3d.js').Lib3d>,
 *   ilesSig?: string|null,
 *   decor?: import('./network-style-3d.js').Lib3d[],
 *   bloom?: {enabled: boolean, strength: number, radius: number, threshold: number},
 * }} SwitchGraph
 */
const view = /** @type {SwitchGraph} */ (/** @type {unknown} */ (graph));   // see `SceneGraph`

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */

/**
 * What a rendering's `scene` hands back: its bloom setting — an array
 * `[strength, radius, threshold]`, or null to cut the pass — and its decor objects.
 * @typedef {{bloom?: number[]|null, decor?: Lib3d[]}} RenderConf
 */

/**
 * Change rendering: background and glow, then the objects of all nodes are remade (the
 * library calls `threeOf` again); positions, forces and camera do not move.
 */
export function applyRendered(/** @type {string} */ name, /** @type {(() => void)=} */ reread) {
  const tall = !!rendered().forest;
  if (!selectRendered(name)) return;
  setCityTexts(true);
  if (!graph.G) return;
  adjustGleam(setScene(view.G, view.V));
  graph.aviz.clear(); graph.hviz.clear(); graph.tviz.clear();
  if (view.linkMats) view.linkMats.clear();
  // Kapsule ignores `nodeThreeObject(threeOf)` if the function reference is identical
  // (`state.nodeThreeObject === threeOf`), leaving old Three.js objects with destroyed
  // textures on screen during a hot switch on `/reseau`! New wrappers force immediate
  // reconstruction of nodes and links at the current frame.
  view.G.nodeThreeObject((/** @type {import('./network-facts.js').SceneNode} */ n) => threeOf(n))
    .linkVisibility(false)
    .linkMaterial((/** @type {import('./network-facts.js').SceneLink} */ l) => linkMaterial(l))
    .linkCurvature(0)
    .linkColor((/** @type {import('./network-facts.js').SceneLink} */ l) => linkColor(l))
    .linkWidth((/** @type {import('./network-facts.js').SceneLink} */ l) => linkWidth(l));
  view.G.refresh();
  if (view.G.d3ReheatSimulation) view.G.d3ReheatSimulation();
  view.ilesSig = null; setG5();   // islands and plates in theme colors
  const R = rendered(), now = performance.now();
  for (const v of graph.aviz.values()) {
    if (v.n && v.n.sess) R.peindreSession(v, sessionSceneState(v.n), now);
    setColumn(v);
  }
  updateGlows();
  // the forest is far taller than the other views: frame once on the way in and out
  if (tall !== !!rendered().forest) {
    // which sessions are drawn depends on the view too
    if (reread) { graph.differe = true; reread(); }
    frameLayout(400);
  }
  resumeScene();
}

/**
 * Background, mist and decor of the chosen rendering; the previous one's goes away.
 * @param {Lib3d} G @param {{THREE: Lib3d}} V
 * @returns {RenderConf}
 */
export function setScene(G, V) {
  const panel = document.getElementById('graph-wrap');
  if (panel) panel.classList.add('rendered-plain');   // the mockup pills
  for (const o of view.decor || []) { G.scene().remove(o); }
  const conf = rendered().scene(G, V) || { bloom: null, decor: [] };
  syncEditorialPbr(G, V);
  view.decor = conf.decor || [];
  for (const o of view.decor) G.scene().add(o);
  return conf;
}

/**
 * The rendering glow, cut off in Simple mode (the pass no longer runs), and pixel density
 * (1 in Simple, that of the screen otherwise).
 * @param {RenderConf} conf
 */
export function adjustGleam(conf) {
  const b = conf.bloom;
  if (view.bloom) {
    view.bloom.enabled = !!b;
    if (b) { view.bloom.strength = b[0]; view.bloom.radius = b[1]; view.bloom.threshold = b[2]; }
  }
  try {
    view.G.renderer().setPixelRatio(window.devicePixelRatio || 1);
  } catch (e) { /* renderer not there yet */ }
}

/**
 * The three.js objects of a scene node: a diamond for a thread, a disc or metal sphere for
 * a human, a column for a session.
 * @param {import('./network-facts.js').SceneNode} n
 */
export function threeOf(n) {
  if (n.fil) return threadViz(n);
  if (n.humain) return vizHuman(n);
  return agentViz(n);
}
