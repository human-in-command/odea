import { releaseLater } from './network-release.ts';
import { born } from './network-birth.ts';
import { STATE_THREAD, colorsHuman, colorsThread, paletteScene } from './network-palette.ts';
import { accountOf, machineOf, threadDressing, toolOf } from './network-pure.ts';
import { editorialMetalConfig } from './network-metal.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { isB2SharedThread, nodeRadius, radiusHuman, threadRadius } from './network-sizes.ts';
import { livelinessOf } from './network-links.ts';
import { rendered, renderedName } from './network-renders.ts';
import { sessionSceneColor } from './network-session-state.ts';
import type { SizedNode } from './network-sizes.ts';
import type { SceneNode as FactsNode } from './network-facts.ts';
import type {
  AgentViz, HumanViz, NetworkGraph, SceneNode, SceneObject3D, SceneRenderObject, ThreadViz, VizExtra, VizUnit,
} from '../../../tests/front/types/network-scene.ts';

export type { AgentViz, HumanViz, ThreadViz, VizExtra };

const graph: NetworkGraph = sharedGraph;

function asSized(n: SceneNode): SizedNode {
  return n as unknown as SizedNode;
}

export function extrasScale(v: { extras?: VizExtra[] }, s: number): void {
  for (const e of v.extras || []) e.obj.scale.setScalar(s * (e.k ?? 1));
}

export function agentViz(n: SceneNode): SceneObject3D {
  const r = nodeRadius(asSized(n));
  const o = rendered().agent(n, r, sessionSceneColor(n.sess));
  graph.aviz.set(n.id, born({
    n,
    sph: o.sph as unknown as SceneRenderObject,
    halo: o.halo as unknown as SceneRenderObject,
    extras: o.extras as unknown as VizExtra[] | undefined,
    base: r,
    dim: false,
    colonne: (o.colonne || null) as unknown as SceneRenderObject | null,
    aretes: (o.aretes || null) as unknown as SceneRenderObject | null,
    socle: (o.socle || null) as unknown as SceneRenderObject | null,
    unite: (o.unite || null) as unknown as VizUnit | null,
    colArmature: (o.colArmature || null) as unknown as { base: SceneRenderObject; cap: SceneRenderObject } | null,
    look: agentLook(n),
  }, o.grp as unknown as Parameters<typeof born>[1]));
  return o.grp as unknown as SceneObject3D;
}

function agentLook(n: SceneNode): string {
  const s = n.sess;
  return [renderedName(), sessionSceneColor(s), toolOf(s?.agent_type || ''),
    accountOf(s?.agent_type || '', s?.model || s?.metrics?.model || null),
    machineOf(s?.agent_handle)[0] || '?'].join('|');
}

// Update materials in place instead of G.refresh() to avoid frame-wide opacity flicker.
export function redress(): void {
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

export function vizHuman(n: SceneNode): SceneObject3D {
  const r = radiusHuman(asSized(n));
  const o = rendered().humain(n as unknown as { invite?: boolean; humain?: { active?: boolean } }, r);
  graph.hviz.set(n.id, born({
    n,
    sph: o.sph as unknown as SceneRenderObject,
    ring: o.ring as unknown as SceneRenderObject,
    halo: o.halo as unknown as SceneRenderObject,
    extras: o.extras as unknown as VizExtra[] | undefined,
    pbr: !!o.pbr,
    base: r,
    dim: false,
  }, o.grp as unknown as Parameters<typeof born>[1]));
  return o.grp as unknown as SceneObject3D;
}

export function threadViz(n: SceneNode): SceneObject3D {
  const o = rendered().fil(n as unknown as FactsNode);
  const v: ThreadViz = born({
    n,
    faces: o.faces as unknown as SceneRenderObject,
    edges: o.edges as unknown as SceneRenderObject,
    extras: o.extras as unknown as VizExtra[] | undefined,
    anneauH: (o.anneauH || null) as unknown as SceneRenderObject | null,
    gleam: (o.gleam || null) as unknown as SceneRenderObject | null,
    base: threadRadius(asSized(n)),
    dim: false,
    state: null,
    clos: null,
  }, o.grp as unknown as Parameters<typeof born>[1]);
  graph.tviz.set(n.id, v);
  dressThread(v);
  return o.grp as unknown as SceneObject3D;
}

// Closed threads swap to LineDashedMaterial using precomputed octaEdges lineDistance.
export function dressThread(v: ThreadViz): void {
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
  const radius = threadRadius(sized);
  const el = (graph.labels && graph.labels.get(v.n.id)) || null;
  const look = `${P.version}|${state}|${closed ? 1 : 0}|${b2Shared ? 1 : 0}|${v.dim ? 1 : 0}|${v.n.__humanWrote ? 1 : 0}|${radius}|${dressing.opE}|${dressing.opF}|${cols.aretes}|${cols.coeur}`;
  if (v.look === look && v.labelEl === el) return;
  v.look = look;
  v.labelEl = el;
  v.base = radius;
  v.state = state; v.clos = closed; v.heartCol = cols.coeur;
  v.opE = b2Shared ? Math.max(dressing.opE, 0.96) : dressing.opE;
  v.opF = dressing.opF; v.rTarget = conf.rCible;
  v.faces.material.color.set(cols.aretes);
  v.faces.material.opacity = v.dim ? v.opF * 0.25 : v.opF;
  v.faces.visible = false;
  const V = graph.V;
  if (v.edges.isSprite || !V) {}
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
  for (const e of v.extras || []) {
    if (e.obj.isLineSegments) {
      e.obj.material.color.set(cols.coeur);
      e.obj.material.opacity = v.dim ? 0.08 : 0.4;
    }
  }
  if (v.anneauH) {
    v.anneauH.visible = !!v.n.__humanWrote;
    v.anneauH.material.color.set(paletteScene().editorial ? editorialMetalConfig().goldColor : colorsHuman().coeur);
    v.anneauH.material.opacity = v.dim ? 0.1 : state === 'eteint' ? 0.35 : 0.85;
  }
  if (el) for (const e of ['actif', 'pause', 'eteint']) el.classList.toggle(`fil-${e}`, e === state);
  v.tirets = undefined;
}
