import { boundsOf, clampScale, fitCamera, toScreen, toWorld, zoomAt } from './structure-zoom-pure.ts';
import type { Box, Camera, Point, Size } from './structure-zoom-pure.ts';

const DRAG_AFTER = 4;
const DESK_LOWEST = 0.85;
const PHONE_SCALE = 0.6;
const POSITION_MAX = 100_000;

export function isDrag(start: Point, now: Point): boolean {
  return Math.hypot(now.x - start.x, now.y - start.y) > DRAG_AFTER;
}

export function openingCamera(boxes: readonly Box[], view: Size, phone: boolean): Camera {
  const fit = fitCamera(boxes, view);
  const scale = phone ? PHONE_SCALE : Math.max(fit.scale, DESK_LOWEST);
  const bounds = boundsOf(boxes);
  const tall = bounds.height * scale > view.height;
  const y = tall ? 40 - (bounds.y - bounds.height / 2) * scale : view.height / 2 - bounds.y * scale;
  return { scale, x: view.width / 2 - bounds.x * scale, y };
}

export function wheelZoom(camera: Camera, screen: Point, delta: number): Camera {
  return zoomAt(camera, screen, camera.scale * Math.exp(-delta * 0.0015));
}

export function pinch(camera: Camera, before: readonly [Point, Point], after: readonly [Point, Point]): Camera {
  const middle = ([one, two]: readonly [Point, Point]): Point => ({ x: (one.x + two.x) / 2, y: (one.y + two.y) / 2 });
  const spread = ([one, two]: readonly [Point, Point]): number => Math.hypot(two.x - one.x, two.y - one.y);
  const held = toWorld(camera, middle(before));
  const scale = clampScale(camera.scale * (spread(before) ? spread(after) / spread(before) : 1));
  const now = middle(after);
  return { scale, x: now.x - held.x * scale, y: now.y - held.y * scale };
}

export function moved(start: Point, camera: Camera, from: Point, now: Point): Point {
  const within = (value: number): number => Math.max(-POSITION_MAX, Math.min(POSITION_MAX, Math.round(value)));
  return { x: within(start.x + (now.x - from.x) / camera.scale), y: within(start.y + (now.y - from.y) / camera.scale) };
}

export function reveal(camera: Camera, box: Box, view: Size, covered: { right: number; bottom: number }): Camera {
  const centre = toScreen(camera, box);
  const push = (at: number, half: number, room: number): number => {
    const low = half + 12;
    const high = room - half - 12;
    if (high < low) return room / 2 - at;
    return Math.min(0, high - at) + Math.max(0, low - at);
  };
  return {
    scale: camera.scale,
    x: camera.x + push(centre.x, (box.width * camera.scale) / 2, view.width - covered.right),
    y: camera.y + push(centre.y, (box.height * camera.scale) / 2, view.height - covered.bottom),
  };
}

export function overview(boxes: readonly Box[], camera: Camera, view: Size, frame: Size): { boxes: Box[]; window: Box; camera: Camera } {
  const corner = toWorld(camera, { x: 0, y: 0 });
  const seen: Box = {
    x: corner.x + view.width / camera.scale / 2,
    y: corner.y + view.height / camera.scale / 2,
    width: view.width / camera.scale,
    height: view.height / camera.scale,
  };
  const bounds = boundsOf(boxes);
  const scale = Math.min((frame.width - 12) / (bounds.width || 1), (frame.height - 12) / (bounds.height || 1));
  const mini: Camera = { scale, x: frame.width / 2 - bounds.x * scale, y: frame.height / 2 - bounds.y * scale };
  const small = (box: Box): Box => ({ ...toScreen(mini, box), width: box.width * scale, height: box.height * scale });
  return { boxes: boxes.map(small), window: small(seen), camera: mini };
}

export function nodeAt<Node extends Box>(nodes: readonly Node[], camera: Camera, point: Point): Node | undefined {
  const x = (point.x - camera.x) / camera.scale;
  const y = (point.y - camera.y) / camera.scale;
  return nodes.find((node) => Math.abs(node.x - x) <= node.width / 2 && Math.abs(node.y - y) <= node.height / 2);
}
