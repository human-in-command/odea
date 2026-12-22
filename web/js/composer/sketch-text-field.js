/*
 * Odea v2 — sketch-text-field.js:
 * the light field floating over the sketch board, for the Text tool or the double-click in
 * a frame.
 */

import { tp } from '../i18n/i18n-pure.js';
import { h } from '../core/core.js';
import { floatingFieldPosition } from './sketch-board-pure.js';

/**
 * Returns `{ input, open(x, y, initialValue, center, done), validate(cancel) }`. `x` and `y`
 * are board coordinates; `done(value)` receives the trimmed text on Enter or blur, not on
 * Escape; `onClosed` runs after every closing.
 * @param {HTMLCanvasElement} canvas
 * @param {() => void} onClosed
 */
export function floatingTextField(canvas, onClosed) {
  const input = h('input', {
    type: 'text',
    class: 'sk-input-txt',
    maxlength: '80',
    placeholder: tp('crq.text_ph'),
    hidden: true,
  });
  /** @type {((value: string) => void) | null} */
  let pending = null;

  const validate = (cancel = false) => {
    if (input.hidden) return;
    const fn = pending;
    pending = null;
    const val = input.value.trim();
    input.hidden = true;
    input.value = '';
    if (!cancel && fn) fn(val);
    onClosed();
  };

  input.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key === 'Enter') { ev.preventDefault(); ev.stopPropagation(); validate(false); }
    if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); validate(true); }
  });
  input.addEventListener('blur', () => validate(false));

  /**
   * @param {number} x
   * @param {number} y
   * @param {string} initialValue
   * @param {boolean} center
   * @param {(value: string) => void} done
   */
  const open = (x, y, initialValue, center, done) => {
    validate(false);
    const { left, top } = floatingFieldPosition(x, y, canvas.getBoundingClientRect(), center);
    input.style.left = `${left}px`;
    input.style.top = `${top}px`;
    input.value = initialValue || '';
    pending = done;
    input.hidden = false;
    requestAnimationFrame(() => { input.focus(); input.select(); });
  };

  return { input, open, validate };
}
