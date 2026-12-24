// @ts-check

import { clamp, DISTANCE } from './network-forest-camera-pure.js';

export const GLASS_BASE = 0.12;
export const STRIPE_OPACITY = 0.3;
export const SUN = { x: -0.631, z: 0.733 };
export const FRAME_MIN = 1300;
export const FRAME_SPREAD = 1.8;
export const PICK_RADIUS = 14;
export const SIGN_WORKING = { world: 24, min: 7.5, max: 18 };
export const SIGN_REST = { world: 13, min: 4, max: 12 };
export const VIVID_MIN = 27;
export const PALE_MIN = 48;

/**
 * @param {number} edge0
 * @param {number} edge1
 * @param {number} x
 * @returns {number} the smooth step of x between the two edges, 0 to 1
 */
export function smoothstep(edge0, edge1, x) {
  const t = clamp((x - edge0) / (edge1 - edge0), 0, 1);
  return t * t * (3 - 2 * t);
}

/**
 * @param {{ x: number, y: number }} p
 * @param {{ x: number, y: number }} q
 * @returns {number} the light of a side of the outline, from 0.3 in shadow to 1 in the sun
 */
export function sideShade(p, q) {
  const nx = p.x + q.x, nz = p.y + q.y;
  const len = Math.hypot(nx, nz) || 1;
  return 0.3 + 0.7 * Math.max(0, (nx * SUN.x + nz * SUN.z) / len);
}

/**
 * @param {boolean} working the sign of a session at work
 * @param {number} pxPerUnit the pixels of the screen per unit of the scene, at the sign
 * @returns {number} the radius of the sign on the screen, in pixels, between its two limits
 */
export function signRadius(working, pxPerUnit) {
  const s = working ? SIGN_WORKING : SIGN_REST;
  return clamp(s.world * pxPerUnit, s.min, s.max);
}

/**
 * @param {number} ageMin minutes since the message
 * @returns {number} 1 while the message is vivid, 0 once it is pale
 */
export function vividness(ageMin) {
  return 1 - smoothstep(VIVID_MIN, PALE_MIN, ageMin);
}

/**
 * @param {number} ageMin minutes since the message
 * @param {boolean} author whether the line is the one of the author
 * @returns {number} the opacity of a line of a message: the author's is stronger, and both fade, never to nothing
 */
export function messageOpacity(ageMin, author) {
  const vivid = vividness(ageMin);
  const top = author ? 0.85 : 0.5, pale = author ? 0.28 : 0.14;
  return pale + (top - pale) * vivid;
}

/**
 * @param {number} ageMin minutes since the discussion's node was written
 * @returns {number} the opacity of a node: vivid, then pale, never gone
 */
export function nodeOpacity(ageMin) {
  const vivid = vividness(ageMin);
  return 0.4 + 0.5 * vivid;
}

/**
 * @param {{ id: string, x: number, y: number }[]} points
 * @param {number} x
 * @param {number} y
 * @param {number} radius
 * @returns {string | null} the id of the point nearest to the pixel, within the radius, or null
 */
export function pickNearest(points, x, y, radius) {
  let best = null, bestD = radius;
  for (const p of points) {
    const d = Math.hypot(p.x - x, p.y - y);
    if (d <= bestD) { bestD = d; best = p.id; }
  }
  return best;
}

/**
 * @param {{ x: number, z: number }[]} points the places to frame
 * @returns {{ x: number, z: number, d: number } | null} the centre and the distance that show them, null when there are none
 */
export function frameOfPoints(points) {
  if (!points.length) return null;
  const xs = points.map((p) => p.x), zs = points.map((p) => p.z);
  const spanX = Math.max(...xs) - Math.min(...xs), spanZ = Math.max(...zs) - Math.min(...zs);
  return {
    x: (Math.max(...xs) + Math.min(...xs)) / 2,
    z: (Math.max(...zs) + Math.min(...zs)) / 2,
    d: clamp(Math.hypot(spanX, spanZ) * FRAME_SPREAD, FRAME_MIN, DISTANCE.recentre),
  };
}
