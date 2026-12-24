/*
 * Odea v2 — the user's interface, network-birth.js:
 * the birth and fade of a node of the Network view: hidden until its first painting, then
 * fades in (`FADE_MS`); the quick filter fades it out and back. Stateless: the state lives
 * on the node's viz entry (`ne`, `faded`, `veiled`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { shownOf, veil } from './network-sieve.js';

// -- birth of a node ---------------------------------------------------
//
// A new object comes out of its factory with the default opacities of its materials (sprites
// at 1); painting (`breathe`) only passes at the next frame. So it is hidden until its first
// painting, then fades in (`FADE_MS`), and so do its lines (`linkMaterial`, `l.__fondu`).
export const FADE_MS = 600;

/** @typedef {import('./network-facts.js').SceneNode} SceneNode */
/**
 * The viz entry of a node: its node, its three.js group (`grp`, a library object), and the
 * birth state: `ne` is null before the first painting, the time of the start of the fade
 * while it fades, undefined once born.
 * @typedef {{ n: SceneNode, grp: any, ne?: number | null, faded?: boolean, veiled?: boolean }} VizEntry
 */
/** A three.js material, as the fade reads it: its opacity, and what the fade keeps in `userData`. @typedef {{ opacity: number, visible?: boolean, userData: { fonduBase?: number, fonduPose?: number, lotted?: boolean } }} FadeMaterial */
/** A material of a copy made for a leaving node: it can be cloned and disposed. @typedef {FadeMaterial & { clone: () => OwnedMaterial, dispose: () => void }} OwnedMaterial */

/**
 * The library works out where every object of the scene stands at each image, shown or not. Most
 * objects of a node are hidden (drawn in lots, or kept for close by): they skip it while they
 * are, and take their place again at the image that shows them.
 *
 * @param {any} grp the objects of the node (three.js group, a library object)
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
 * @param {V} v the node's viz entry (the caller's record: `grp` and `ne` are set here)
 * @param {any} grp the objects of the node (three.js group, a library object)
 * @returns {V}
 */
export function born(v, grp) {
  Object.assign(v, { grp, ne: null });
  restWhileHidden(grp);
  grp.visible = false;
  return v;
}

/**
 * After painting the frame: the opacity of each material of the node × the elapsed share of
 * the fade. What painting did not set again this frame restarts from its pre-fade value
 * (otherwise the factor would accumulate).
 * @param {VizEntry} v the node's viz entry (`n`, `grp`, `ne`, `faded`, `veiled`)
 * @param {number} t the frame's time, in ms
 */
export function melt(v, t) {
  const shown = shownOf(v.n.id);   // the quick filter fades a node out, and back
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
    const u = m.userData;   // three.js material userData: the fade's own fields
    if (u.fonduPose !== undefined && m.opacity === u.fonduPose && u.fonduBase !== undefined) m.opacity = u.fonduBase;
    if (f >= 1) { delete u.fonduBase; delete u.fonduPose; return; }
    u.fonduBase = m.opacity;
    m.opacity *= f;
    u.fonduPose = m.opacity;
  });
}

/**
 * A node that leaves fades where it stood: a copy of its objects stays in the scene for the
 * time of the fade, since the library drops the node's own at once.
 *
 * @param {any} scene the three.js scene (a library object)
 * @param {any} grp the objects of the departing node (a three.js group, a library object)
 */
export function fadeInPlace(scene, grp) {
  if (!grp || !grp.visible) return;
  const ghost = grp.clone();
  /** @type {Array<[OwnedMaterial, number]>} */ const materials = [];
  ghost.traverse((/** @type {{ raycast: () => void, material?: OwnedMaterial }} */ o) => {
    o.raycast = () => {};
    if (!o.material) return;
    o.material = o.material.clone();
    // what was drawn in a lot (the city's columns) is drawn by the copy itself again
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
