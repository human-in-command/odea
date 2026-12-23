/*
 * Odea v2 — machines-redraw.js:
 * the DOM view state kept across the redraws of the Machines screen: the field values,
 * the caret, the folds and the boxes the user opened, and the focus (captured before a redraw
 * and restored after it). Native ES module, no build tool; imported by machines.js.
 */

import { restorable } from './machines-view-pure.js';
/**
 * The fields a view keeps: inputs, selects and text areas.
 * @param {HTMLElement} el
 * @returns {NodeListOf<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>}
 */
const fieldsOf = (el) => el.querySelectorAll(FIELDS);
/**
 * The folds of a view.
 * @param {HTMLElement} el
 * @returns {NodeListOf<HTMLDetailsElement>}
 */
const detailsOf = (el) => el.querySelectorAll('details[data-key]');
/**
 * The boxes a view keeps hidden or shown.
 * @param {HTMLElement} el
 * @returns {NodeListOf<HTMLElement>}
 */
const boxesOf = (el) => el.querySelectorAll('[data-keep-hidden][data-key]');
/**
 * The title of the screen, which takes the focus after a redraw.
 * @param {HTMLElement} el
 * @returns {HTMLElement | null}
 */
export const titleOf = (el) => el.querySelector('h1');

/**
 * What `captureView` keeps of a field, a fold or a box, under its key.
 * @typedef {{value?: string, start?: number | null, end?: number | null, open?: boolean, hidden?: boolean}} SavedState
 */
const FIELDS = 'input:not([type=checkbox]):not([type=radio]), select, textarea';
/** @param {Element} n */
const keyOf = (n) => (n instanceof HTMLElement && n.dataset.key) || n.id || null;
/**
 * @param {HTMLElement} el
 * @returns {boolean}
 */
export function typingIn(el) {
  // The focused element is any Element; only a field of the screen carries a value to poll.
  const a = /** @type {HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement | null} */ (document.activeElement);
  return !!a && el.contains(a) && a.hasAttribute('data-poll-free') && a.value !== '';
}

/** @param {HTMLElement} el */
export function captureView(el) {
  /** @type {Map<string, SavedState>} */
  const saved = new Map();
  fieldsOf(el).forEach((n) => {
    const k = keyOf(n);
    if (!k) return;
    let start = null;
    let end = null;
    try { if ('selectionStart' in n) { start = n.selectionStart; end = n.selectionEnd; } } catch (e) { /* number: no caret */ }
    saved.set(`field|${k}`, { value: n.value, start, end });
  });
  detailsOf(el).forEach((n) => saved.set(`fold|${n.dataset.key}`, { open: n.open }));
  boxesOf(el).forEach((n) => saved.set(`box|${n.dataset.key}`, { hidden: n.hidden }));
  const a = document.activeElement;
  const focus = a && el.contains(a) && a !== el ? (a.matches(FIELDS) ? `field|${keyOf(a)}` : keyOf(a)) : null;
  return { saved, focus };
}

/**
 * @param {HTMLElement} el
 * @param {{saved: Map<string, SavedState>, focus: string | null}} kept
 */
export function restoreView(el, { saved, focus }) {
  fieldsOf(el).forEach((n) => {
    const r = restorable(saved.get(`field|${keyOf(n)}`), 'field');
    if (!r || !('value' in r)) return;
    n.value = r.value;
    if (focus === `field|${keyOf(n)}`) {
      n.focus({ preventScroll: true });
      try { if ('setSelectionRange' in n) n.setSelectionRange(r.start, r.end); } catch (e) { /* no caret */ }
    }
  });
  detailsOf(el).forEach((n) => {
    const r = restorable(saved.get(`fold|${n.dataset.key}`), 'fold');
    if (r && 'open' in r) n.open = r.open;
  });
  boxesOf(el).forEach((n) => {
    const r = restorable(saved.get(`box|${n.dataset.key}`), 'box');
    if (r && 'hidden' in r) n.hidden = r.hidden;
  });
  if (focus && !focus.startsWith('field|')) {
    const n = [...el.querySelectorAll('[data-key], [id]')].find((x) => keyOf(x) === focus);
    if (n instanceof HTMLElement) n.focus({ preventScroll: true });
  }
}
