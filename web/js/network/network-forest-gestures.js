// @ts-check

import { addZoom, dragTurn, slideBy, wheelZoom } from './network-forest-camera-pure.js';

/**
 * @typedef {{ aim: (x: number, y: number) => any, height: () => number, pick: (x: number, y: number) => any, play: () => void, pinch: (ratio: number, x: number, y: number) => void, shown: () => boolean }} CameraHooks
 */

/**
 * @param {Touch[] | Map<number, { x: number, y: number }>} points
 * @returns {{ d: number, x: number, y: number }}
 */
function spanOf(points) {
  const [a, b] = [...(points instanceof Map ? points.values() : points.map((t) => ({ x: t.clientX, y: t.clientY })))];
  return { d: Math.hypot(a.x - b.x, a.y - b.y), x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
}

/**
 * @param {HTMLElement} root the whole view: the wheel, the drag and the names all count
 * @param {any} state the camera and the instant of the view, changed in place
 * @param {CameraHooks} hooks
 * @returns {() => void} unbinds every listener
 */
export function bindCamera(root, state, hooks) {
  /** @type {Map<number, { x: number, y: number }>} */
  const pointers = new Map();
  /** @type {any} */
  let down = null;
  /** @type {{ d: number, x: number, y: number } | null} */
  let pinch = null;

  /**
   * @param {number} k
   * @param {number} x
   * @param {number} y
   */
  const zoomBy = (k, x, y) => {
    state.fly = null;
    state.frameTo = null;
    if (!state.zoomPivot || Math.hypot(x - state.zoomAt.x, y - state.zoomAt.y) > 3) {
      state.zoomPivot = hooks.aim(x, y);
      state.zoomAt = { x, y };
    }
    state.zoomLeft = addZoom(state.zoomLeft, k);
  };

  /** @param {WheelEvent} ev */
  const onWheel = (ev) => {
    ev.preventDefault();
    zoomBy(wheelZoom(ev.deltaY, ev.deltaMode, ev.ctrlKey), ev.clientX, ev.clientY);
  };

  /** @param {PointerEvent} ev */
  const onDown = (ev) => {
    if (/** @type {HTMLElement} */ (ev.target).closest('button, .forest-new-bar')) return;
    state.fly = null;
    state.frameTo = null;
    if (ev.pointerType === 'touch') {
      pointers.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
      if (pointers.size > 1) {
        pinch = spanOf(pointers);
        down = null;
        return;
      }
    }
    down = { x: ev.clientX, y: ev.clientY, px: ev.clientX, py: ev.clientY, far: false, slide: ev.shiftKey || ev.button === 2 };
    root.setPointerCapture(ev.pointerId);
  };

  /** @param {PointerEvent} ev */
  const onMove = (ev) => {
    if (pointers.size > 1 && pointers.has(ev.pointerId)) {
      pointers.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
      const now = spanOf(pointers);
      if (pinch && pinch.d > 8 && now.d > 8) hooks.pinch(pinch.d / now.d, now.x, now.y);
      pinch = now;
      return;
    }
    if (!down) return;
    if (!down.far && Math.hypot(ev.clientX - down.x, ev.clientY - down.y) < 5) return;
    const dx = ev.clientX - down.px, dy = ev.clientY - down.py;
    down.far = true;
    down.px = ev.clientX;
    down.py = ev.clientY;
    root.classList.add('drag');
    Object.assign(state, down.slide ? slideBy(state, dx, dy, hooks.height()) : dragTurn(state, dx, dy));
    state.frameTo = null;
  };

  /** @param {PointerEvent} ev */
  const onUp = (ev) => {
    pointers.delete(ev.pointerId);
    if (pointers.size < 2) pinch = null;
    if (down && !down.far && ev.type === 'pointerup' && ev.button === 0) state.pick = hooks.pick(ev.clientX, ev.clientY);
    down = null;
    root.classList.remove('drag');
  };

  /** @param {KeyboardEvent} ev */
  const onKey = (ev) => {
    if (!hooks.shown()) return;
    if (ev.key === 'Escape') state.pick = null;
    const target = /** @type {HTMLElement} */ (ev.target);
    const typing = ['INPUT', 'TEXTAREA', 'SELECT', 'BUTTON'].includes(target.tagName) || target.isContentEditable;
    if (ev.key === ' ' && !typing) {
      ev.preventDefault();
      hooks.play();
    }
  };

  /** @param {Event} ev */
  const noMenu = (ev) => ev.preventDefault();

  root.addEventListener('wheel', onWheel, { passive: false });
  root.addEventListener('pointerdown', onDown);
  root.addEventListener('pointermove', onMove);
  root.addEventListener('pointerup', onUp);
  root.addEventListener('pointercancel', onUp);
  root.addEventListener('contextmenu', noMenu);
  window.addEventListener('keydown', onKey);
  return () => {
    root.removeEventListener('wheel', onWheel);
    root.removeEventListener('pointerdown', onDown);
    root.removeEventListener('pointermove', onMove);
    root.removeEventListener('pointerup', onUp);
    root.removeEventListener('pointercancel', onUp);
    root.removeEventListener('contextmenu', noMenu);
    window.removeEventListener('keydown', onKey);
  };
}
