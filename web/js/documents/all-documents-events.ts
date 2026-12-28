// Receives ops from all-documents.js instead of importing it back (cycle guard).

import { fileable, moveItem, nextAfter, shortcut, swiped } from './all-documents-pure.ts';

export type DocItem = import('./all-documents-basics-pure.ts').DocItem;
export type View = import('./all-documents-view.ts').View;
export type EventOps = {
  act: (key: string, list: Array<DocItem | null | undefined>) => unknown;
  toggle: (id: number, withUpdate: boolean) => void;
  setCursor: (id: number) => void;
  shown: () => number[];
  byId: () => Map<unknown, DocItem>;
  drawBatch: () => void;
  drawList: () => void;
};

const LONG_PRESS_MS = 500;

function active(v: View) {
  return v.column.isConnected && v.root.classList.contains('on') && !v.root.closest('[hidden]');
}

function onKeyDown(v: View, ops: EventOps, ev: KeyboardEvent) {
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
    v.cursor = nextAfter(ids, v.cursor, chosenList.filter((i: DocItem | undefined): i is DocItem => fileable(i)).map((i) => Number(i.id)));
    return ops.act('ranger', chosenList);
  }
  if (k === 'ouvrir' && !['A', 'BUTTON'].includes(ev.target instanceof Element ? ev.target.tagName : '')) {
    const link = v.body.querySelector(`.docs-r[data-id="${v.cursor}"] a.docs-r-link`);
    if (link instanceof HTMLElement) { ev.preventDefault(); link.click(); }
  }
}

function onTouchStart(v: View, ops: EventOps, ev: TouchEvent) {
  const r = ev.target instanceof Element ? ev.target.closest('.docs-r') : null;
  const points = ev.touches;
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

function onTouchMove(v: View, ev: TouchEvent) {
  if (!v.finger) return;
  const t = ev.touches[0];
  v.finger.dx = t.clientX - v.finger.x;
  v.finger.dy = t.clientY - v.finger.y;
  if (v.finger.dx < 0 && Math.abs(v.finger.dy) < Math.abs(v.finger.dx) / 2) {
    v.finger.r.style.transform = `translateX(${Math.max(v.finger.dx, -140)}px)`;
    v.finger.r.classList.toggle('swipe', swiped(v.finger.dx, v.finger.dy));
  }
}

function onRelease(v: View, ops: EventOps, ev: Event) {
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

export function wireEvents(v: View, ops: EventOps) {
  document.addEventListener('keydown', (ev) => onKeyDown(v, ops, ev));
  v.body.addEventListener('touchstart', (ev) => onTouchStart(v, ops, ev), { passive: true });
  v.body.addEventListener('touchmove', (ev) => onTouchMove(v, ev), { passive: true });
  const release = (ev: Event) => onRelease(v, ops, ev);
  v.body.addEventListener('touchend', release);
  v.body.addEventListener('touchcancel', release);
}
