// @ts-check

import { DRAG_TURN_DEG_PER_PX, PINCH_ZOOM, WHEEL_ZOOM_PER_PX, ZOOM_EASE_MS } from './network-view-gestures-pure.js';

/**
 * @typedef {{ az: number, el: number, d: number, x: number, y: number, z: number }} Camera
 * @typedef {{ x: number, y: number, z: number }} Point
 * @typedef {{ el: number, d: number, y: number, az?: number, x?: number, z?: number }} FlyTarget
 */

export const UNIT = 5.5;
export const GROUND_Y = 480 * UNIT;
export const HOME = { az: 0, el: 19, d: 5700, x: 0, y: 1960, z: 0 };
export const HOME_MIN_D = 2200;
export const HOME_SPAN_FACTOR = 2.85;
export const DISTANCE = { min: 420, max: 15000, recentre: 7000 };
export const TILT = { min: 1, max: 85, perPx: 0.2 };
export const ZOOM_LEFT_MAX = 1.6;
export const SLIDE_FACTOR = 0.65;
export const BAND = { low: 0.14, high: 0.62 };
export const INSTANT_EASE_MS = 70;
export const FLY_EASE_MS = 130;
export const HOUR_STEPS = [5, 10, 30, 60];
export const HOUR_MAX_STEP = 120;
export const HOUR_MIN_PX = 34;
export const HOUR_TOP = 60;
export const HOUR_BOTTOM = 80;
export const HOUR_NOW_GAP = 20;
export const HOUR_GAP = 17;
export const RECENTRE_DROP = 1140;

/**
 * @param {number} x
 * @param {number} a
 * @param {number} b
 * @returns {number}
 */
export function clamp(x, a, b) {
  return Math.max(a, Math.min(b, x));
}

/**
 * @param {number} minute
 * @returns {number} the height of an instant, in scene units (0 is now)
 */
export function levelOf(minute) {
  return minute * UNIT + GROUND_Y;
}

/**
 * @param {number} deltaY
 * @param {number} deltaMode
 * @param {boolean} ctrlKey
 * @returns {number} the zoom, as a log of the distance factor
 */
export function wheelZoom(deltaY, deltaMode, ctrlKey) {
  const dy = clamp(deltaMode === 1 ? deltaY * 32 : deltaY, -240, 240);
  return dy * (ctrlKey && Math.abs(dy) < 40 ? PINCH_ZOOM : WHEEL_ZOOM_PER_PX);
}

/**
 * @param {number} current
 * @param {number} target
 * @param {number} dtMs
 * @param {number} tauMs the time constant; 0 (reduced motion) jumps to the target
 * @returns {number}
 */
export function easeToward(current, target, dtMs, tauMs) {
  if (!(tauMs > 0)) return target;
  return current + (target - current) * (1 - Math.exp(-Math.min(dtMs, 60) / tauMs));
}

/**
 * @param {Camera} camera the camera, moved in place when no frame is set
 * @param {{ y: number } | null} frame the view being reached, moved in place instead while there is one
 * @param {number} dy the height the band asks for, from the camera's place
 */
export function bandMove(camera, frame, dy) {
  if (frame) frame.y = camera.y + dy;
  else camera.y += dy;
}

/**
 * @param {Camera} camera the camera, moved in place toward the frame
 * @param {{ x: number, y: number, z: number, d: number }} frame the view to reach
 * @param {number} dtMs
 * @param {number} tauMs
 * @returns {boolean} whether the camera has reached the frame
 */
export function easeToFrame(camera, frame, dtMs, tauMs) {
  camera.x = easeToward(camera.x, frame.x, dtMs, tauMs);
  camera.y = easeToward(camera.y, frame.y, dtMs, tauMs);
  camera.z = easeToward(camera.z, frame.z, dtMs, tauMs);
  camera.d = easeToward(camera.d, frame.d, dtMs, tauMs);
  return Math.abs(camera.x - frame.x) < 1 && Math.abs(camera.y - frame.y) < 1 && Math.abs(camera.z - frame.z) < 1 && Math.abs(camera.d - frame.d) < 5;
}

/**
 * @param {number} left the zoom still to play, as a log
 * @param {number} k the zoom of this gesture
 * @returns {number}
 */
export function addZoom(left, k) {
  return clamp(left + k, -ZOOM_LEFT_MAX, ZOOM_LEFT_MAX);
}

/**
 * @param {number} distance
 * @param {number} left
 * @param {number} dtMs
 * @param {number} tauMs
 * @returns {{ distance: number, left: number, factor: number }}
 */
export function zoomStep(distance, left, dtMs, tauMs) {
  const rest = Math.abs(left) < 0.002 ? 0 : easeToward(left, 0, dtMs, tauMs);
  const next = clamp(distance * Math.exp(left - rest), DISTANCE.min, DISTANCE.max);
  const atLimit = next === DISTANCE.min || next === DISTANCE.max;
  return { distance: next, left: next === distance || atLimit ? 0 : rest, factor: next / distance };
}

/**
 * @param {Camera} camera
 * @param {Point} pivot the point the zoom goes toward, on the ground
 * @param {number} factor the distance factor of this step
 * @param {number} focusY the height of the instant looked at
 * @returns {Camera}
 */
export function zoomAround(camera, pivot, factor, focusY) {
  const x = pivot.x + (camera.x - pivot.x) * factor;
  const y = pivot.y + (camera.y - pivot.y) * factor;
  const z = pivot.z + (camera.z - pivot.z) * factor;
  const b = factor > 1 ? clamp(((factor - 1) * camera.d) / DISTANCE.recentre, 0, 1) : 0;
  return { ...camera, x: x - x * b, z: z - z * b, y: y + (focusY - RECENTRE_DROP - y) * b };
}

/**
 * @param {Camera} camera
 * @param {number} dx
 * @param {number} dy
 * @returns {Camera}
 */
export function dragTurn(camera, dx, dy) {
  return {
    ...camera,
    az: camera.az - dx * DRAG_TURN_DEG_PER_PX,
    el: clamp(camera.el + dy * TILT.perPx, TILT.min, TILT.max),
  };
}

/**
 * @param {Camera} camera
 * @param {number} dx
 * @param {number} dy
 * @param {number} viewHeight
 * @returns {Camera}
 */
export function slideBy(camera, dx, dy, viewHeight) {
  const k = (camera.d / viewHeight) * SLIDE_FACTOR;
  const a = (camera.az * Math.PI) / 180;
  return { ...camera, x: camera.x - dx * k * Math.cos(a), z: camera.z + dx * k * Math.sin(a), y: camera.y + dy * k };
}

/**
 * @param {Camera} camera
 * @returns {Point}
 */
export function eyeOf(camera) {
  const a = (camera.az * Math.PI) / 180;
  const e = (camera.el * Math.PI) / 180;
  return {
    x: camera.x + camera.d * Math.cos(e) * Math.sin(a),
    y: camera.y + camera.d * Math.sin(e),
    z: camera.z + camera.d * Math.cos(e) * Math.cos(a),
  };
}

/**
 * @param {number} p the height of the focus on screen, from the top, as a share
 * @returns {number} the share the view moves by to keep the focus in its band
 */
export function bandShift(p) {
  return clamp(p, BAND.low, BAND.high) - p;
}

/**
 * @param {{ x: number, y: number, z: number }} origin
 * @param {{ x: number, y: number, z: number }} direction
 * @param {number} planeY
 * @returns {Point | null} where the ray meets the horizontal plane ahead, or null
 */
export function rayToPlane(origin, direction, planeY) {
  if (!(Math.abs(direction.y) > 1e-9)) return null;
  const t = (planeY - origin.y) / direction.y;
  if (!(t > 0)) return null;
  return { x: origin.x + direction.x * t, y: planeY, z: origin.z + direction.z * t };
}

/**
 * @param {Camera} camera
 * @param {number} focusY
 * @returns {FlyTarget}
 */
export function skyTarget(camera, focusY) {
  if (camera.el < 60) return { el: 80, d: Math.max(camera.d, 2600), y: focusY };
  return { el: HOME.el, d: camera.d, y: focusY - Math.min(1100, camera.d * 0.16) };
}

/**
 * @param {number} az
 * @param {number} goal
 * @returns {number}
 */
export function nearestAngle(az, goal) {
  return az + ((((goal - az) % 360) + 540) % 360) - 180;
}

/**
 * @param {Camera} camera
 * @param {FlyTarget} target
 * @param {number} dtMs
 * @param {number} tauMs
 * @returns {{ camera: Camera, arrived: boolean }}
 */
export function flyStep(camera, target, dtMs, tauMs) {
  const az = target.az === undefined ? camera.az : nearestAngle(camera.az, target.az);
  const x = target.x ?? camera.x;
  const z = target.z ?? camera.z;
  const next = {
    ...camera,
    az: easeToward(camera.az, az, dtMs, tauMs),
    el: easeToward(camera.el, target.el, dtMs, tauMs),
    d: easeToward(camera.d, target.d, dtMs, tauMs),
    x: easeToward(camera.x, x, dtMs, tauMs),
    y: easeToward(camera.y, target.y, dtMs, tauMs),
    z: easeToward(camera.z, z, dtMs, tauMs),
  };
  const left = Math.max(Math.abs(az - next.az), Math.abs(target.el - next.el), Math.abs(target.d - next.d) / 40,
    Math.abs(x - next.x) / 40, Math.abs(target.y - next.y) / 40, Math.abs(z - next.z) / 40);
  if (left >= 0.1) return { camera: next, arrived: false };
  return { camera: { ...camera, az, el: target.el, d: target.d, x, y: target.y, z }, arrived: true };
}

/**
 * @param {Iterable<{ x: number, z: number }>} places
 * @returns {number} initial camera distance adapted to the forest footprint, up to HOME.d
 */
export function homeDistanceFor(places) {
  let maxR = 0;
  for (const p of places) maxR = Math.max(maxR, Math.hypot(p.x, p.z));
  if (!(maxR > 0)) return HOME.d;
  return clamp(maxR * HOME_SPAN_FACTOR, HOME_MIN_D, HOME.d);
}

/**
 * @param {number} at
 * @param {number} [distance]
 * @returns {FlyTarget & { az: number, x: number, z: number }}
 */
export function homeTarget(at, distance = HOME.d) {
  return { az: HOME.az, el: HOME.el, d: distance, x: HOME.x, z: HOME.z, y: HOME.y + at * UNIT };
}

/**
 * @param {number} at the instant shown, in minutes
 * @param {number} goal the instant asked for
 * @param {number} dtMs
 * @param {number} tauMs
 * @returns {number}
 */
export function approachInstant(at, goal, dtMs, tauMs) {
  const next = easeToward(at, goal, dtMs, tauMs);
  return Math.abs(goal - next) <= 0.02 ? goal : next;
}

/**
 * @param {number} pxPerUnit pixels per scene unit of height, at the focus
 * @returns {number} the minutes between two hours written on the left
 */
export function hourStep(pxPerUnit) {
  return HOUR_STEPS.find((m) => m * UNIT * pxPerUnit > HOUR_MIN_PX) ?? HOUR_MAX_STEP;
}

/**
 * @param {number} first the earliest instant of the bar, in minutes
 * @param {number} at the instant shown
 * @param {number} step
 * @param {number} nowMs the present minute, in milliseconds
 * @param {number} offsetMs the zone's offset from UTC, in milliseconds
 * @returns {number[]} the hours that may be written, in order: each one on a whole step of the clock
 */
export function hourCandidates(first, at, step, nowMs = 0, offsetMs = 0) {
  const phase = mod(-Math.round((nowMs + offsetMs) / 60000), step);
  const from = first - 720;
  const out = [];
  for (let t = from + mod(phase - from, step); t <= at; t += step) out.push(t);
  return out;
}

/**
 * @param {number} value
 * @param {number} step
 * @returns {number} the value in [0, step)
 */
export function mod(value, step) {
  return ((value % step) + step) % step;
}

/**
 * @param {number[]} candidates
 * @param {(minute: number) => number} screenY
 * @param {number} nowY
 * @param {number} height
 * @returns {{ minute: number, y: number }[]} the hours that fit, none over another nor on the instant
 */
export function hourTicks(candidates, screenY, nowY, height) {
  const out = [];
  let last = -Infinity;
  for (const minute of candidates) {
    const y = screenY(minute);
    if (y < HOUR_TOP || y > height - HOUR_BOTTOM || Math.abs(y - nowY) < HOUR_NOW_GAP || Math.abs(y - last) < HOUR_GAP) continue;
    last = y;
    out.push({ minute, y });
  }
  return out;
}
