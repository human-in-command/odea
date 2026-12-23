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
/**
 * @param {any} v the node's viz entry
 * @param {any} grp the objects of the node (three.js group)
 * @returns {any}
 */
export function born(v, grp) {
  v.grp = grp; v.ne = null;
  grp.visible = false;
  return v;
}

/**
 * After painting the frame: the opacity of each material of the node × the elapsed share of
 * the fade. What painting did not set again this frame restarts from its pre-fade value
 * (otherwise the factor would accumulate).
 * @param {any} v the node's viz entry (`n`, `grp`, `ne`, `faded`, `veiled`)
 * @param {number} t the frame's time, in ms
 */
export function melt(v, t) {
  const shown = shownOf(v.n.id);   // the quick filter fades a node out, and back
  if (v.ne === undefined && shown === 1 && !v.faded) return;
  if (v.ne === null) { v.ne = t; v.grp.visible = true; }
  const birth = v.ne === undefined ? 1 : Math.min(1, (t - v.ne) / FADE_MS);
  if (birth >= 1) v.ne = undefined;
  if (!!v.veiled !== shown <= 0) { v.veiled = shown <= 0; veil(v.grp, v.veiled); }
  v.faded = shown < 1;
  if (v.veiled) return;
  const f = birth * shown;
  v.grp.traverse((/** @type {any} */ o) => {
    const m = o.material;
    if (!m) return;
    const u = m.userData;   // three.js material userData: an open bag of fields
    if (u.fonduPose !== undefined && m.opacity === u.fonduPose) m.opacity = u.fonduBase;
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
 * @param {any} scene @param {any} grp the objects of the departing node
 */
export function fadeInPlace(scene, grp) {
  if (!grp || !grp.visible) return;
  const ghost = grp.clone();
  /** @type {[any, number][]} */ const materials = [];
  ghost.traverse((/** @type {any} */ o) => {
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
