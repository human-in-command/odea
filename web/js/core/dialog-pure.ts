export const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(', ');

export const DIALOG_ROLES = new Set<string>(['dialog', 'alertdialog']);

export function normalizeDialogRole(role: string | undefined | null): 'dialog' | 'alertdialog' {
  return role === 'alertdialog' ? 'alertdialog' : 'dialog';
}

export function dialogAttributes(opts: { role?: string | null; modal?: boolean; label?: string | null; labelledBy?: string | null; describedBy?: string | null } = {}): Record<string, string> {
  const attrs: Record<string, string> = { role: normalizeDialogRole(opts.role) };
  if (opts.modal) attrs['aria-modal'] = 'true';
  if (opts.label) attrs['aria-label'] = opts.label;
  if (opts.labelledBy) attrs['aria-labelledby'] = opts.labelledBy;
  if (opts.describedBy) attrs['aria-describedby'] = opts.describedBy;
  return attrs;
}

export function pushDialogEntry<T extends { id: number | string }>(stack: readonly T[], entry: T): T[] {
  return [...stack.filter((x) => x.id !== entry.id), entry];
}

export function removeDialogEntry<T extends { id: number | string }>(stack: readonly T[], id: number | string): T[] {
  return stack.filter((x) => x.id !== id);
}

export function topDialogEntry<T extends { id: number | string }>(stack: readonly T[]): T | null {
  return stack.length ? stack[stack.length - 1] : null;
}

export function nextTabIndex(currentIndex: number, count: number, shiftKey: boolean): number {
  if (count <= 0) return -1;
  if (currentIndex < 0 || currentIndex >= count) return shiftKey ? count - 1 : 0;
  if (shiftKey) return currentIndex === 0 ? count - 1 : currentIndex - 1;
  return currentIndex === count - 1 ? 0 : currentIndex + 1;
}

export function isFormFieldTag(tagName: string | undefined | null): boolean {
  const up = String(tagName || '').toUpperCase();
  return up === 'INPUT' || up === 'TEXTAREA' || up === 'SELECT';
}

export function dialogKeyDecision(
  ev: { key: string; shiftKey?: boolean },
  opts: {
    isTop: boolean;
    blocked?: boolean;
    modal?: boolean;
    closeOnEscape?: boolean;
    blurFieldOnEscape?: boolean;
    inField?: boolean;
    currentIndex?: number;
    focusableCount?: number;
    insideDialog?: boolean;
  },
): { action: 'close' | 'blur' | 'trap' | 'ignore'; preventDefault: boolean; stopPropagation: boolean; focusIndex: number } {
  const ignore = { action: ('ignore' as 'ignore'), preventDefault: false, stopPropagation: false, focusIndex: -1 };
  if (!opts.isTop || opts.blocked) return ignore;

  if (ev.key === 'Escape') {
    if (opts.blurFieldOnEscape && opts.inField) {
      return { action: 'blur', preventDefault: true, stopPropagation: true, focusIndex: -1 };
    }
    if (opts.closeOnEscape !== false) {
      return { action: 'close', preventDefault: true, stopPropagation: true, focusIndex: -1 };
    }
    return ignore;
  }

  if (ev.key === 'Tab' && opts.modal) {
    const count = opts.focusableCount ?? 0;
    if (count <= 0) return ignore;
    const idx = opts.insideDialog
      ? nextTabIndex(opts.currentIndex ?? -1, count, Boolean(ev.shiftKey))
      : (ev.shiftKey ? count - 1 : 0);
    return { action: 'trap', preventDefault: true, stopPropagation: false, focusIndex: idx };
  }

  return ignore;
}
