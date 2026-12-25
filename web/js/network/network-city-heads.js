
import { headLevel, headNear, zoomedIn } from './network-labels-pure.js';
import { graph } from './network-graph.js';
import { rendered } from './network-renders.js';

let zoomed = true;

export function readZoom() {
  const g = /** @type {any} */ (graph);
  zoomed = !g.G || zoomedIn(g.framedDistance, g.G.camera().position.distanceTo(g.G.controls().target));
}

export function viewZoomedIn() { return zoomed; }

/**
 * @param {number|null} sid
 */
export function keepHead(sid) {
  /** @type {any} */ (graph).sheetSession = sid;
}

/**
 * @param {any} v
 */
function ornaments(v) {
  const out = [v.sph, v.halo];
  // Glow is the 4th extra of a plain session (PLAIN.agent).
  (v.extras || []).forEach((/** @type {any} */ e, /** @type {number} */ i) => { if (i !== 3) out.push(e.obj); });
  if (v.colArmature) out.push(v.colArmature.base, v.colArmature.cap);
  return out;
}

/**
 * @param {any} v @param {number} headPx
 * @param {number} dt
 */
export function wearsHead(v, headPx, dt) {
  const g = /** @type {any} */ (graph);
  const picked = g.hoverNode === v.n || g.hlNode === v.n
    || (g.sheetSession != null && v.n.sess?.session_id === g.sheetSession);
  const bare = !!rendered().circuit;
  v.headNear = !bare && viewZoomedIn() && headNear(!!v.headNear, headPx);
  const target = !bare && (v.headNear || picked) ? 1 : 0;
  // First-seen column snaps to target without fade.
  v.headLevel = bare || v.headLevel === undefined ? target : headLevel(v.headLevel, target, dt);
  return v.headLevel > 0;
}

/**
 * @param {any} v
 */
export function dressHead(v) {
  const bare = v.headLevel === 0;
  if (bare && v.headBare) return;
  v.headBare = bare;
  for (const o of ornaments(v)) {
    const m = o && o.material;
    if (!m) continue;
    // Save last painted opacity before multiplying; some opacities only update on change.
    if (m.opacity !== m.userData.faded) m.userData.full = m.opacity;
    m.opacity = m.userData.faded = m.userData.full * v.headLevel;
    m.visible = v.headLevel > 0;
  }
}
