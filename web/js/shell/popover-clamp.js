// @ts-check

import {
  DEFAULT_VIEWPORT_MARGIN,
  clampPopoverTransform,
  clampPopoverX,
  shouldClampPopover,
} from './popover-clamp-pure.js';

/** @type {Map<HTMLElement, { margin?: number }>} */
const trackedPopovers = new Map();
let resizeBound = false;

/** @param {HTMLElement | null} el */
export function resetPopoverClamp(el) {
  if (el && el.style) el.style.transform = '';
}

/**
 * @param {HTMLElement | null} el
 * @param {{ margin?: number }} [opts]
 * @returns {number}
 */
export function clampPopover(el, opts = {}) {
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

function onViewportResize() {
  for (const [el, opts] of trackedPopovers.entries()) {
    if (!el.isConnected) {
      trackedPopovers.delete(el);
      continue;
    }
    if (el.hidden) resetPopoverClamp(el);
    else clampPopover(el, opts);
  }
}

/**
 * @param {HTMLElement} el
 * @param {{ margin?: number }} [opts]
 * @returns {{ clamp: () => number, reset: () => void }}
 */
export function bindPopoverClamp(el, opts = {}) {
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
