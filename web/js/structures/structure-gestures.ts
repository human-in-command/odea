import { isDrag, moved, pinch, wheelZoom } from './structure-view-pure.ts';
import type { SheetNode } from './structure-placement-pure.ts';
import type { Camera, Point } from './structure-zoom-pure.ts';

export interface GestureHost {
  camera(): Camera;
  setCamera(camera: Camera): void;
  node(id: string): SheetNode | undefined;
  movable(): boolean;
  drawNodes(): void;
  dropped(): void;
  pressed(id: string | null): void;
  draws(id: string, fromPort: boolean): boolean;
  draft(from: string, at: Point | null): void;
  linked(from: string, at: Point): void;
}

interface Press { from: Point; camera: Camera; node?: SheetNode; start?: Point; id: string | null; dragged: boolean; line: boolean }

export function wireGestures(stage: HTMLElement, host: GestureHost): void {
  const pointers = new Map<number, Point>();
  let press: Press | null = null;

  const at = (event: { clientX: number; clientY: number }): Point => {
    const frame = stage.getBoundingClientRect();
    return { x: event.clientX - frame.left, y: event.clientY - frame.top };
  };
  const idOf = (target: EventTarget | null): string | null =>
    (target as Element | null)?.closest?.('[data-node]')?.getAttribute('data-node') ?? null;

  const portOf = (target: EventTarget | null): string | null =>
    (target as Element | null)?.closest?.('[data-port]')?.getAttribute('data-port') ?? null;
  const dropDraft = (): void => {
    if (press?.line && press.id) host.draft(press.id, null);
  };

  stage.addEventListener('pointerdown', (event: PointerEvent) => {
    if (event.button !== 0) return;
    stage.setPointerCapture(event.pointerId);
    pointers.set(event.pointerId, at(event));
    if (pointers.size > 1) {
      dropDraft();
      press = null;
      return;
    }
    const port = portOf(event.target);
    const id = port ?? idOf(event.target);
    const node = id ? host.node(id) : undefined;
    const line = !!id && host.draws(id, !!port);
    const movable = !line && host.movable() && node && (node.kind === 'seat' || node.kind === 'thread');
    press = { from: at(event), camera: host.camera(), id, dragged: false, line, ...(movable ? { node, start: { x: node.x, y: node.y } } : {}) };
  });

  stage.addEventListener('pointermove', (event: PointerEvent) => {
    const before = pointers.get(event.pointerId);
    if (!before) return;
    const now = at(event);
    const other = [...pointers].find(([pointer]) => pointer !== event.pointerId)?.[1];
    pointers.set(event.pointerId, now);
    if (other) {
      host.setCamera(pinch(host.camera(), [before, other], [now, other]));
      return;
    }
    if (!press || (!press.dragged && !isDrag(press.from, now))) return;
    press.dragged = true;
    if (press.line && press.id) {
      host.draft(press.id, now);
      return;
    }
    if (press.node && press.start) {
      Object.assign(press.node, moved(press.start, press.camera, press.from, now));
      host.drawNodes();
      return;
    }
    host.setCamera({ scale: press.camera.scale, x: press.camera.x + now.x - press.from.x, y: press.camera.y + now.y - press.from.y });
  });

  const release = (event: PointerEvent): void => {
    if (!pointers.delete(event.pointerId) || !press) return;
    const done = press;
    dropDraft();
    press = null;
    if (done.line && done.dragged && done.id && event.type === 'pointerup') host.linked(done.id, at(event));
    if (done.dragged && done.node) host.dropped();
    if (!done.dragged && event.type === 'pointerup') host.pressed(done.id);
  };
  stage.addEventListener('pointerup', release);
  stage.addEventListener('pointercancel', release);

  stage.addEventListener('wheel', (event: WheelEvent) => {
    event.preventDefault();
    host.setCamera(wheelZoom(host.camera(), at(event), event.deltaY));
  }, { passive: false });

  stage.addEventListener('keydown', (event: KeyboardEvent) => {
    if (event.key === 'Escape') host.pressed(null);
    const id = idOf(event.target);
    if (!id || (event.key !== 'Enter' && event.key !== ' ')) return;
    event.preventDefault();
    host.pressed(id);
  });
}
