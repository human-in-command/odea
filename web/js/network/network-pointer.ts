import { PICK } from './network-city-threads-pure.ts';
import { keptName } from './network-tap-pure.ts';
import { cityPick } from './network-city-pick.ts';
import { $, navigate } from '../core/core.ts';
import { NO_REPOSITORY, insideEllipse } from './network-g5-pure.ts';
import { getSceneCtx, graph as sharedGraph } from './network-graph.ts';
import { plateUnder } from './network-repo-colors.ts';
import { hideTip, placeTip, showTipLink, showTipNode } from './network-tips.ts';
import { hoverNeighborhood } from '../threads/neighborhood-pure.ts';
import { oneProposeForOne } from './network-one-to-one.ts';
import { rendered } from './network-renders.ts';
import type {
  AgentViz, HumanViz, NetworkGraph, SceneLink, SceneNode, ThreadViz,
} from '../../../tests/front/types/network-scene.ts';

type CityHit = { kind?: number; node?: SceneNode; link?: SceneLink | null };

const RESTED_PX = 2, RESTED_AFTER = 1000;

function restedOn(cx: number, cy: number): SceneNode | null {
  const at = graph.hoverAt, lately = graph.tidyGlide || performance.now() - (graph.tidyEnded ?? -Infinity) < RESTED_AFTER;
  return lately && at && Math.hypot(cx - at.x, cy - at.y) <= RESTED_PX && graph.nodes.get(at.node.id) === at.node ? at.node : null;
}

const graph: NetworkGraph = sharedGraph;

export function hoverHighlight(node: SceneNode | null | undefined): void {
  if (!rendered().circuit || !graph.circuitChoice) highlight(node || null);
}

export function onNodeHover(node: SceneNode | null | undefined): void {
  // Skip hover updates mid-drag so panel rows and tooltips do not flicker.
  if (graph.dragging) return;
  graph.hoverNode = node || null;
  hoverHighlight(node);
  getSceneCtx().hlRow(node);
  if (node) showTipNode(node);
  else if (!graph.hoverLink) hideTip();
}

function cityTarget(cx: number, cy: number, finger: boolean): CityHit | null {
  const g = graph, hit = cityPick(cx, cy, finger) as CityHit | null;
  // Touch has no hover; return press target directly without sticky label lock.
  if (finger) return hit;
  const kept = keptName(hit, g.nameRead as { node: SceneNode; left: number; right: number; top: number; bottom: number } | null | undefined, cx, cy, {
    named: hit?.kind === PICK.name,
    box: (node: SceneNode) => (g.labels?.get(node.id) as HTMLElement).getBoundingClientRect(),
    there: (node: SceneNode) => g.nodes.get(node.id) === node,
  });
  g.nameRead = kept.read;
  return kept.hit as CityHit | null;
}

export function cityHover(cx: number | null, cy: number | null): void {
  const g = graph;
  if (!g.G || !g.V || !g.host) return;
  if (cx === null || cy === null) { g.nameRead = null; g.hoverRepo = null; }
  const rested = cx === null || cy === null ? null : restedOn(cx, cy);
  if (rested) {
    if (rested !== g.hoverNode) onNodeHover(rested);
    return;
  }
  const hit = cx === null || cy === null ? null : cityTarget(cx, cy, false);
  const node = hit?.node || null, link = hit?.link || null;
  let hoverRepo = cx !== null && cy !== null ? plateUnder(cx, cy) : null;
  if (!hoverRepo && !node && !link && rendered().circuit && cx !== null && cy !== null && g.lastEllipses?.length) {
    const frame = g.host.getBoundingClientRect();
    const hitEllipse = g.lastEllipses.find((e) => insideEllipse(e, cx - frame.left, cy - frame.top));
    if (hitEllipse && hitEllipse.repo !== NO_REPOSITORY) hoverRepo = hitEllipse.repo;
  }
  g.hoverRepo = hoverRepo;
  g.hoverAt = node?.sess && cx !== null && cy !== null ? { x: cx, y: cy, node } : null;
  if (node !== g.hoverNode) onNodeHover(node);
  if (link !== g.hoverLink) onLinkHover(link);
}

export function onLinkHover(link: SceneLink | null | undefined): void {
  if (graph.dragging) return;
  graph.hoverLink = link || null;
  if (link) showTipLink(link);
  else if (!graph.hoverNode) hideTip();
}

// Mutate material opacities in place instead of G.refresh() to avoid scene flicker.
export function highlight(n: SceneNode | null | undefined): void {
  graph.hlNode = n || null;
  if (!n) graph.circuitChoice = null;
  const see = n ? hoverNeighborhood(n.id, [...graph.links.values()]) : null;
  const counts = see ? see.noeuds : new Set<string>();
  const dim = (v: AgentViz | HumanViz | ThreadViz) => { v.dim = (!!n && !counts.has(v.n.id)) || !!v.n.__absent; return v.dim; };
  for (const v of graph.aviz.values()) dim(v);
  for (const v of graph.hviz.values()) dim(v);
  for (const v of graph.tviz.values()) {
    const d = dim(v);
    v.faces.material.opacity = d ? (v.opF as number) * 0.25 : (v.opF as number);
    // Keep diamond faces hidden, matching dressThread.
    v.faces.visible = false;
    v.edges.material.opacity = d ? Math.min(v.opE as number, 0.18) : (v.opE as number);
  }
  graph.nbrs = n ? counts : null;
  for (const [key, el] of graph.labels || []) {
    const nd = graph.nodes.get(key);
    el.classList.toggle('voisin', !!n && counts.has(key));
    el.classList.toggle('far', !!n && !counts.has(key));
    el.classList.toggle('absent', !n && !!(nd && nd.__absent));
  }
}

export function activateNode(n: SceneNode | null | undefined, double: boolean, ev: PointerEvent | null | undefined): void {
  const finger = !!(ev && ev.pointerType && ev.pointerType !== 'mouse');
  if (!n || !Number.isFinite(n.x)) {
    highlight(null);
    getSceneCtx().hlRow(null);
    if (finger) hideTip();
    return;
  }
  if (n.fil) {
    if (double) { navigate(`/threads/${n.fil.id}`); return; }
    getSceneCtx().openOvSheet(n.fil.id);
  } else if (n.sess && n.sess.agrege) {
    // Aggregated "N ended" balls have no single sheet; open the sessions drawer instead.
    getSceneCtx().doOpenDrawer('sessions');
  } else if (n.sess) {
    if (double) oneProposeForOne(n.sess);
    else getSceneCtx().openOvSessionSheet(n.sess.session_id);
  }
  graph.circuitChoice = rendered().circuit ? n : null;
  highlight(n);
  getSceneCtx().hlRow(n);
  if (finger && ev) { showTipNode(n, true); placeTip(ev.clientX, ev.clientY); }
}

// Clicking a link resolves to its thread node.
export function screenTarget(cx: number, cy: number, finger: boolean): SceneNode | null {
  if (!graph.G || !graph.V || !graph.host) return null;
  const rested = finger ? null : restedOn(cx, cy);
  if (rested) return rested;
  const hit = cityTarget(cx, cy, finger);
  return hit?.node || (hit?.link && graph.nodes.get(hit.link.target.id)) || null;
}
