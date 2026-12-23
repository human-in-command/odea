/*
 * Odea v2 — the user's interface, network-render-kit.js:
 * what the renderings of the Network scene share: the material and glow-blending helpers.
 * Stateless.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { graph } from './network-graph.js';
import { paletteScene } from './network-palette.js';

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */

// -- scene renderings ---------------------------------------------
//
// The goal: compare several renderings LIVE, on real data. A rendering changes ONLY the
// representation (materials, shapes, glow, background, animation): data, forces, controls,
// panels, hover and labels are shared. Each rendering makes the three objects of a session,
// a human and a thread with the SAME fields (`sph`, `halo`, `ring`, `faces`, `edges`) that
// the `breathe` loop and hover read; what it adds lives in `extras` ({ obj, k }: scaled like
// the ball, k in radii) and animates in `anime`. `peindre*` sets opacities and colors
// according to the state (listening, dimmed by hover); `scene` sets background, mist and
// glow. The choice is kept in the browser (`odea.rendu`).

/** @param {Lib3d} V @param {object} o */
export function mat(V, o) { return new V.THREE.MeshBasicMaterial({ transparent: true, ...o }); }

/**
 * Glow blending: additive on ink (light adds up), normal on pearl (no whitening).
 * @param {Lib3d} V
 */
export function mix(V) { return paletteScene().additif ? V.THREE.AdditiveBlending : V.THREE.NormalBlending; }

/**
 * Only an ended session pales; an open one its machine does not reach still reads.
 * @param {{n?: {sess?: {state?: string}|null}|null}} v
 */
export function sessionEnded(v) {
  return !!(v.n && v.n.sess && v.n.sess.state === 'ended');
}

/** @param {number} T */
export function colorTemp(T) {
  // the cast: `network-graph.js` starts `graph.V` at `null`
  const V = /** @type {{ THREE: { Color: new (c: string) => { lerp: (b: unknown, t: number) => { getHexString: () => string } } } }} */ (/** @type {unknown} */ (graph.V));
  const E = paletteScene().chaleur;
  const q = Math.round(Math.max(0, Math.min(1, T)) * 8) / 8;
  const x = q * (E.length - 1);
  const i = Math.min(E.length - 2, Math.floor(x));
  const c = new V.THREE.Color(E[i]).lerp(new V.THREE.Color(E[i + 1]), x - i);
  return '#' + c.getHexString();
}
