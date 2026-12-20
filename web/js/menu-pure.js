// @ts-check
/*
 * Odea — menu-pure.js:
 * DOM-free menu item normalization, keyboard navigation state machine, and floating menu
 * placement geometry for the shared menu module (`menu.js`).
 */

export const MENU_ITEM_SELECTOR = [
  '[role="menuitem"]:not([disabled]):not([hidden])',
  '[role="menuitemradio"]:not([disabled]):not([hidden])',
  '[role="menuitemcheckbox"]:not([disabled]):not([hidden])',
].join(', ');

/**
 * Normalizes declarative menu items, turning `'-'` into `{ separator: true }`.
 * @typedef {{
 *   separator?: boolean,
 *   label?: string,
 *   help?: string | null,
 *   danger?: boolean,
 *   disabled?: boolean,
 *   checked?: boolean,
 *   role?: 'menuitem' | 'menuitemradio' | 'menuitemcheckbox',
 *   className?: string,
 *   title?: string | null,
 *   ariaLabel?: string | null,
 *   dataset?: Record<string, string>,
 *   action?: (() => void) | null,
 *   onSelect?: (() => void) | null,
 * }} MenuItemSpec
 *
 * @param {readonly (MenuItemSpec | '-' | null | undefined | false)[]} items
 * @returns {MenuItemSpec[]}
 */
export function normalizeMenuItems(items) {
  /** @type {MenuItemSpec[]} */
  const out = [];
  for (const raw of items || []) {
    if (!raw) continue;
    if (raw === '-' || raw.separator) {
      out.push({ separator: true });
      continue;
    }
    const role = raw.role === 'menuitemradio' || raw.role === 'menuitemcheckbox' ? raw.role : 'menuitem';
    out.push({
      ...raw,
      separator: false,
      role,
      danger: Boolean(raw.danger),
      disabled: Boolean(raw.disabled),
      onSelect: raw.onSelect || raw.action || null,
    });
  }
  return out;
}

/**
 * Computes the next active item index with wrap-around navigation.
 * @param {number} currentIndex
 * @param {number} count
 * @param {number} delta
 * @returns {number}
 */
export function nextMenuIndex(currentIndex, count, delta) {
  if (count <= 0) return -1;
  if (currentIndex < 0 || currentIndex >= count) return delta >= 0 ? 0 : count - 1;
  return (currentIndex + delta + count) % count;
}

/**
 * Pure keyboard decision for an open menu.
 * @param {{ key: string, ctrlKey?: boolean, metaKey?: boolean, altKey?: boolean }} ev
 * @param {{
 *   orientation?: 'vertical' | 'horizontal' | 'both',
 *   activeIndex?: number,
 *   count?: number,
 *   inTextInput?: boolean,
 *   closeOnTab?: boolean,
 *   insideOrTrigger?: boolean,
 * }} [opts]
 * @returns {{
 *   action: 'focus' | 'close' | 'ignore',
 *   nextIndex: number,
 *   restoreFocus: boolean,
 *   preventDefault: boolean,
 *   stopPropagation: boolean,
 * }}
 */
export function menuKeyDecision(ev, opts = {}) {
  const ignore = {
    action: /** @type {'ignore'} */ ('ignore'),
    nextIndex: -1,
    restoreFocus: false,
    preventDefault: false,
    stopPropagation: false,
  };

  if (ev.key === 'Escape') {
    return { action: 'close', nextIndex: -1, restoreFocus: true, preventDefault: true, stopPropagation: true };
  }
  if (ev.key === 'Tab') {
    if (opts.closeOnTab !== false) {
      return { action: 'close', nextIndex: -1, restoreFocus: false, preventDefault: false, stopPropagation: false };
    }
    return ignore;
  }
  if (opts.inTextInput || opts.insideOrTrigger === false || ev.ctrlKey || ev.metaKey || ev.altKey) {
    return ignore;
  }

  const count = opts.count ?? 0;
  if (count <= 0) return ignore;
  const activeIndex = opts.activeIndex ?? -1;
  const orientation = opts.orientation || 'vertical';
  const allowV = orientation === 'vertical' || orientation === 'both';
  const allowH = orientation === 'horizontal' || orientation === 'both';

  let delta = 0;
  if ((allowV && ev.key === 'ArrowDown') || (allowH && ev.key === 'ArrowRight')) delta = 1;
  else if ((allowV && ev.key === 'ArrowUp') || (allowH && ev.key === 'ArrowLeft')) delta = -1;

  if (delta !== 0) {
    return {
      action: 'focus',
      nextIndex: nextMenuIndex(activeIndex, count, delta),
      restoreFocus: false,
      preventDefault: true,
      stopPropagation: true,
    };
  }
  if (ev.key === 'Home') {
    return { action: 'focus', nextIndex: 0, restoreFocus: false, preventDefault: true, stopPropagation: true };
  }
  if (ev.key === 'End') {
    return { action: 'focus', nextIndex: count - 1, restoreFocus: false, preventDefault: true, stopPropagation: true };
  }

  return ignore;
}

/**
 * Computes fixed-position coordinates for a floating portal menu anchored to a trigger rect.
 * @param {{ left: number, right: number, top: number, bottom: number }} anchorRect
 * @param {{ width?: number, height?: number }} menuSize
 * @param {{ width: number, height: number }} viewport
 * @param {{ maxWidth?: number, margin?: number, gap?: number, align?: 'left' | 'right', fallbackHeight?: number }} [opts]
 * @returns {{ left: number, top: number, width: number, placement: 'bottom' | 'top' }}
 */
export function computeMenuPosition(anchorRect, menuSize, viewport, opts = {}) {
  const margin = opts.margin ?? 8;
  const gap = opts.gap ?? 4;
  const maxWidth = opts.maxWidth ?? 300;
  const fallbackHeight = opts.fallbackHeight ?? 140;
  const align = opts.align === 'left' ? 'left' : 'right';

  const width = Math.min(maxWidth, Math.max(0, viewport.width - margin * 2));
  const rawLeft = align === 'left' ? anchorRect.left : anchorRect.right - width;
  const left = Math.max(margin, Math.min(rawLeft, viewport.width - width - margin));

  const height = menuSize.height || fallbackHeight;
  let top = anchorRect.bottom + gap;
  /** @type {'bottom' | 'top'} */
  let placement = 'bottom';
  if (top + height > viewport.height - margin && anchorRect.top - height - gap > margin) {
    top = anchorRect.top - height - gap;
    placement = 'top';
  }
  top = Math.max(margin, Math.min(top, viewport.height - height - margin));

  return {
    left: Math.round(left),
    top: Math.round(top),
    width: Math.round(width),
    placement,
  };
}
