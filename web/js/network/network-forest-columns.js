// @ts-check

import { levelSides } from './network-level-shape-pure.js';
import { lightProjectColor } from './network-view-colors-pure.js';
import { sessionSign, signFactsOf } from './network-signs-pure.js';
import { GLASS_BASE, sideShade, STRIPE_OPACITY } from './network-forest-look-pure.js';
import { piecesOf, strengthOf, stripeCount, STRIPE_PITCH } from './network-forest-columns-pure.js';
import { UNIT } from './network-forest-camera-pure.js';
import { chainsOf } from './network-forest-columns-pure.js';

const ROUND_SIDES = 24;
const LAYER_FACTOR = { work: 1, rest: 0.55 };
const UNKNOWN_LAYER = 0.4;

/** @type {Map<number, { x: number, y: number }[]>} */
const outlines = new Map();

/**
 * @param {import('./network-forest-columns-pure.js').Life} life
 * @param {number} nowMs
 * @returns {'hibernated' | 'working' | 'note' | 'warm' | 'cold'}
 */
export function presentSignOf(life, nowMs) {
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
 * @returns {{ x: number, y: number }[]} the flat sides of a level, round when it has none; computed once per count
 */
function outlineOf(level) {
  const n = levelSides(level) || ROUND_SIDES;
  let outline = outlines.get(n);
  if (!outline) {
    outline = [];
    for (let i = 0; i < n; i++) {
      const a = (2 * Math.PI * i) / n;
      outline.push({ x: Math.cos(a), y: Math.sin(a) });
    }
    outlines.set(n, outline);
  }
  return outline;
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
 * @returns {{ pos: number[], col: number[] }} an empty batch of corners and colors
 */
const batch = () => ({ pos: /** @type {number[]} */ ([]), col: /** @type {number[]} */ ([]) });

/**
 * @param {{ pos: number[], col: number[] }} out the batch the sides are added to
 * @param {{ x: number, z: number }} place
 * @param {{ x: number, y: number }[]} outline
 * @param {number} r
 * @param {number} y0
 * @param {number} y1
 * @param {any} color the color of the column, lit per side when shaded
 * @param {boolean} shaded whether the sides take the light
 */
function appendPrism(out, place, outline, r, y0, y1, color, shaded) {
  const n = outline.length;
  const put = (/** @type {{ x: number, y: number }} */ p, /** @type {number} */ y, /** @type {number} */ s) => {
    out.pos.push(place.x + p.x * r, y, place.z + p.y * r);
    out.col.push(color.r * s, color.g * s, color.b * s);
  };
  for (let i = 0; i < n; i++) {
    const p = outline[i], q = outline[(i + 1) % n], s = shaded ? sideShade(p, q) : 1;
    put(p, y0, s); put(q, y0, s); put(q, y1, s);
    put(p, y0, s); put(q, y1, s); put(p, y1, s);
  }
}

/**
 * @param {{ pos: number[], col: number[] }} out the batch the rings are added to
 * @param {{ x: number, z: number }} place
 * @param {{ x: number, y: number }[]} outline
 * @param {number} r
 * @param {number} y0
 * @param {number} y1
 * @param {any} color
 */
function appendStripes(out, place, outline, r, y0, y1, color) {
  const count = stripeCount(y1 - y0);
  const n = outline.length;
  for (let s = 1; s <= count; s++) {
    const y = y0 + s * STRIPE_PITCH;
    for (let i = 0; i < n; i++) {
      for (const c of [outline[i], outline[(i + 1) % n]]) {
        out.pos.push(place.x + c.x * r, y, place.z + c.y * r);
        out.col.push(color.r, color.g, color.b);
      }
    }
  }
}

/**
 * @param {any} THREE
 * @param {any} group
 * @param {{ pos: number[], col: number[] }} out
 * @param {any} material
 * @param {number} order the pass the mesh is drawn in
 */
function addMesh(THREE, group, out, material, order) {
  if (out.pos.length === 0) return;
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute('position', new THREE.BufferAttribute(new Float32Array(out.pos), 3));
  geometry.setAttribute('color', new THREE.BufferAttribute(new Float32Array(out.col), 3));
  const object = new THREE.Mesh(geometry, material);
  object.renderOrder = order;
  group.add(object);
}

/**
 * @param {any} THREE
 * @param {any} group
 * @param {{ pos: number[], col: number[] }} out
 */
function addRings(THREE, group, out) {
  if (out.pos.length === 0) return;
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute('position', new THREE.BufferAttribute(new Float32Array(out.pos), 3));
  geometry.setAttribute('color', new THREE.BufferAttribute(new Float32Array(out.col), 3));
  group.add(new THREE.LineSegments(geometry, new THREE.LineBasicMaterial({ vertexColors: true, transparent: true, opacity: STRIPE_OPACITY })));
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
  const endedSolid = batch(), liveSolid = batch(), glass = batch(), rings = batch();
  for (const chain of input.chains) {
    const place = input.places.get(chain[0].code);
    if (!place) continue;
    const present = chain.find((l) => l.startMs <= input.nowMs && l.endMs > input.nowMs) || null;
    const sign = present ? presentSignOf(present, input.nowMs) : null;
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
      const isGlass = present !== null && piece.code === present.code && piece.kind === 'live'
        && (sign === 'cold' || sign === 'hibernated');
      if (isGlass) {
        appendPrism(glass, place, outline, r, y0, y1, color, false);
        if (sign === 'hibernated') appendStripes(rings, place, outline, r, y0, y1, color);
      } else {
        appendPrism(piece.ended ? endedSolid : liveSolid, place, outline, r, y0, y1, color, true);
      }
    }
  }
  const solid = () => new THREE.MeshBasicMaterial({ vertexColors: true, side: THREE.DoubleSide });
  addMesh(THREE, group, endedSolid, solid(), 0);
  addMesh(THREE, group, liveSolid, solid(), 1);
  addMesh(THREE, group, glass, new THREE.MeshBasicMaterial({ vertexColors: true, transparent: true, opacity: GLASS_BASE, depthWrite: false, side: THREE.DoubleSide }), 2);
  addRings(THREE, group, rings);
}
