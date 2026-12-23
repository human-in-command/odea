/*
 * Odea v2 — all-documents-events.js: the keyboard and the touch of the Documents view (the
 * clicks stay in all-documents.js). Keyboard: j/k move the cursor, x checks, e files, Enter
 * opens. On a phone, a swipe left files a line, a long press checks it, vertical scrolling
 * stays with the browser.
 *
 * The view's operations come in `ops`, built by all-documents.js: this module never imports
 * that file back.
 *
 * Native ES module, no build tool; wired by all-documents.js.
 */

import { fileable, moveItem, nextAfter, shortcut, swiped } from './all-documents-pure.js';

/**
 * @typedef {import('./all-documents-basics-pure.js').DocItem} DocItem
 * @typedef {import('./all-documents-view.js').View} View
 * @typedef {object} EventOps
 * @property {(key: string, list: Array<DocItem | null | undefined>) => unknown} act
 * @property {(id: number, withUpdate: boolean) => void} toggle
 * @property {(id: number) => void} setCursor
 * @property {() => number[]} shown
 * @property {() => Map<unknown, DocItem>} byId
 * @property {(ev: TouchEvent) => TouchList} touchesOf
 * @property {() => void} drawBatch
 * @property {() => void} drawList
 */

const LONG_PRESS_MS = 500;

/**
 * The view is the displayed screen (`.view.on`, app.js), outside the locked screen.
 * @param {View} v
 */
function active(v) {
  return v.column.isConnected && v.root.classList.contains('on') && !v.root.closest('[hidden]');
}

/**
 * The keyboard of the view.
 * @param {View} v
 * @param {EventOps} ops
 * @param {KeyboardEvent} ev
 */
function onKeyDown(v, ops, ev) {
  if (!active(v)) return;
  const k = shortcut(ev);
  if (!k) return;
  const ids = ops.shown();
  const m = ops.byId();
  if (k === 'bas' || k === 'haut') {
    const id = moveItem(ids, v.cursor, k === 'bas' ? 1 : -1);
    if (id != null) { ev.preventDefault(); ops.setCursor(id); }
    return;
  }
  if (k === 'vider') {
    if (v.confirmation) { v.confirmation = null; return ops.drawBatch(); }
    if (v.checkedList.size) { v.checkedList.clear(); ops.drawBatch(); ops.drawList(); }
    return;
  }
  if (v.cursor == null || !ids.includes(v.cursor)) return;
  if (k === 'cocher') { ev.preventDefault(); return ops.toggle(v.cursor, false); }
  if (k === 'ranger') {
    ev.preventDefault();
    const chosenList = v.checkedList.size ? [...v.checkedList].map((id) => m.get(id)).filter(Boolean) : [m.get(v.cursor)];
    v.cursor = nextAfter(ids, v.cursor, chosenList.filter(/** @param {DocItem | undefined} i @returns {i is DocItem} */ (i) => fileable(i)).map((i) => Number(i.id)));
    return ops.act('ranger', chosenList);
  }
  if (k === 'ouvrir' && !['A', 'BUTTON'].includes(ev.target instanceof Element ? ev.target.tagName : '')) {
    const link = v.body.querySelector(`.docs-r[data-id="${v.cursor}"] a.docs-r-link`);
    if (link instanceof HTMLElement) { ev.preventDefault(); link.click(); }
  }
}

/**
 * A touch on a line starts the long-press timer, which checks it when the finger stays still.
 * @param {View} v
 * @param {EventOps} ops
 * @param {TouchEvent} ev
 */
function onTouchStart(v, ops, ev) {
  const r = ev.target instanceof Element ? ev.target.closest('.docs-r') : null;
  const points = ops.touchesOf(ev);
  if (!(r instanceof HTMLElement) || points.length !== 1) return;
  const t = points[0];
  const id = Number(r.getAttribute('data-id'));
  v.finger = { r, id, x: t.clientX, y: t.clientY, dx: 0, dy: 0, long: false };
  v.finger.minute = setTimeout(() => {
    if (!v.finger || Math.abs(v.finger.dx) > 8 || Math.abs(v.finger.dy) > 8) return;
    v.finger.long = true;
    ops.toggle(id, false);
  }, LONG_PRESS_MS);
}

/**
 * A move of the finger shows the swipe of the line, when it is mostly horizontal.
 * @param {View} v
 * @param {EventOps} ops
 * @param {TouchEvent} ev
 */
function onTouchMove(v, ops, ev) {
  if (!v.finger) return;
  const t = ops.touchesOf(ev)[0];
  v.finger.dx = t.clientX - v.finger.x;
  v.finger.dy = t.clientY - v.finger.y;
  if (v.finger.dx < 0 && Math.abs(v.finger.dy) < Math.abs(v.finger.dx) / 2) {
    v.finger.r.style.transform = `translateX(${Math.max(v.finger.dx, -140)}px)`;
    v.finger.r.classList.toggle('swipe', swiped(v.finger.dx, v.finger.dy));
  }
}

/**
 * The end of a touch: a long press has checked the line already; a swipe left files it.
 * @param {View} v
 * @param {EventOps} ops
 * @param {Event} ev
 */
function onRelease(v, ops, ev) {
  if (!v.finger) return;
  clearTimeout(v.finger.minute);
  const d = v.finger;
  v.finger = null;
  d.r.style.transform = '';
  d.r.classList.remove('swipe');
  if (d.long) { if (ev.cancelable) ev.preventDefault(); return; }
  if (ev.type === 'touchend' && swiped(d.dx, d.dy)) {
    const it = ops.byId().get(d.id);
    if (it && fileable(it)) ops.act('ranger', [it]);
  }
}

/**
 * Connects the keyboard and the touches of the view.
 * @param {View} v
 * @param {EventOps} ops
 */
export function wireEvents(v, ops) {
  document.addEventListener('keydown', (ev) => onKeyDown(v, ops, ev));
  v.body.addEventListener('touchstart', (ev) => onTouchStart(v, ops, ev), { passive: true });
  v.body.addEventListener('touchmove', (ev) => onTouchMove(v, ops, ev), { passive: true });
  const release = (/** @type {Event} */ ev) => onRelease(v, ops, ev);
  v.body.addEventListener('touchend', release);
  v.body.addEventListener('touchcancel', release);
}
