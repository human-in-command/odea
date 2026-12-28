import {
  DEFAULT_VIEWPORT_MARGIN,
  clampPopoverTransform,
  clampPopoverX,
  shouldClampPopover,
} from './popover-clamp-pure.ts';

const trackedPopovers: Map<HTMLElement, { margin?: number }> = new Map();
let resizeBound = false;

export function resetPopoverClamp(el: HTMLElement | null): void {
  if (el && el.style) el.style.transform = '';
}

export function clampPopover(el: HTMLElement | null, opts: { margin?: number } = {}): number {
  if (!el || typeof el.getBoundingClientRect !== 'function') {
    resetPopoverClamp(el);
    return 0;
  }
  const position = typeof getComputedStyle === 'function' ? getComputedStyle(el).position : '';
  if (!shouldClampPopover(position, Boolean(el.hidden))) {
    resetPopoverClamp(el);
    return 0;
  }
  if (el.style) el.style.transform = '';
  const rect = el.getBoundingClientRect();
  const docWidth = typeof document !== 'undefined' && document.documentElement ? document.documentElement.clientWidth : 0;
  const viewportWidth = typeof window !== 'undefined' && window.innerWidth ? window.innerWidth : docWidth;
  const margin = opts.margin !== undefined ? opts.margin : DEFAULT_VIEWPORT_MARGIN;
  const shiftX = clampPopoverX({ left: rect.left, right: rect.right, viewportWidth, margin });
  if (el.style) el.style.transform = clampPopoverTransform(shiftX);
  return shiftX;
}

function onViewportResize(): void {
  for (const [el, opts] of trackedPopovers.entries()) {
    if (!el.isConnected) {
      trackedPopovers.delete(el);
      continue;
    }
    if (el.hidden) resetPopoverClamp(el);
    else clampPopover(el, opts);
  }
}

export function bindPopoverClamp(el: HTMLElement, opts: { margin?: number } = {}): { clamp: () => number; reset: () => void } {
  trackedPopovers.set(el, opts);
  if (!resizeBound && typeof window !== 'undefined' && typeof window.addEventListener === 'function') {
    resizeBound = true;
    window.addEventListener('resize', onViewportResize);
  }
  return {
    clamp: () => clampPopover(el, opts),
    reset: () => resetPopoverClamp(el),
  };
}
