export interface Point { x: number; y: number }
export interface Size { width: number; height: number }
export type Box = Point & Size;
export interface Camera { scale: number; x: number; y: number }
export interface CameraInsets { top?: number; right?: number; bottom?: number; left?: number }
export type ZoomLevel = 'far' | 'mid' | 'near';

export const ZOOM_MIN = 0.2;
export const ZOOM_MAX = 2;
const ZOOM_STEP = 1.2;
const FAR_BELOW = 0.85;
const NEAR_ABOVE = 1.35;
const LEVEL_MARGIN = 0.03;

export function clampScale(scale: number): number {
  return Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, scale));
}

export function zoomLevel(scale: number, previous?: ZoomLevel): ZoomLevel {
  const farBelow = previous === undefined ? FAR_BELOW : FAR_BELOW + (previous === 'far' ? LEVEL_MARGIN : -LEVEL_MARGIN);
  const nearAbove = previous === undefined ? NEAR_ABOVE : NEAR_ABOVE + (previous === 'near' ? -LEVEL_MARGIN : LEVEL_MARGIN);
  if (scale < farBelow) return 'far';
  return scale > nearAbove ? 'near' : 'mid';
}

export function zoomPercent(camera: Camera): number {
  return Math.round(camera.scale * 100);
}

export function toScreen(camera: Camera, world: Point): Point {
  return { x: world.x * camera.scale + camera.x, y: world.y * camera.scale + camera.y };
}

export function toWorld(camera: Camera, screen: Point): Point {
  return { x: (screen.x - camera.x) / camera.scale, y: (screen.y - camera.y) / camera.scale };
}

export function zoomAt(camera: Camera, screen: Point, scale: number): Camera {
  const held = toWorld(camera, screen);
  const next = clampScale(scale);
  return { scale: next, x: screen.x - held.x * next, y: screen.y - held.y * next };
}

export function zoomStep(camera: Camera, screen: Point, direction: 1 | -1): Camera {
  return zoomAt(camera, screen, camera.scale * ZOOM_STEP ** direction);
}

export function boundsOf(boxes: readonly Box[]): Box {
  if (!boxes.length) return { x: 0, y: 0, width: 0, height: 0 };
  const left = Math.min(...boxes.map((box) => box.x - box.width / 2));
  const right = Math.max(...boxes.map((box) => box.x + box.width / 2));
  const top = Math.min(...boxes.map((box) => box.y - box.height / 2));
  const bottom = Math.max(...boxes.map((box) => box.y + box.height / 2));
  return { x: (left + right) / 2, y: (top + bottom) / 2, width: right - left, height: bottom - top };
}

export function fitCamera(boxes: readonly Box[], view: Size, margin = 40, insets?: CameraInsets): Camera {
  const top = insets?.top || 0;
  const right = insets?.right || 0;
  const bottom = insets?.bottom || 0;
  const left = insets?.left || 0;
  const availW = Math.max(0, view.width - left - right);
  const availH = Math.max(0, view.height - top - bottom);
  const bounds = boundsOf(boxes);
  const room = (available: number, needed: number): number => (needed > 0 ? Math.max(0, available - 2 * margin) / needed : 1);
  const scale = clampScale(Math.min(1, room(availW, bounds.width), room(availH, bounds.height)));
  return { scale, x: left + availW / 2 - bounds.x * scale, y: top + availH / 2 - bounds.y * scale };
}

export function clearPanel(camera: Camera, boxes: readonly Box[], view: Size, margin = 40, insets?: CameraInsets): Camera {
  if (!boxes.length) return camera;
  const rightLimit = view.width - (insets?.right || 0) - 16;
  const leftLimit = (insets?.left || 0) + 16;
  const bounds = boundsOf(boxes);
  const width = bounds.width * camera.scale;
  const rightEdge = (bounds.x + bounds.width / 2) * camera.scale + camera.x;
  if (rightEdge <= rightLimit) return camera;
  if (width <= rightLimit - leftLimit) return { ...camera, x: camera.x - (rightEdge - rightLimit) };
  return fitCamera(boxes, view, margin, insets);
}
