export const MENU_ITEM_SELECTOR = [
  '[role="menuitem"]:not([disabled]):not([hidden])',
  '[role="menuitemradio"]:not([disabled]):not([hidden])',
  '[role="menuitemcheckbox"]:not([disabled]):not([hidden])',
].join(', ');

export interface MenuItemSpec {
  separator?: boolean;
  label?: string;
  help?: string | null;
  danger?: boolean;
  disabled?: boolean;
  checked?: boolean;
  role?: 'menuitem' | 'menuitemradio' | 'menuitemcheckbox';
  className?: string;
  title?: string | null;
  ariaLabel?: string | null;
  dataset?: Record<string, string>;
  action?: (() => void) | null;
  onSelect?: (() => void) | null;
}

export function normalizeMenuItems(items: readonly (MenuItemSpec | '-' | null | undefined | false)[]): MenuItemSpec[] {
  const out: MenuItemSpec[] = [];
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

export function nextMenuIndex(currentIndex: number, count: number, delta: number): number {
  if (count <= 0) return -1;
  if (currentIndex < 0 || currentIndex >= count) return delta >= 0 ? 0 : count - 1;
  return (currentIndex + delta + count) % count;
}

export function menuKeyDecision(
  ev: { key: string; ctrlKey?: boolean; metaKey?: boolean; altKey?: boolean },
  opts: {
    orientation?: 'vertical' | 'horizontal' | 'both';
    activeIndex?: number;
    count?: number;
    inTextInput?: boolean;
    closeOnTab?: boolean;
    insideOrTrigger?: boolean;
  } = {},
): {
  action: 'focus' | 'close' | 'ignore';
  nextIndex: number;
  restoreFocus: boolean;
  preventDefault: boolean;
  stopPropagation: boolean;
} {
  const ignore = {
    action: ('ignore' as 'ignore'),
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

export function computeMenuPosition(
  anchorRect: { left: number; right: number; top: number; bottom: number },
  menuSize: { width?: number; height?: number },
  viewport: { width: number; height: number },
  opts: { maxWidth?: number; margin?: number; gap?: number; align?: 'left' | 'right'; fallbackHeight?: number } = {},
): { left: number; top: number; width: number; placement: 'bottom' | 'top' } {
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
  let placement: 'bottom' | 'top' = 'bottom';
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
