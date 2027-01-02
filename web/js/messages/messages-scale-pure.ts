export type ScaleKind = 'table' | 'figure';

export const SCALE_MIN: Readonly<Record<ScaleKind, number>> = { table: 0.55, figure: 0.45 };
export const SCALE_MAX_PASSES = 6;

export interface ScaleTargetItem {
  key: object;
  kind: ScaleKind;
  currentZoom: number;
  readClientWidth: () => number;
  readScrollWidth: () => number;
  writeZoom: (zoom: string) => void;
}

interface PendingScale {
  item: ScaleTargetItem;
  min: number;
  z: number;
  passes: number;
}

export function scaleMinFor(kind: ScaleKind): number {
  return SCALE_MIN[kind];
}

export function widthUnchanged(previousWidth: number | undefined, currentWidth: number): boolean {
  return previousWidth !== undefined && previousWidth === currentWidth;
}

export function nextScaleZoom(
  currentZoom: number,
  clientWidth: number,
  scrollWidth: number,
  min: number,
): number | null {
  if (clientWidth <= 0 || scrollWidth <= clientWidth + 1 || currentZoom <= min) return null;
  return Math.max(min, currentZoom * (clientWidth / scrollWidth) - 0.005);
}

export function adjustScaleBatch(
  items: readonly ScaleTargetItem[],
  lastWidths?: WeakMap<object, number>,
  forceReset = false,
): void {
  if (!items.length) return;

  const firstPass: Array<{ item: ScaleTargetItem; cw: number; sw: number; needsReset: boolean }> = [];
  for (const item of items) {
    const cw = item.readClientWidth();
    if (cw <= 0) continue;
    if (!forceReset && lastWidths && widthUnchanged(lastWidths.get(item.key), cw)) continue;
    lastWidths?.set(item.key, cw);
    const needsReset = item.currentZoom !== 1;
    const sw = needsReset ? 0 : item.readScrollWidth();
    firstPass.push({ item, cw, sw, needsReset });
  }
  if (!firstPass.length) return;

  let pending: PendingScale[] = [];
  for (const entry of firstPass) {
    const min = scaleMinFor(entry.item.kind);
    if (entry.needsReset) {
      entry.item.writeZoom('');
      pending.push({ item: entry.item, min, z: 1, passes: 0 });
      continue;
    }
    const next = nextScaleZoom(1, entry.cw, entry.sw, min);
    if (next === null) continue;
    entry.item.writeZoom(String(next));
    if (next > min && 1 < SCALE_MAX_PASSES) {
      pending.push({ item: entry.item, min, z: next, passes: 1 });
    }
  }

  while (pending.length > 0) {
    const measured = pending.map((p) => ({
      p,
      cw: p.item.readClientWidth(),
      sw: p.item.readScrollWidth(),
    }));
    const nextPending: PendingScale[] = [];
    for (const { p, cw, sw } of measured) {
      const next = nextScaleZoom(p.z, cw, sw, p.min);
      if (next === null) continue;
      p.item.writeZoom(String(next));
      p.z = next;
      p.passes += 1;
      if (p.passes < SCALE_MAX_PASSES && p.z > p.min) nextPending.push(p);
    }
    pending = nextPending;
  }
}
