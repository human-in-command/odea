import { containedInBox, smoothPoints, touchObject, DEFAULT_CANVAS } from './sketch-pure.ts';
import type { SketchObject } from './sketch-pure.ts';

export type PenSettings = {
  tool: string;
  tone: string;
  strokeWidth: string;
  dashed: boolean;
};

const HISTORY_MAX = 40;
const ERASER_RADIUS = 11;
// Minimum size (px) to discard accidental micro-clicks.
const SMALLEST = 8;

export function penStyle(pen: PenSettings) {
  return {
    ...(pen.strokeWidth !== 'm' ? { ep: pen.strokeWidth } : {}),
    ...(pen.dashed ? { pointille: true } : {}),
  };
}

export function startObject(pen: PenSettings, x: number, y: number): SketchObject | null {
  const { tool, tone: ton } = pen;
  const style = penStyle(pen);
  if (tool === 'crayon') return { t: 'trait', ton, pts: [[x, y]], ...style };
  // Highlighters are never dashed.
  if (tool === 'surligneur') return { t: 'surligneur', ton, pts: [[x, y]], ...penStyle({ ...pen, dashed: false }) };
  if (tool === 'boite' || tool === 'ellipse') return { t: tool, ton, x, y, w: 0, h: 0, ...style };
  if (tool === 'ligne' || tool === 'fleche') return { t: tool, ton, x1: x, y1: y, x2: x, y2: y, ...style };
  return null;
}

export function dragObject(o: SketchObject, from: number[], [x, y]: number[]): void {
  if (o.t === 'trait' || o.t === 'surligneur') {
    o.pts.push([x, y]);
  } else if (o.t === 'boite' || o.t === 'ellipse') {
    o.x = Math.min(from[0], x);
    o.y = Math.min(from[1], y);
    o.w = Math.abs(x - from[0]);
    o.h = Math.abs(y - from[1]);
  } else if (o.t === 'fleche' || o.t === 'ligne') {
    o.x2 = x;
    o.y2 = y;
  }
}

export function finishObject(o: SketchObject): SketchObject | null {
  if (o.t === 'trait' || o.t === 'surligneur') {
    o.pts = smoothPoints(o.pts);
    return o;
  }
  if (o.t === 'boite' || o.t === 'ellipse') return o.w >= SMALLEST && o.h >= SMALLEST ? o : null;
  if (o.t === 'fleche' || o.t === 'ligne') return Math.hypot(o.x2 - o.x1, o.y2 - o.y1) >= SMALLEST ? o : null;
  return null;
}

export function hitIndex(objects: SketchObject[], x: number, y: number): number {
  for (let i = objects.length - 1; i >= 0; i -= 1) {
    if (touchObject(objects[i], x, y, ERASER_RADIUS)) return i;
  }
  return -1;
}

export function labelTarget(objects: SketchObject[], x: number, y: number) {
  for (let i = objects.length - 1; i >= 0; i -= 1) {
    const object = objects[i];
    if (containedInBox(object, x, y) || (object.t === 'texte' && touchObject(object, x, y, 10))) {
      return { index: i, object };
    }
  }
  return null;
}

export function boardPoint(clientX: number, clientY: number, rect: { left: number; top: number; width: number; height: number }): number[] {
  const [width, height] = DEFAULT_CANVAS;
  const sx = rect.width > 0 ? width / rect.width : 1;
  const sy = rect.height > 0 ? height / rect.height : 1;
  return [
    Math.max(0, Math.min(width, (clientX - rect.left) * sx)),
    Math.max(0, Math.min(height, (clientY - rect.top) * sy)),
  ];
}

export function floatingFieldPosition(x: number, y: number, rect: { width: number; height: number }, center: boolean) {
  const [width, height] = DEFAULT_CANVAS;
  const rx = rect.width ? (x / width) * rect.width : x;
  const ry = rect.height ? (y / height) * rect.height : y;
  return {
    left: Math.max(8, Math.min((rect.width || width) - 150, center ? rx - 80 : rx)),
    top: Math.max(8, Math.min((rect.height || height) - 34, ry - 15)),
  };
}

export function cloneObjects(list: SketchObject[] | null | undefined): SketchObject[] {
  return (list || []).map((o) => (o.t === 'trait' || o.t === 'surligneur') && o.pts
    ? { ...o, pts: o.pts.map((p) => [p[0], p[1]]) }
    : { ...o });
}

// Call snapshot() before mutating objects in place; add/clear snapshot automatically.
export function createBoard() {
  let objects: SketchObject[] = [];
  let undone: SketchObject[][] = [];
  let redone: SketchObject[][] = [];
  const push = (stack: SketchObject[][]) => {
    stack.push(cloneObjects(objects));
    if (stack.length > HISTORY_MAX) stack.shift();
  };
  const snapshot = () => { push(undone); redone = []; };
  return {
    objects: () => objects,
    canUndo: () => undone.length > 0,
    canRedo: () => redone.length > 0,
    snapshot,
    add: (o: SketchObject) => { snapshot(); objects.push(o); },
    remove: (index: number) => { objects.splice(index, 1); },
    clear: () => { snapshot(); objects = []; },
    undo: () => {
      const previous = undone.pop();
      if (!previous) return;
      push(redone);
      objects = previous;
    },
    redo: () => {
      const next = redone.pop();
      if (!next) return;
      push(undone);
      objects = next;
    },
    load: (next: SketchObject[] = []) => {
      objects = cloneObjects(next);
      undone = [];
      redone = [];
    },
  };
}
