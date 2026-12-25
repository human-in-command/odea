// @ts-check

import { containedInBox, smoothPoints, touchObject, DEFAULT_CANVAS } from './sketch-pure.js';

/** @typedef {import('./sketch-pure.js').SketchObject} SketchObject */

/**
 * @typedef {{ tool: string, tone: string, strokeWidth: string, dashed: boolean }} PenSettings
 */

const HISTORY_MAX = 40;
const ERASER_RADIUS = 11;
// Minimum size (px) to discard accidental micro-clicks.
const SMALLEST = 8;

/**
 * @param {PenSettings} pen
 */
export function penStyle(pen) {
  return {
    ...(pen.strokeWidth !== 'm' ? { ep: pen.strokeWidth } : {}),
    ...(pen.dashed ? { pointille: true } : {}),
  };
}

/**
 * @param {PenSettings} pen
 * @param {number} x
 * @param {number} y
 * @returns {SketchObject | null}
 */
export function startObject(pen, x, y) {
  const { tool, tone: ton } = pen;
  const style = penStyle(pen);
  if (tool === 'crayon') return { t: 'trait', ton, pts: [[x, y]], ...style };
  // Highlighters are never dashed.
  if (tool === 'surligneur') return { t: 'surligneur', ton, pts: [[x, y]], ...penStyle({ ...pen, dashed: false }) };
  if (tool === 'boite' || tool === 'ellipse') return { t: tool, ton, x, y, w: 0, h: 0, ...style };
  if (tool === 'ligne' || tool === 'fleche') return { t: tool, ton, x1: x, y1: y, x2: x, y2: y, ...style };
  return null;
}

/**
 * @param {SketchObject} o
 * @param {number[]} from
 * @param {number[]} to
 */
export function dragObject(o, from, [x, y]) {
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

/**
 * @param {SketchObject} o
 * @returns {SketchObject | null}
 */
export function finishObject(o) {
  if (o.t === 'trait' || o.t === 'surligneur') {
    o.pts = smoothPoints(o.pts);
    return o;
  }
  if (o.t === 'boite' || o.t === 'ellipse') return o.w >= SMALLEST && o.h >= SMALLEST ? o : null;
  if (o.t === 'fleche' || o.t === 'ligne') return Math.hypot(o.x2 - o.x1, o.y2 - o.y1) >= SMALLEST ? o : null;
  return null;
}

/**
 * @param {SketchObject[]} objects
 * @param {number} x
 * @param {number} y
 */
export function hitIndex(objects, x, y) {
  for (let i = objects.length - 1; i >= 0; i -= 1) {
    if (touchObject(objects[i], x, y, ERASER_RADIUS)) return i;
  }
  return -1;
}

/**
 * @param {SketchObject[]} objects
 * @param {number} x
 * @param {number} y
 */
export function labelTarget(objects, x, y) {
  for (let i = objects.length - 1; i >= 0; i -= 1) {
    const object = objects[i];
    if (containedInBox(object, x, y) || (object.t === 'texte' && touchObject(object, x, y, 10))) {
      return { index: i, object };
    }
  }
  return null;
}

/**
 * @param {number} clientX
 * @param {number} clientY
 * @param {{ left: number, top: number, width: number, height: number }} rect the canvas on screen
 * @returns {number[]}
 */
export function boardPoint(clientX, clientY, rect) {
  const [width, height] = DEFAULT_CANVAS;
  const sx = rect.width > 0 ? width / rect.width : 1;
  const sy = rect.height > 0 ? height / rect.height : 1;
  return [
    Math.max(0, Math.min(width, (clientX - rect.left) * sx)),
    Math.max(0, Math.min(height, (clientY - rect.top) * sy)),
  ];
}

/**
 * @param {number} x
 * @param {number} y
 * @param {{ width: number, height: number }} rect
 * @param {boolean} center the field centered on the point, as for the label of a frame
 */
export function floatingFieldPosition(x, y, rect, center) {
  const [width, height] = DEFAULT_CANVAS;
  const rx = rect.width ? (x / width) * rect.width : x;
  const ry = rect.height ? (y / height) * rect.height : y;
  return {
    left: Math.max(8, Math.min((rect.width || width) - 150, center ? rx - 80 : rx)),
    top: Math.max(8, Math.min((rect.height || height) - 34, ry - 15)),
  };
}

/** @param {SketchObject[] | null | undefined} list @returns {SketchObject[]} */
export function cloneObjects(list) {
  return (list || []).map((o) => (o.t === 'trait' || o.t === 'surligneur') && o.pts
    ? { ...o, pts: o.pts.map((p) => [p[0], p[1]]) }
    : { ...o });
}

// Call snapshot() before mutating objects in place; add/clear snapshot automatically.
export function createBoard() {
  /** @type {SketchObject[]} */
  let objects = [];
  /** @type {SketchObject[][]} */
  let undone = [];
  /** @type {SketchObject[][]} */
  let redone = [];
  /** @param {SketchObject[][]} stack */
  const push = (stack) => {
    stack.push(cloneObjects(objects));
    if (stack.length > HISTORY_MAX) stack.shift();
  };
  const snapshot = () => { push(undone); redone = []; };
  return {
    objects: () => objects,
    canUndo: () => undone.length > 0,
    canRedo: () => redone.length > 0,
    snapshot,
    /** @param {SketchObject} o */
    add: (o) => { snapshot(); objects.push(o); },
    /** @param {number} index */
    remove: (index) => { objects.splice(index, 1); },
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
    /**
     * @param {SketchObject[]} [next]
     */
    load: (next = []) => {
      objects = cloneObjects(next);
      undone = [];
      redone = [];
    },
  };
}
