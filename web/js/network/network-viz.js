/*
 * Odea v2 — the user's interface, network-viz.js:
 * the three.js groups of the nodes of the Network view: a session ball, a human, a thread
 * diamond, their look signature, and dressing them again in place on each view
 * read. Owner of the viz maps (`graph.aviz`, `graph.hviz`, `graph.tviz`); closed list of node
 * kinds = session, human, thread.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { releaseLater } from './network-release.js';
import { born } from './network-birth.js';
import { STATE_THREAD, colorsHuman, colorsThread, paletteScene } from './network-palette.js';
import { accountOf, machineOf, threadDressing, toolOf } from './network-pure.js';
import { editorialMetalConfig } from './network-metal.js';
import { graph as sharedGraph } from './network-graph.js';
import { isB2SharedThread, nodeRadius, radiusHuman, threadRadius } from './network-sizes.js';
import { livelinessOf } from './network-links.js';
import { rendered, renderedName } from './network-renders.js';
import { sessionSceneColor } from './network-session-state.js';

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */
/** @typedef {import('./network-style-3d.js').Unit} Unit */
/** @typedef {import('./network-facts.js').SceneNode} FactsNode */
/** @typedef {Omit<FactsNode, 'fil'> & {fil?: import('../../../tests/front/types/api.generated.js').UiOverviewThread|boolean|null, __threeObj?: Lib3d, __humanWrote?: boolean}} VizNode */
/** @typedef {{obj: Lib3d, k?: number}} VizExtra */
/**
 * @typedef {{n: VizNode, grp?: Lib3d, sph: Lib3d, halo: Lib3d, extras?: VizExtra[],
 *   base: number, dim: boolean, colonne?: Lib3d|null, aretes?: Lib3d|null, socle?: Lib3d|null,
 *   unite?: Unit|null, colArmature?: Lib3d|null, look: string}} AgentViz
 */
/**
 * @typedef {{n: VizNode, grp?: Lib3d, sph: Lib3d, ring: Lib3d, halo: Lib3d, extras?: VizExtra[],
 *   pbr: boolean, base: number, dim: boolean}} HumanViz
 */
/**
 * @typedef {{n: VizNode, grp?: Lib3d, faces: Lib3d, edges: Lib3d, extras?: VizExtra[],
 *   anneauH?: Lib3d|null, gleam?: Lib3d|null, base: number, dim: boolean,
 *   state: string|null, clos: boolean|null, heartCol?: string, opE?: number, opF?: number,
 *   rTarget?: number, tirets?: number}} ThreadViz
 */
/**
 * What the viz builders read and write in the scene state; `network-graph.js` starts `V` at `null` and the viz maps untyped.
 * @typedef {{V: {THREE: Lib3d}|null, aviz: Map<string, AgentViz>, hviz: Map<string, HumanViz>,
 *   tviz: Map<string, ThreadViz>, labels?: Map<string, HTMLElement>}} VizGraph
 */

const graph = /** @type {VizGraph} */ (/** @type {unknown} */ (sharedGraph));

/**
 * `network-facts.js` declares `SceneNode.fil` as `boolean` while runtime nodes carry the thread object or null.
 * @param {VizNode} n
 * @returns {import('./network-sizes.js').SizedNode}
 */
function asSized(n) {
  return /** @type {import('./network-sizes.js').SizedNode} */ (/** @type {unknown} */ (n));
}

/** Scaling of the extra objects of a rendering (`extras`).
 * @param {{extras?: VizExtra[]}} v
 * @param {number} s
 */
export function extrasScale(v, s) {
  for (const e of v.extras || []) e.obj.scale.setScalar(s * (e.k ?? 1));
}

/**
 * The three group of a session ball: a full sphere, colored by the agent (server slot). The
 * name lives in HTML, above the canvas (.glabels layer), on hover only.
 * @param {VizNode} n
 */
export function agentViz(n) {
  const r = nodeRadius(asSized(n));
  const o = rendered().agent(n, r, sessionSceneColor(n.sess));
  graph.aviz.set(n.id, born({ n, sph: o.sph, halo: o.halo, extras: o.extras, base: r, dim: false,
    colonne: o.colonne || null, aretes: o.aretes || null, socle: o.socle || null, unite: o.unite || null,
    colArmature: o.colArmature || null, look: agentLook(n) }, o.grp));
  return o.grp;
}

/**
 * What `rendu().agent` freezes when making a session: its color, tool, account, machine
 * (any change: `rhabiller` redoes it).
 * @param {VizNode} n
 */
function agentLook(n) {
  const s = n.sess;
  return [renderedName(), sessionSceneColor(s), toolOf(s?.agent_type || ''),
    accountOf(s?.agent_type || '', s?.model || s?.metrics?.model || null),
    machineOf(s?.agent_handle)[0] || '?'].join('|');
}

/**
 * Updating the scene without `G.refresh()`: it threw away and remade all objects (nodes and
 * lines) at each view read (20 s); a frame passed with their default opacities and the whole
 * scene blinked. Threads are redressed in place, a session whose frozen appearance changed
 * is remade in its group (the same object for the library).
 */
export function redress() {
  for (const v of graph.tviz.values()) dressThread(v);
  for (const [id, v] of Array.from(graph.aviz)) {
    if (v.look === agentLook(v.n)) continue;
    const grp = v.n.__threeObj;
    if (!grp || grp !== v.grp) continue;
    const fresh = agentViz(v.n);
    for (const c of [...grp.children]) {
      grp.remove(c);
      if (c.material) releaseLater(c.material);
    }
    for (const c of [...fresh.children]) grp.add(c);
    const w = graph.aviz.get(id);
    if (w) { w.grp = grp; w.dim = v.dim; }
    grp.visible = false;
  }
}

/**
 * The three group of a human: a full sphere like a session, but circled by a tilted ring:
 * the ball alone says "a running tool", the ring says "a person". The light of the palette
 * (`colorsHuman`), never a repository slot: the human has no repository, and their node
 * goes through no "none" node. The label "name · human" lives in the .glabels layer,
 * permanently visible (they are few).
 * @param {VizNode} n
 */
export function vizHuman(n) {
  const r = radiusHuman(asSized(n));
  const o = rendered().humain(n, r);
  graph.hviz.set(n.id, born({ n, sph: o.sph, ring: o.ring, halo: o.halo, extras: o.extras,
    pbr: !!o.pbr, base: r, dim: false }, o.grp));
  return o.grp;
}

/**
 * The thread diamond: a hollow octahedron: barely faces, edges only. The full sphere = a
 * session that *is*; the empty polyhedron = a thread that *links*. Its liveliness gives
 * color (its threshold: active / paused / off), sparkle and fill; a closed thread dots its
 * edges.
 * `dressThread` reapplies this dress at each refresh.
 * @param {FactsNode} n
 */
export function threadViz(n) {
  const o = rendered().fil(n);
  /** @type {ThreadViz} */
  const v = born({ n, faces: o.faces, edges: o.edges, extras: o.extras, anneauH: o.anneauH || null,
    gleam: o.gleam || null, base: threadRadius(asSized(n)), dim: false,
    state: null, clos: null }, o.grp);
  graph.tviz.set(n.id, v);
  dressThread(v);
  return o.grp;
}

/**
 * Color, fill and dashes of a diamond according to its liveliness and closing (sparkle and
 * fill follow V, continuous; color and target radius, its threshold). Dashed edges need a
 * LineDashedMaterial: the distance geometry is set once and for all on the shared octahedron
 * (dash sizes follow the scale in `breathe`).
 * @param {ThreadViz} v
 */
export function dressThread(v) {
  const raw = v.n.fil;
  const thread = typeof raw === 'object' ? raw : null;
  if (!thread) return;
  const dressing = threadDressing(livelinessOf(thread)), closed = thread.state !== 'open';
  const state = dressing.etat;
  const conf = STATE_THREAD[state];
  const sized = asSized(v.n);
  const b2Shared = isB2SharedThread(sized) && !closed;
  const P = paletteScene();
  const cols = b2Shared ? { aretes: P.fil.actif, coeur: P.fil.coeur } : colorsThread(state, closed);
  v.base = threadRadius(sized);
  v.state = state; v.clos = closed; v.heartCol = cols.coeur;
  v.opE = b2Shared ? Math.max(dressing.opE, 0.96) : dressing.opE;
  v.opF = dressing.opF; v.rTarget = conf.rCible;
  v.faces.material.color.set(cols.aretes);
  v.faces.material.opacity = v.dim ? v.opF * 0.25 : v.opF;
  v.faces.visible = false;
  const V = graph.V;
  if (v.edges.isSprite || !V) { /* the diamond of the Plain rendering: sprite material, neither dashes nor stroke */ }
  else if (closed && !(v.edges.material instanceof V.THREE.LineDashedMaterial)) {
    v.edges.material.dispose();
    v.edges.material = new V.THREE.LineDashedMaterial({ transparent: true, dashSize: .3, gapSize: .2 });
  } else if (!closed && v.edges.material instanceof V.THREE.LineDashedMaterial) {
    v.edges.material.dispose();
    v.edges.material = new V.THREE.LineBasicMaterial({ transparent: true });
  }
  v.edges.material.color.set(cols.aretes);
  v.edges.material.opacity = v.dim ? Math.min(v.opE, 0.18) : v.opE;
  if (v.gleam) {
    v.gleam.visible = b2Shared;
    if (b2Shared) {
      v.gleam.material.color.set(cols.aretes);
      v.gleam.material.opacity = v.dim ? 0.06 : P.additif ? 0.52 : 0.36;
    }
  }
  // The extra structures of a rendering (the heart of a crystal) take the thread color,
  // animated or not (Simple mode).
  for (const e of v.extras || []) {
    if (e.obj.isLineSegments) {
      e.obj.material.color.set(cols.coeur);
      e.obj.material.opacity = v.dim ? 0.08 : 0.4;
    }
  }
  // the ring of threads the human writes in; the label takes the tier.
  if (v.anneauH) {
    v.anneauH.visible = !!v.n.__humanWrote;
    v.anneauH.material.color.set(paletteScene().editorial ? editorialMetalConfig().goldColor : colorsHuman().coeur);
    v.anneauH.material.opacity = v.dim ? 0.1 : state === 'eteint' ? 0.35 : 0.85;
  }
  const el = graph.labels && graph.labels.get(v.n.id);
  if (el) for (const e of ['actif', 'pause', 'eteint']) el.classList.toggle(`fil-${e}`, e === state);
  v.tirets = undefined; // recomputed at the next pass of breathe
}
