// @ts-check

import { clamp, DISTANCE } from './network-forest-camera-pure.js';

export const FRAME_MIN = 1300;
export const FRAME_SPREAD = 1.8;
export const PICK_RADIUS = 14;

/**
 * @param {number} fk the focus now, from 0 to 1
 * @param {number} target 1 while a choice is made, else 0
 * @param {number} dt the time of the frame, in milliseconds
 * @param {boolean} reduced whether less motion is asked: the focus then jumps to its target
 * @returns {number} the focus of the frame
 */
export function focusStep(fk, target, dt, reduced) {
  if (reduced) return target;
  return Math.min(1, Math.max(0, fk + Math.sign(target - fk) * Math.min(dt, 50) / 240));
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

/**
 * @param {{ isConnected: boolean, offsetParent: unknown }} root the view's element
 * @returns {boolean} whether the view is in the document and shown: its drawing and its keys follow
 */
export function viewShown(root) {
  return root.isConnected === true && root.offsetParent !== null;
}

/**
 * @param {{ flying: boolean, framing: boolean, zooming: boolean, instantMoving: boolean,
 *   focusMoving: boolean, dosageMoving: boolean, dirty: boolean }} state
 * @returns {boolean} whether the render loop must schedule another animation frame
 */
export function forestStepActive(state) {
  return state.flying || state.framing || state.zooming || state.instantMoving
    || state.focusMoving || state.dosageMoving || state.dirty;
}
