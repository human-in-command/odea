// @ts-check

import { levelSection } from './network-level-shape-pure.js';
import { lightProjectColor } from './network-view-colors-pure.js';
import { sessionSign, signFactsOf } from './network-signs-pure.js';
import { piecesOf, strengthOf, stripeCount, STRIPE_PITCH } from './network-forest-columns-pure.js';
import { UNIT } from './network-forest-camera-pure.js';
import { chainsOf } from './network-forest-columns-pure.js';

const OUTLINE = 48;
const LAYER_FACTOR = { work: 1, rest: 0.55 };
const UNKNOWN_LAYER = 0.4;

/**
 * @param {import('./network-forest-columns-pure.js').Life} life
 * @param {number} nowMs
 * @returns {'hibernated' | 'working' | 'note' | 'warm' | 'cold'}
 */
function presentSignOf(life, nowMs) {
  return sessionSign(signFactsOf(life.sess, life.working), life.lifetimeMin, nowMs);
}

/**
 * @param {any} group
 */
export function clearColumns(group) {
  for (const child of [...group.children]) {
    child.geometry?.dispose();
    child.material?.dispose();
    group.remove(child);
  }
}

/**
 * @param {number} t
 * @param {number} nowMs
 * @returns {number} the height of an instant, the present at zero
 */
export const heightOf = (t, nowMs) => ((t - nowMs) / 60000) * UNIT;

/**
 * @param {string | null} level
 * @returns {{ x: number, y: number }[]} the outline of a level, sampled
 */
function outlineOf(level) {
  const pts = levelSection(level).points;
  const out = [];
  for (let i = 0; i < OUTLINE; i++) out.push(pts[Math.round((i * pts.length) / OUTLINE) % pts.length]);
  return out;
}

/**
 * @param {any} THREE
 * @param {string} hex
 * @param {boolean} light
 * @param {number} k strength, 1 at full
 * @param {any} ground the ground color
 * @returns {any} the color of a piece
 */
function colorOf(THREE, hex, light, k, ground) {
  const base = (light ? lightProjectColor(hex) : null) || hex;
  return new THREE.Color(base).lerp(ground, 1 - Math.max(0, Math.min(1, k)));
}

/**
 * @param {{ x: number, z: number }} place
 * @param {{ x: number, y: number }[]} outline
 * @param {number} r
 * @param {number} y0
 * @param {number} y1
 * @returns {Float32Array}
 */
function prism(place, outline, r, y0, y1) {
  const n = outline.length;
  const a = new Float32Array(n * 18);
  let k = 0;
  const put = (/** @type {{ x: number, y: number }} */ p, /** @type {number} */ y) => {
    a[k++] = place.x + p.x * r;
    a[k++] = y;
    a[k++] = place.z + p.y * r;
  };
  for (let i = 0; i < n; i++) {
    const p = outline[i], q = outline[(i + 1) % n];
    put(p, y0); put(q, y0); put(q, y1);
    put(p, y0); put(q, y1); put(p, y1);
  }
  return a;
}

/**
 * @param {any} THREE
 * @param {any} group
 * @param {Float32Array} positions
 * @param {any} material
 */
function addMesh(THREE, group, positions, material) {
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute('position', new THREE.BufferAttribute(positions, 3));
  group.add(new THREE.Mesh(geometry, material));
}

/**
 * @param {any} THREE
 * @param {any} group
 * @param {{ x: number, z: number }} place
 * @param {{ x: number, y: number }[]} outline
 * @param {number} r
 * @param {number} y0
 * @param {number} y1
 * @param {any} color
 */
function stripes(THREE, group, place, outline, r, y0, y1, color) {
  const count = stripeCount(y1 - y0);
  const n = outline.length;
  const positions = new Float32Array(count * n * 6);
  let k = 0;
  for (let s = 1; s <= count; s++) {
    const y = y0 + s * STRIPE_PITCH;
    for (let i = 0; i < n; i++) {
      const p = outline[i], q = outline[(i + 1) % n];
      positions.set([place.x + p.x * r, y, place.z + p.y * r, place.x + q.x * r, y, place.z + q.y * r], k);
      k += 6;
    }
  }
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute('position', new THREE.BufferAttribute(positions, 3));
  group.add(new THREE.LineSegments(geometry, new THREE.LineBasicMaterial({ color, transparent: true, opacity: 0.3 })));
}

/**
 * @param {any} THREE
 * @param {any} group
 * @param {{ chains: import('./network-forest-columns-pure.js').Life[][], nowMs: number, from: number,
 *   places: Map<string, { x: number, z: number }>, tints: Map<string, string>, light: boolean, ground: string }} input
 */
export function drawColumns(THREE, group, input) {
  clearColumns(group);
  const ground = new THREE.Color(input.ground);
  for (const chain of input.chains) {
    const place = input.places.get(chain[0].code);
    if (!place) continue;
    const present = chain.find((l) => l.startMs <= input.nowMs && l.endMs > input.nowMs) || null;
    const last = Math.min(Math.max(...chain.map((l) => l.endMs)), input.nowMs);
    for (const piece of piecesOf(chain, Math.max(chain[0].startMs, input.from), last, input.nowMs)) {
      const life = chain.find((l) => l.code === piece.code);
      const hex = life ? input.tints.get(life.sess.repo) : undefined;
      if (!hex) continue;
      const layer = piece.layer ? LAYER_FACTOR[piece.layer] : UNKNOWN_LAYER;
      const k = strengthOf(piece) * layer;
      const color = colorOf(THREE, hex, input.light, k, ground);
      const outline = outlineOf(piece.kind === 'thread' ? null : piece.level);
      const r = piece.width / 2;
      const y0 = heightOf(piece.fromMs, input.nowMs), y1 = heightOf(piece.toMs, input.nowMs);
      const glass = present !== null && piece.code === present.code && piece.kind === 'live'
        && ['cold', 'hibernated'].includes(presentSignOf(present, input.nowMs));
      if (glass) {
        addMesh(THREE, group, prism(place, outline, r, y0, y1), new THREE.MeshBasicMaterial({ color, transparent: true, opacity: 0.12, depthWrite: false, side: THREE.DoubleSide }));
        if (presentSignOf(present, input.nowMs) === 'hibernated') stripes(THREE, group, place, outline, r, y0, y1, color);
      } else {
        addMesh(THREE, group, prism(place, outline, r, y0, y1), new THREE.MeshBasicMaterial({ color, side: THREE.DoubleSide }));
      }
    }
  }
}
