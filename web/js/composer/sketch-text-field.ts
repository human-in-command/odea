import { tp } from '../i18n/i18n-pure.ts';
import { h } from '../core/core.ts';
import { floatingFieldPosition } from './sketch-board-pure.ts';

export function floatingTextField(canvas: HTMLCanvasElement, onClosed: () => void) {
  const input = h('input', {
    type: 'text',
    class: 'sk-input-txt',
    maxlength: '80',
    placeholder: tp('crq.text_ph'),
    hidden: true,
  });
  let pending: ((value: string) => void) | null = null;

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

  input.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key === 'Enter') { ev.preventDefault(); ev.stopPropagation(); validate(false); }
    if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); validate(true); }
  });
  input.addEventListener('blur', () => validate(false));

  const open = (x: number, y: number, initialValue: string, center: boolean, done: (value: string) => void) => {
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
