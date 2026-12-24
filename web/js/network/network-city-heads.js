/*
 * Odea v2 — the user's interface, network-city-heads.js:
 * the ornaments on top of the columns of the city, drawn only from close, under the pointer
 * and for the chosen session, with a short fade. Owner of `v.headNear`, `v.headLevel` and
 * `graph.sheetSession`.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { headLevel, headNear, zoomedIn } from './network-labels-pure.js';
import { graph } from './network-graph.js';
import { rendered } from './network-renders.js';

let zoomed = true;

/** Reads once per image, for all nodes, whether the view is closer than its framing. */
export function readZoom() {
  const g = /** @type {any} */ (graph);
  zoomed = !g.G || zoomedIn(g.framedDistance, g.G.camera().position.distanceTo(g.G.controls().target));
}

/** Whether the view is closer than its framing: heads and resting names show from there. */
export function viewZoomedIn() { return zoomed; }

/**
 * The session whose sheet is open, which keeps its head; null when none is.
 *
 * @param {number|null} sid
 */
export function keepHead(sid) {
  /** @type {any} */ (graph).sheetSession = sid;
}

/**
 * What a column wears on top of itself: everything but its glow, which says it works.
 *
 * @param {any} v the objects of a session
 */
function ornaments(v) {
  const out = [v.sph, v.halo];
  // the glow is the fourth extra of a plain session (`PLAIN.agent`)
  (v.extras || []).forEach((/** @type {any} */ e, /** @type {number} */ i) => { if (i !== 3) out.push(e.obj); });
  if (v.colArmature) out.push(v.colArmature.base, v.colArmature.cap);
  return out;
}

/**
 * Whether a column wears its ornaments at this image, even faintly: only then are they sized
 * and dressed. Moves their fade on.
 *
 * @param {any} v the objects of a session @param {number} headPx its head, in px on screen
 * @param {number} dt ms
 */
export function wearsHead(v, headPx, dt) {
  const g = /** @type {any} */ (graph);
  const picked = g.hoverNode === v.n || g.hlNode === v.n
    || (g.sheetSession != null && v.n.sess?.session_id === g.sheetSession);
  const bare = !!rendered().circuit;
  v.headNear = !bare && viewZoomedIn() && headNear(!!v.headNear, headPx);
  const target = !bare && (v.headNear || picked) ? 1 : 0;
  // a column first seen is dressed as it should be, without a fade
  v.headLevel = bare || v.headLevel === undefined ? target : headLevel(v.headLevel, target, dt);
  return v.headLevel > 0;
}

/**
 * Gives the ornaments of a column the presence `wearsHead` found; once hidden, they stay so.
 *
 * @param {any} v
 */
export function dressHead(v) {
  const bare = v.headLevel === 0;
  if (bare && v.headBare) return;
  v.headBare = bare;
  for (const o of ornaments(v)) {
    const m = o && o.material;
    if (!m) continue;
    // the rendering repaints some opacities only when they change: keep what it last asked
    if (m.opacity !== m.userData.faded) m.userData.full = m.opacity;
    m.opacity = m.userData.faded = m.userData.full * v.headLevel;
    m.visible = v.headLevel > 0;
  }
}
