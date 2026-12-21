// @ts-check
/*
 * Odea — dialog-pure.js:
 * DOM-free state and keyboard decision logic for the shared dialog module (`dialog.js`).
 */

export const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(', ');

/** @type {Set<string>} */
export const DIALOG_ROLES = new Set(['dialog', 'alertdialog']);

/**
 * Normalizes a dialog ARIA role to the closed set (`dialog` | `alertdialog`).
 * @param {string | undefined | null} role
 * @returns {'dialog' | 'alertdialog'}
 */
export function normalizeDialogRole(role) {
  return role === 'alertdialog' ? 'alertdialog' : 'dialog';
}

/**
 * Computes standard ARIA attributes for a dialog root element.
 * @param {{ role?: string | null, modal?: boolean, label?: string | null, labelledBy?: string | null, describedBy?: string | null }} [opts]
 * @returns {Record<string, string>}
 */
export function dialogAttributes(opts = {}) {
  /** @type {Record<string, string>} */
  const attrs = { role: normalizeDialogRole(opts.role) };
  if (opts.modal) attrs['aria-modal'] = 'true';
  if (opts.label) attrs['aria-label'] = opts.label;
  if (opts.labelledBy) attrs['aria-labelledby'] = opts.labelledBy;
  if (opts.describedBy) attrs['aria-describedby'] = opts.describedBy;
  return attrs;
}

/**
 * Pushes or promotes a dialog entry to the top of the LIFO dialog stack.
 * @template {{ id: number | string }} T
 * @param {readonly T[]} stack
 * @param {T} entry
 * @returns {T[]}
 */
export function pushDialogEntry(stack, entry) {
  return [...stack.filter((x) => x.id !== entry.id), entry];
}

/**
 * Removes a dialog entry by id from the stack.
 * @template {{ id: number | string }} T
 * @param {readonly T[]} stack
 * @param {number | string} id
 * @returns {T[]}
 */
export function removeDialogEntry(stack, id) {
  return stack.filter((x) => x.id !== id);
}

/**
 * Returns the topmost open dialog entry, or null when the stack is empty.
 * @template {{ id: number | string }} T
 * @param {readonly T[]} stack
 * @returns {T | null}
 */
export function topDialogEntry(stack) {
  return stack.length ? stack[stack.length - 1] : null;
}

/**
 * Computes the next focusable index for a modal Tab / Shift+Tab focus trap.
 * @param {number} currentIndex
 * @param {number} count
 * @param {boolean} shiftKey
 * @returns {number}
 */
export function nextTabIndex(currentIndex, count, shiftKey) {
  if (count <= 0) return -1;
  if (currentIndex < 0 || currentIndex >= count) return shiftKey ? count - 1 : 0;
  if (shiftKey) return currentIndex === 0 ? count - 1 : currentIndex - 1;
  return currentIndex === count - 1 ? 0 : currentIndex + 1;
}

/**
 * Whether an element tag name is a text/form field where Escape may blur first.
 * @param {string | undefined | null} tagName
 * @returns {boolean}
 */
export function isFormFieldTag(tagName) {
  const up = String(tagName || '').toUpperCase();
  return up === 'INPUT' || up === 'TEXTAREA' || up === 'SELECT';
}

/**
 * Pure keyboard decision for the active dialog on Escape and Tab.
 * @param {{ key: string, shiftKey?: boolean }} ev
 * @param {{
 *   isTop: boolean,
 *   blocked?: boolean,
 *   modal?: boolean,
 *   closeOnEscape?: boolean,
 *   blurFieldOnEscape?: boolean,
 *   inField?: boolean,
 *   currentIndex?: number,
 *   focusableCount?: number,
 *   insideDialog?: boolean,
 * }} opts
 * @returns {{ action: 'close' | 'blur' | 'trap' | 'ignore', preventDefault: boolean, stopPropagation: boolean, focusIndex: number }}
 */
export function dialogKeyDecision(ev, opts) {
  const ignore = { action: /** @type {'ignore'} */ ('ignore'), preventDefault: false, stopPropagation: false, focusIndex: -1 };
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
