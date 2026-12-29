
import { paletteScene } from './network-palette.ts';

export function mat(V: { THREE: { MeshBasicMaterial: new (o: Record<string, unknown>) => unknown } }, o: Record<string, unknown>) {
  return new V.THREE.MeshBasicMaterial({ transparent: true, ...o });
}

// Additive blending on dark ground; normal on light so glow never washes out.
export function mix(V: { THREE: { AdditiveBlending: unknown; NormalBlending: unknown } }) {
  return paletteScene().additif ? V.THREE.AdditiveBlending : V.THREE.NormalBlending;
}

// Only ended sessions fade; open unreachable ones remain readable.
export function sessionEnded(v: { n?: { sess?: { state?: string } | null } | null }) {
  return !!(v.n && v.n.sess && v.n.sess.state === 'ended');
}
