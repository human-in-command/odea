
import { paletteScene } from './network-palette.js';

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */

/** @param {Lib3d} V @param {object} o */
export function mat(V, o) { return new V.THREE.MeshBasicMaterial({ transparent: true, ...o }); }

/**
 * Additive blending on dark ground; normal on light so glow never washes out.
 * @param {Lib3d} V
 */
export function mix(V) { return paletteScene().additif ? V.THREE.AdditiveBlending : V.THREE.NormalBlending; }

/**
 * Only ended sessions fade; open unreachable ones remain readable.
 * @param {{n?: {sess?: {state?: string}|null}|null}} v
 */
export function sessionEnded(v) {
  return !!(v.n && v.n.sess && v.n.sess.state === 'ended');
}
