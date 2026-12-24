// @ts-check

import { DRAG_TURN_DEG_PER_PX, PINCH_ZOOM, WHEEL_ZOOM_PER_PX, ZOOM_EASE_MS } from './network-view-gestures-pure.js';

export const CIRCUIT_NEAREST = 130, CIRCUIT_FARTHEST = 6000, CIRCUIT_EL_MIN = 8, CIRCUIT_EL_MAX = 85;
const PAGE_FOV = 32;
const LINE_PX = 32, MOST_PX = 240, MOST_LEFT = 1.6, PINCH_BELOW_PX = 40;
const RAD = Math.PI / 180;

/** @typedef {{x: number, y: number, z: number}} Point */

const clamp = (/** @type {number} */ v, /** @type {number} */ least, /** @type {number} */ most) => Math.min(most, Math.max(least, v));

/**
 * @param {number} left the zoom still to play, as a logarithm of the distance
 * @param {{deltaY: number, deltaMode?: number, ctrlKey?: boolean}} wheel
 */
export function wheelZoom(left, { deltaY, deltaMode = 0, ctrlKey = false }) {
  const px = clamp(deltaMode === 1 ? deltaY * LINE_PX : deltaY, -MOST_PX, MOST_PX);
  return pinchZoom(left, px * (ctrlKey && Math.abs(px) < PINCH_BELOW_PX ? PINCH_ZOOM : WHEEL_ZOOM_PER_PX));
}

/** @param {number} left @param {number} log */
export function pinchZoom(left, log) { return clamp(left + log, -MOST_LEFT, MOST_LEFT); }

/** @param {number} left @param {number} dt ms @param {boolean} reduced */
export function zoomPlayed(left, dt, reduced) {
  if (reduced || Math.abs(left) < 0.002) return left;
  return left * (1 - Math.exp(-Math.min(dt, 60) / ZOOM_EASE_MS));
}

/**
 * @param {Point} cam @param {Point} target @param {Point} pivot @param {number} log
 */
export function zoomedAbout(cam, target, pivot, log) {
  const d = Math.hypot(cam.x - target.x, cam.y - target.y, cam.z - target.z);
  const next = clamp(d * Math.exp(log), Math.min(CIRCUIT_NEAREST, d), Math.max(CIRCUIT_FARTHEST, d));
  const k = d > 0 ? next / d : 1;
  const toward = (/** @type {Point} */ p) => ({ x: pivot.x + (p.x - pivot.x) * k, y: pivot.y + (p.y - pivot.y) * k, z: pivot.z + (p.z - pivot.z) * k });
  return { cam: toward(cam), target: toward(target), held: k === 1 };
}

/** @param {Point} cam @param {Point} target @returns {{d: number, az: number, el: number}} degrees */
export function orbitOf(cam, target) {
  const x = cam.x - target.x, y = cam.y - target.y, z = cam.z - target.z, d = Math.hypot(x, y, z) || 1;
  return { d, az: Math.atan2(x, z) / RAD, el: Math.asin(y / d) / RAD };
}

/** @param {Point} cam @param {Point} target @param {number} dx px @param {number} dy @returns {Point} where the camera goes */
export function turned(cam, target, dx, dy) {
  const o = orbitOf(cam, target);
  const az = (o.az - dx * DRAG_TURN_DEG_PER_PX) * RAD, el = clamp(o.el + dy * DRAG_TURN_DEG_PER_PX, CIRCUIT_EL_MIN, CIRCUIT_EL_MAX) * RAD;
  const flat = Math.cos(el) * o.d;
  return { x: target.x + Math.sin(az) * flat, y: target.y + Math.sin(el) * o.d, z: target.z + Math.cos(az) * flat };
}

/**
 * @param {Point} cam @param {Point} target
 * @param {{dx: number, dy: number, fov: number, height: number}} drag
 * @returns {{x: number, z: number}} what to add to both
 */
export function slidBy(cam, target, { dx, dy, fov, height }) {
  const o = orbitOf(cam, target), unit = 2 * Math.tan(fov * RAD / 2) * o.d / height;
  const az = o.az * RAD, ahead = dy * unit / Math.max(0.35, Math.sin(o.el * RAD));
  return { x: -(dx * unit * Math.cos(az) + ahead * Math.sin(az)), z: -(-dx * unit * Math.sin(az) + ahead * Math.cos(az)) };
}

/** @param {{enableRotate: boolean, enableZoom: boolean, enablePan: boolean}} controls @param {boolean} held */
export function heldControls(controls, held) {
  controls.enableRotate = controls.enableZoom = controls.enablePan = !held;
}

/**
 * @param {{x: number, z: number, h: number}[]} points the towers of what is chosen
 * @param {{d: number, el: number, aspect: number, fov: number, session: boolean}} now
 */
export function framedOn(points, { d, el, aspect, fov, session }) {
  const k = Math.tan(PAGE_FOV * RAD / 2) / Math.tan(fov * RAD / 2);
  const xs = points.map((p) => p.x), zs = points.map((p) => p.z), tall = Math.max(...points.map((p) => p.h));
  const spread = Math.max(Math.max(...xs) - Math.min(...xs), (Math.max(...zs) - Math.min(...zs)) * 1.3);
  const far = session ? clamp(d / k, 300 + tall * 2.6, 640 + tall * 2.2) : Math.max(480 + tall * 1.5, spread * 2.3 / Math.min(1.3, aspect));
  const target = { x: (Math.max(...xs) + Math.min(...xs)) / 2, y: tall * 0.45 - far * 0.075, z: (Math.max(...zs) + Math.min(...zs)) / 2 };
  return { target, d: far * k, el: clamp(el, 20, 60) };
}

/**
 * @param {{target: Point, d: number, el: number}} frame @param {number} az degrees
 * @param {{covered: number, height: number, fov: number}} panel `covered`: px of the view under the sheet, on its right
 */
export function seenFrom({ target, d, el }, az, { covered, height, fov }) {
  const by = covered / 2 * 2 * Math.tan(fov * RAD / 2) * d / height, a = az * RAD, flat = Math.cos(el * RAD) * d;
  const at = { x: target.x + Math.cos(a) * by, y: target.y, z: target.z - Math.sin(a) * by };
  return { cam: { x: at.x + Math.sin(a) * flat, y: at.y + Math.sin(el * RAD) * d, z: at.z + Math.cos(a) * flat }, target: at };
}
