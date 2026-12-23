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
 * bottom; the shape runs from 0 down to -1.
 * @typedef {{x: number, y: number, z: number, w: number, wTop?: number, h: number,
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
    out += `${c.x.toFixed(1)},${c.y.toFixed(1)},${c.z.toFixed(1)},${c.w},${c.wTop},${c.h.toFixed(1)},`
      + `${c.color.r.toFixed(3)},${c.color.g.toFixed(3)},${c.color.b.toFixed(3)},${level(c)};`;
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
  return [...byLevel].map(([l, list]) => {
    const position = new Float32Array(shape.length * list.length), color = new Float32Array(position.length);
    const coords = uv ? new Float32Array(uv.length * list.length) : null;
    list.forEach((c, k) => {
      const at = k * shape.length;
      for (let i = 0; i < shape.length; i += 3) {
        const w = c.wTop === undefined ? c.w : c.wTop + (c.wTop - c.w) * shape[i + 1];
        position[at + i] = c.x + shape[i] * w;
        position[at + i + 1] = c.y + shape[i + 1] * c.h;
        position[at + i + 2] = c.z + shape[i + 2] * w;
        color[at + i] = c.color.r; color[at + i + 1] = c.color.g; color[at + i + 2] = c.color.b;
      }
      if (coords && uv) coords.set(uv, k * uv.length);
    });
    return { opacity: l * STEP, position, color, uv: coords };
  });
}
