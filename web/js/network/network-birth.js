
import { shownOf, veil } from './network-sieve.js';

// New objects spawn at opacity 1 before first paint; keep hidden until painted, then fade in.
export const FADE_MS = 600;

/** @typedef {import('./network-facts.js').SceneNode} SceneNode */
// ne: null before first paint, fade start ms while fading, undefined once born.
/**
 * @typedef {{ n: SceneNode, grp: any, ne?: number | null, faded?: boolean, veiled?: boolean }} VizEntry
 */
/** Three.js material fade fields in userData. @typedef {{ opacity: number, visible?: boolean, userData: { fonduBase?: number, fonduPose?: number, lotted?: boolean } }} FadeMaterial */
/** Cloned material for a departing ghost. @typedef {FadeMaterial & { clone: () => OwnedMaterial, dispose: () => void }} OwnedMaterial */

// Skip world-matrix updates for hidden LOD/lotted children until shown.
/**
 * @param {any} grp
 */
export function restWhileHidden(grp) {
  grp.traverse((/** @type {any} */ o) => {
    if (o === grp || o.children.length || !o.matrixAutoUpdate) return;
    const usual = o.updateMatrixWorld;
    o.updateMatrixWorld = function (/** @type {boolean} */ force) {
      if (o.visible && o.material?.visible !== false) usual.call(o, force);
    };
  });
}

/**
 * @template {object} V
 * @param {V} v
 * @param {any} grp
 * @returns {V}
 */
export function born(v, grp) {
  Object.assign(v, { grp, ne: null });
  restWhileHidden(grp);
  grp.visible = false;
  return v;
}

// Restore pre-fade opacity before multiplying so fade does not accumulate across frames.
/**
 * @param {VizEntry} v
 * @param {number} t
 */
export function melt(v, t) {
  const shown = shownOf(v.n.id);
  if (v.ne === undefined && shown === 1 && !v.faded) return;
  if (v.ne === null) { v.ne = t; v.grp.visible = true; }
  const birth = v.ne === undefined ? 1 : Math.min(1, (t - v.ne) / FADE_MS);
  if (birth >= 1) v.ne = undefined;
  if (!!v.veiled !== shown <= 0) { v.veiled = shown <= 0; veil(v.grp, v.veiled); v.grp.visible = !v.veiled; }
  v.faded = shown < 1;
  if (v.veiled) return;
  const f = birth * shown;
  v.grp.traverse((/** @type {{ material?: FadeMaterial }} */ o) => {
    const m = o.material;
    if (!m) return;
    const u = m.userData;
    if (u.fonduPose !== undefined && m.opacity === u.fonduPose && u.fonduBase !== undefined) m.opacity = u.fonduBase;
    if (f >= 1) { delete u.fonduBase; delete u.fonduPose; return; }
    u.fonduBase = m.opacity;
    m.opacity *= f;
    u.fonduPose = m.opacity;
  });
}

// Clone departing group because the 3D library removes the original immediately.
/**
 * @param {any} scene
 * @param {any} grp
 */
export function fadeInPlace(scene, grp) {
  if (!grp || !grp.visible) return;
  const ghost = grp.clone();
  /** @type {Array<[OwnedMaterial, number]>} */ const materials = [];
  ghost.traverse((/** @type {{ raycast: () => void, material?: OwnedMaterial }} */ o) => {
    o.raycast = () => {};
    if (!o.material) return;
    o.material = o.material.clone();
    // Re-enable lotted objects (e.g. city columns) on the standalone ghost.
    if (o.material.userData.lotted) o.material.visible = true;
    materials.push([o.material, o.material.opacity]);
  });
  scene.add(ghost);
  const from = performance.now();
  const step = (/** @type {number} */ t) => {
    const left = 1 - (t - from) / FADE_MS;
    if (left > 0) {
      for (const [m, opacity] of materials) m.opacity = opacity * Math.min(1, left);
      requestAnimationFrame(step);
      return;
    }
    scene.remove(ghost);
    for (const [m] of materials) m.dispose();
  };
  requestAnimationFrame(step);
}
