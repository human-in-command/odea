import { headLevel, headNear, zoomedIn } from './network-labels-pure.ts';
import { graph } from './network-graph.ts';
import { rendered } from './network-renders.ts';

let zoomed = true;

interface HeadsGraph {
  G: { camera(): { position: { distanceTo(t: unknown): number } }; controls(): { target: unknown } } | null;
  framedDistance?: number;
  hoverNode: unknown;
  hlNode?: unknown;
  sheetSession?: number | null;
}

interface HeadObj { material?: { opacity: number; visible?: boolean; userData?: { faded?: number; full?: number; [key: string]: unknown } } }
interface HeadView {
  sph?: HeadObj;
  halo?: HeadObj;
  extras?: Array<{ obj?: HeadObj }>;
  colArmature?: { base?: HeadObj; cap?: HeadObj } | null;
  n: { sess?: { session_id?: number } | null };
  headNear?: boolean;
  headLevel?: number;
  headBare?: boolean;
}

export function readZoom() {
  const g = graph as unknown as HeadsGraph;
  zoomed = !g.G || zoomedIn(g.framedDistance, g.G.camera().position.distanceTo(g.G.controls().target));
}

export function viewZoomedIn() { return zoomed; }

export function keepHead(sid: number | null) {
  (graph as unknown as HeadsGraph).sheetSession = sid;
}

function ornaments(v: HeadView) {
  const out: Array<HeadObj | undefined> = [v.sph, v.halo];
  // Glow is the 4th extra of a plain session (PLAIN.agent).
  (v.extras || []).forEach((e, i) => { if (i !== 3) out.push(e.obj); });
  if (v.colArmature) out.push(v.colArmature.base, v.colArmature.cap);
  return out;
}

export function wearsHead(v: HeadView, headPx: number, dt: number) {
  const g = graph as unknown as HeadsGraph;
  const picked = g.hoverNode === v.n || g.hlNode === v.n
    || (g.sheetSession != null && v.n.sess?.session_id === g.sheetSession);
  // The Circuit wears no head: only the Partition takes its heads from the zoom and the pick.
  const partition = !!rendered().partition;
  v.headNear = partition && viewZoomedIn() && headNear(!!v.headNear, headPx);
  const target = partition && (v.headNear || picked) ? 1 : 0;
  // First-seen column snaps to target without fade.
  v.headLevel = !partition || v.headLevel === undefined ? target : headLevel(v.headLevel, target, dt);
  return v.headLevel > 0;
}

export function dressHead(v: HeadView) {
  const bare = v.headLevel === 0;
  if (bare && v.headBare) return;
  v.headBare = bare;
  for (const o of ornaments(v)) {
    const m = o && o.material;
    if (!m) continue;
    // Save last painted opacity before multiplying; some opacities only update on change.
    if (m.opacity !== m.userData!.faded) m.userData!.full = m.opacity;
    m.opacity = m.userData!.faded = m.userData!.full! * v.headLevel!;
    m.visible = v.headLevel! > 0;
  }
}
