
import { fadeInPlace } from './network-birth.ts';
import { countAddedNodes, decide, rebuildFingerprint, volumeUpTo } from './network-pure.ts';
import { followNew, setArrival } from './network-arrival.ts';
import { frameView } from './network-frame.ts';
import { graph } from './network-graph.ts';
import { highlight } from './network-pointer.ts';
import { radiusOf } from './network-sizes.ts';
import { rendered } from './network-renders.ts';
import { activeRedrawCause, recordNetworkRedraw, redrawNowMs, withRedrawCause } from './network-redraw-telemetry.ts';
import { planSearchPending } from './network-circuit-plan.ts';
import type { Build } from './network-update-nodes.ts';
import type { ContextNote, RebuildGraph } from './network-update-read.ts';
import type { NetworkOverview } from './network-view-state.ts';
import type { SceneLink, SceneNode } from '../../../tests/front/types/network-scene.ts';

const g = graph as unknown as RebuildGraph;

export type VolumeNodes = Array<SceneNode & { __vol?: number | null }>;
export type VolumeLinks = Array<SceneLink & { series?: number[] | null; __vol?: number | null; __absent?: boolean }>;

export function applyReplayVolumes(R: { cut?: number | null }, B: { nodes: unknown[]; links: unknown[] }): boolean {
  const { cut } = R;
  const nodes = B.nodes as VolumeNodes;
  const links = B.links as VolumeLinks;
  const byNode = new Map<string, number>();
  for (const l of links) {
    l.__vol = null; l.__absent = false;
    if (cut === null || cut === undefined || l.membre || !l.series) continue;
    l.__vol = volumeUpTo(l.series, cut);
    l.__absent = l.__vol === 0;
    byNode.set(l.source.id, (byNode.get(l.source.id) || 0) + l.__vol);
  }
  let absents = 0;
  for (const n of nodes) {
    n.__vol = null; n.__absent = false;
    if (cut !== null && cut !== undefined && n.fil && n.fil.series) n.__vol = volumeUpTo(n.fil.series, cut);
    else if (cut !== null && cut !== undefined && byNode.has(n.id)) n.__vol = byNode.get(n.id)!;
    n.__absent = n.__vol === 0;
    if (n.__absent) absents += 1;
    const v = g.aviz.get(n.id) || g.hviz.get(n.id) || g.tviz.get(n.id);
    if (v) v.base = radiusOf(n);
  }
  const fadeAgain = absents > 0 || g.absents > 0;
  g.absents = absents;
  return fadeAgain;
}

export function forgetDeparted(B: Build) {
  const { nodes, lkeys } = B;
  const seenOnes = new Set(nodes.map((n) => n.id));
  if (g.G) g.aviz.forEach((v, key) => {
    if (!seenOnes.has(key)) fadeInPlace(g.G.scene(), v.grp);
  });
  for (const key of Array.from(g.nodes.keys())) if (!seenOnes.has(key)) g.nodes.delete(key);
  if (g.hlNode && !g.nodes.has(g.hlNode.id)) highlight(null);
  for (const lkey of Array.from(g.links.keys())) if (!lkeys.has(lkey)) g.links.delete(lkey);
  for (const key of Array.from(g.tviz.keys())) if (!seenOnes.has(key)) g.tviz.delete(key);
  for (const key of Array.from(g.aviz.keys())) if (!seenOnes.has(key)) g.aviz.delete(key);
  for (const key of Array.from(g.hviz.keys())) if (!seenOnes.has(key)) g.hviz.delete(key);
}

export function restartEngine(R: { ov: NetworkOverview }, B: Build, C: ContextNote) {
  const { ov } = R;
  const { nodes, links, sig, lkeys } = B;
  const { contextChanged, resetLayout } = C;
  // Reheat only on topology change; Circuit draws links outside ForceGraph3D so link-only edits skip rebuilds.
  const nodesOnly = !!rendered().g5;
  const nodeIds = nodes.map((n) => n.id);
  const nodesSig = [...nodeIds].sort().join('|');
  const fingerprint = rebuildFingerprint({ sig, nodesSig, nodesOnly });
  // Defer rebuild mid-drag without consuming nodesSig or periodChanged.
  const d = decide(g.decision, { signature: fingerprint, nodesSig, glissement: !!g.dragging,
    framed: !!g.framed, periodChanged: resetLayout });
  g.decision = d.state;
  g.differe = !d.reconstruire && !!g.dragging && (fingerprint !== g.sig || contextChanged);
  g.dernierOv = ov;
  if (d.reconstruire) {
    g.sig = fingerprint;
    const discreet = !d.period && g.framed && !!g.idsConnus && !nodesOnly;
    if (discreet) setArrival(nodes, links);
    g.lkeysConnus = new Set(lkeys);
    const placed = countAddedNodes(g.idsConnus, nodeIds);
    followNew(nodes);
    const t0 = redrawNowMs();
    g.G.graphData({ nodes, links });
    recordNetworkRedraw({
      step: 'graph_rebuild',
      cause: activeRedrawCause((d.period || contextChanged || resetLayout) ? 'filter_or_period' : 'live_overview'),
      moved: 0,
      placed,
      nodes: nodes.length,
      durationMs: redrawNowMs() - t0,
    });
    g.donneesNeuves = true;
    // Frame once after the 4 s initial cooldown; later newcomers only reframe via verifyNew.
    clearTimeout(g.fitT);
    if (!g.framed) {
      g.fitT = setTimeout(() => {
        if (g.framed) return;
        if (planSearchPending() && !g.g5) return;
        frameView();
        g.cadrageProvisoire = true;
      }, 3200);
    }
    // The Circuit camera stays anchored; only period changes reframe automatically.
    if (d.recadrer && !discreet && !contextChanged && d.period) {
      withRedrawCause('filter_or_period', () => frameView(false, 400));
    }
  } else if (!g.dragging) {
    g.lkeysConnus = new Set(lkeys);
  }
  return d;
}
