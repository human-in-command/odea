export const TAP = { mouseTol: 6, fingerTol: 14, maxPress: 700, doubleMs: 500, doubleDist: 40 };


export type TapDown = { x: number; y: number; t: number; id: number };
export type TapLast = { id: unknown; t: number; x: number; y: number };
export type TapEvent = { pointerId: number; pointerType: string; button?: number; clientX: number; clientY: number; timeStamp: number; type?: string };

export function pressTap(activeCount: number, ev: TapEvent): TapDown | null {
  if (activeCount > 1) return null;
  if (ev.pointerType === 'mouse' && ev.button !== 0) return null;
  return { x: ev.clientX, y: ev.clientY, t: ev.timeStamp, id: ev.pointerId };
}

export function releaseIsTap(down: TapDown | null, ev: TapEvent): boolean {
  if (!down || down.id !== ev.pointerId || ev.type === 'pointercancel') return false;
  const tol = ev.pointerType === 'mouse' ? TAP.mouseTol : TAP.fingerTol;
  const moves = Math.hypot(ev.clientX - down.x, ev.clientY - down.y);
  return !(moves > tol || ev.timeStamp - down.t > TAP.maxPress);
}

export function nextTap(last: TapLast | null, target: { id: unknown } | null | undefined, ev: TapEvent): { double: boolean, last: TapLast | null } {
  const now = ev.timeStamp;
  const double = !!(target && last && last.id === target.id && now - last.t < TAP.doubleMs &&
                    Math.hypot(ev.clientX - last.x, ev.clientY - last.y) < TAP.doubleDist);
  return { double, last: double ? null : { id: target ? target.id : null, t: now, x: ev.clientX, y: ev.clientY } };
}

export function keptName<N, H extends { node?: N }>(hit: H | null | undefined, read: { node: N, left: number, right: number, top: number, bottom: number } | null | undefined, x: number, y: number, { named, box, there }: {named: boolean, box: (node: N) => {left: number, right: number, top: number, bottom: number}, there: (node: N) => boolean}): {hit: H | { node: N } | null | undefined, read: { node: N, left: number, right: number, top: number, bottom: number } | null} {
  if (named && hit && hit.node !== undefined) {
    if (read && read.node === hit.node) return { hit, read };
    const r = box(hit.node);
    return { hit, read: { node: hit.node, left: r.left - 2, right: r.right + 2, top: r.top - 2, bottom: r.bottom + 2 } };
  }
  if (read && there(read.node) && x >= read.left && x <= read.right && y >= read.top && y <= read.bottom) {
    return { hit: { node: read.node }, read };
  }
  return { hit, read: null };
}
