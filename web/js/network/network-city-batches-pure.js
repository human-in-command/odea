// @ts-check
/*
 * Odea v2 — network-city-batches-pure.js: many copies of one shape gathered into as few lots as
 * they have opacities, so that each lot is drawn at once: the color goes with each vertex, the
 * opacity with the lot.
 *
 * Pure logic: neither DOM nor network.
 */

/** Opacities closer than this share a lot. */
const STEP = 0.02;

/**
 * `wTop`, when given, is the width at the top of the shape, `w` being then the one at its
 * bottom; the shape runs from 0 down to -1. `bx` and `bz` lean it: how far its bottom lies
 * from its top. `shaded` gives each side of the shape its own tint, for some relief.
 * @typedef {{x: number, y: number, z: number, w: number, wTop?: number, h: number,
 *   bx?: number, bz?: number, shaded?: boolean,
 *   color: {r: number, g: number, b: number}, opacity: number}} Copy
 * @typedef {{opacity: number, position: Float32Array, color: Float32Array,
 *   uv: Float32Array|null}} Lot
 */

/** @param {Copy} c */
const level = (c) => Math.round(Math.max(0, Math.min(1, c.opacity)) / STEP);

/**
 * What the lots of these copies depend on: when it does not change, nothing is redrawn.
 * @param {Copy[]} copies
 */
export function lotsSignature(copies) {
  let out = '';
  for (const c of copies) {
    out += `${c.x.toFixed(1)},${c.y.toFixed(1)},${c.z.toFixed(1)},${c.w},${c.wTop},${c.bx},${c.bz},${c.h.toFixed(1)},`
      + `${c.color.r.toFixed(3)},${c.color.g.toFixed(3)},${c.color.b.toFixed(3)},${level(c)};`;
  }
  return out;
}

/**
 * A tint per triangle of a shape, from the side it faces: the same for both triangles of a
 * side.
 * @param {ArrayLike<number>} shape
 */
function faceShades(shape) {
  const out = [];
  for (let i = 0; i < shape.length; i += 9) {
    const a = i + 3, b = i + 6;
    const ux = shape[a] - shape[i], uy = shape[a + 1] - shape[i + 1], uz = shape[a + 2] - shape[i + 2];
    const vx = shape[b] - shape[i], vy = shape[b + 1] - shape[i + 1], vz = shape[b + 2] - shape[i + 2];
    const nx = uy * vz - uz * vy, nz = ux * vy - uy * vx;
    out.push(0.84 + 0.16 * Math.cos(Math.atan2(nz, nx) - 0.9));
  }
  return out;
}

/**
 * The lots of the copies of a shape, each copy widened by `w`, raised by `h` and set at its
 * place. A copy too faint to show is left out.
 * @param {ArrayLike<number>} shape the vertices of the shape, three numbers each
 * @param {ArrayLike<number>|null} uv its texture coordinates, two numbers per vertex
 * @param {Copy[]} copies
 * @returns {Lot[]}
 */
export function lotsOf(shape, uv, copies) {
  /** @type {Map<number, Copy[]>} */ const byLevel = new Map();
  for (const c of copies) {
    const l = level(c);
    if (!l) continue;
    let lot = byLevel.get(l);
    if (!lot) byLevel.set(l, lot = []);
    lot.push(c);
  }
  const shade = faceShades(shape);
  return [...byLevel].map(([l, list]) => {
    const position = new Float32Array(shape.length * list.length), color = new Float32Array(position.length);
    const coords = uv ? new Float32Array(uv.length * list.length) : null;
    list.forEach((c, k) => {
      const at = k * shape.length;
      for (let i = 0; i < shape.length; i += 3) {
        const w = c.wTop === undefined ? c.w : c.wTop + (c.wTop - c.w) * shape[i + 1];
        position[at + i] = c.x + shape[i] * w - (c.bx || 0) * shape[i + 1];
        position[at + i + 1] = c.y + shape[i + 1] * c.h;
        position[at + i + 2] = c.z + shape[i + 2] * w - (c.bz || 0) * shape[i + 1];
        const tint = c.shaded ? shade[Math.floor(i / 9)] : 1;
        color[at + i] = c.color.r * tint; color[at + i + 1] = c.color.g * tint; color[at + i + 2] = c.color.b * tint;
      }
      if (coords && uv) coords.set(uv, k * uv.length);
    });
    return { opacity: l * STEP, position, color, uv: coords };
  });
}
