import { DRAG_TURN_DEG_PER_PX, PINCH_ZOOM, WHEEL_ZOOM_PER_PX, ZOOM_EASE_MS } from './network-view-gestures-pure.ts';

export const CIRCUIT_NEAREST = 130, CIRCUIT_FARTHEST = 6000, CIRCUIT_EL_MIN = 8, CIRCUIT_EL_MAX = 85;
const PAGE_FOV = 32;
const LINE_PX = 32, MOST_PX = 240, MOST_LEFT = 1.6, PINCH_BELOW_PX = 40;
const RAD = Math.PI / 180;


export type Point = { x: number; y: number; z: number };

const clamp = (v: number, least: number, most: number) => Math.min(most, Math.max(least, v));

export function wheelZoom(left: number, { deltaY, deltaMode = 0, ctrlKey = false }: {deltaY: number, deltaMode?: number, ctrlKey?: boolean}) {
  const px = clamp(deltaMode === 1 ? deltaY * LINE_PX : deltaY, -MOST_PX, MOST_PX);
  return pinchZoom(left, px * (ctrlKey && Math.abs(px) < PINCH_BELOW_PX ? PINCH_ZOOM : WHEEL_ZOOM_PER_PX));
}

export function pinchZoom(left: number, log: number) { return clamp(left + log, -MOST_LEFT, MOST_LEFT); }

export function zoomPlayed(left: number, dt: number, reduced: boolean) {
  if (reduced || Math.abs(left) < 0.002) return left;
  return left * (1 - Math.exp(-Math.min(dt, 60) / ZOOM_EASE_MS));
}

export function zoomedAbout(cam: Point, target: Point, pivot: Point, log: number) {
  const d = Math.hypot(cam.x - target.x, cam.y - target.y, cam.z - target.z);
  const next = clamp(d * Math.exp(log), Math.min(CIRCUIT_NEAREST, d), Math.max(CIRCUIT_FARTHEST, d));
  const k = d > 0 ? next / d : 1;
  const toward = (p: Point) => ({ x: pivot.x + (p.x - pivot.x) * k, y: pivot.y + (p.y - pivot.y) * k, z: pivot.z + (p.z - pivot.z) * k });
  return { cam: toward(cam), target: toward(target), held: k === 1 };
}

export function orbitOf(cam: Point, target: Point): {d: number, az: number, el: number} {
  const x = cam.x - target.x, y = cam.y - target.y, z = cam.z - target.z, d = Math.hypot(x, y, z) || 1;
  return { d, az: Math.atan2(x, z) / RAD, el: Math.asin(y / d) / RAD };
}

export function turned(cam: Point, target: Point, dx: number, dy: number): Point {
  const o = orbitOf(cam, target);
  const az = (o.az - dx * DRAG_TURN_DEG_PER_PX) * RAD, el = clamp(o.el + dy * DRAG_TURN_DEG_PER_PX, CIRCUIT_EL_MIN, CIRCUIT_EL_MAX) * RAD;
  const flat = Math.cos(el) * o.d;
  return { x: target.x + Math.sin(az) * flat, y: target.y + Math.sin(el) * o.d, z: target.z + Math.cos(az) * flat };
}

export function slidBy(cam: Point, target: Point, { dx, dy, fov, height }: {dx: number, dy: number, fov: number, height: number}): {x: number, z: number} {
  const o = orbitOf(cam, target), unit = 2 * Math.tan(fov * RAD / 2) * o.d / height;
  const az = o.az * RAD, ahead = dy * unit / Math.max(0.35, Math.sin(o.el * RAD));
  return { x: -(dx * unit * Math.cos(az) + ahead * Math.sin(az)), z: -(-dx * unit * Math.sin(az) + ahead * Math.cos(az)) };
}

export function heldControls(controls: {enableRotate: boolean, enableZoom: boolean, enablePan: boolean}, held: boolean) {
  controls.enableRotate = controls.enableZoom = controls.enablePan = !held;
}

export function framedOn(points: {x: number, z: number, h: number}[], { d, el, aspect, fov, session }: {d: number, el: number, aspect: number, fov: number, session: boolean}) {
  const k = Math.tan(PAGE_FOV * RAD / 2) / Math.tan(fov * RAD / 2);
  const xs = points.map((p) => p.x), zs = points.map((p) => p.z), tall = Math.max(...points.map((p) => p.h));
  const spread = Math.max(Math.max(...xs) - Math.min(...xs), (Math.max(...zs) - Math.min(...zs)) * 1.3);
  const far = session ? clamp(d / k, 300 + tall * 2.6, 640 + tall * 2.2) : Math.max(480 + tall * 1.5, spread * 2.3 / Math.min(1.3, aspect));
  const target = { x: (Math.max(...xs) + Math.min(...xs)) / 2, y: tall * 0.45 - far * 0.075, z: (Math.max(...zs) + Math.min(...zs)) / 2 };
  return { target, d: far * k, el: clamp(el, 20, 60) };
}

export function seenFrom({ target, d, el }: {target: Point, d: number, el: number}, az: number, { covered, height, fov }: {covered: number, height: number, fov: number}) {
  const by = covered / 2 * 2 * Math.tan(fov * RAD / 2) * d / height, a = az * RAD, flat = Math.cos(el * RAD) * d;
  const at = { x: target.x + Math.cos(a) * by, y: target.y, z: target.z - Math.sin(a) * by };
  return { cam: { x: at.x + Math.sin(a) * flat, y: at.y + Math.sin(el * RAD) * d, z: at.z + Math.cos(a) * flat }, target: at };
}
