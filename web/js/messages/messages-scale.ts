import { adjustScaleBatch, type ScaleKind, type ScaleTargetItem } from './messages-scale-pure.ts';

const wideBlockWidths = new WeakMap<object, number>();

function resolveScaleTarget(el: HTMLElement): { kind: ScaleKind; target: HTMLElement | SVGElement } | null {
  if (el.classList.contains('table-wrap')) {
    const target = el.querySelector('table');
    return target ? { kind: 'table', target } : null;
  }
  if (el.classList.contains('mermaid-block')) {
    const target = el.querySelector('svg');
    return target ? { kind: 'figure', target } : null;
  }
  if (el.classList.contains('math-block')) {
    const target = el.firstElementChild as HTMLElement | null;
    return target ? { kind: 'figure', target } : null;
  }
  return null;
}

function currentZoomOf(target: HTMLElement | SVGElement): number {
  const raw = target.style.zoom;
  if (!raw) return 1;
  const parsed = Number(raw);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : 1;
}

function toScaleItem(el: HTMLElement): ScaleTargetItem | null {
  const resolved = resolveScaleTarget(el);
  if (!resolved) return null;
  const { kind, target } = resolved;
  return {
    key: el,
    kind,
    currentZoom: currentZoomOf(target),
    readClientWidth: () => el.clientWidth,
    readScrollWidth: () => el.scrollWidth,
    writeZoom: (zoom: string) => { target.style.zoom = zoom; },
  };
}

export function adjustScale(el: HTMLElement): void {
  const item = toScaleItem(el);
  if (!item) return;
  adjustScaleBatch([item], wideBlockWidths, true);
}

export function scaleWideBlocks(
  elements: readonly HTMLElement[],
  isPhone: boolean,
  onDisconnected?: (el: HTMLElement) => void,
): void {
  const unique = new Set(elements);
  const items: ScaleTargetItem[] = [];
  for (const el of unique) {
    if (!el.isConnected) {
      wideBlockWidths.delete(el);
      onDisconnected?.(el);
      continue;
    }
    if (el.closest('.doc-body') || el.closest('#view-pourtoi')) continue;
    if (isPhone) {
      wideBlockWidths.delete(el);
      const resolved = resolveScaleTarget(el);
      if (resolved && resolved.target.style.zoom) resolved.target.style.zoom = '';
      continue;
    }
    const item = toScaleItem(el);
    if (item) items.push(item);
  }
  if (items.length) adjustScaleBatch(items, wideBlockWidths, false);
}
