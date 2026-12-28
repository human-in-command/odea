// @ts-check

import { clear, errorBox, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.js';

/**
 * @typedef {object} Option
 * @property {string} id
 * @property {string} label
 * @property {string} [detail]
 * @property {{field: string, placeholder: string}} [reason]
 */

/**
 * The lettered answers of a question, then "Send".
 * @template {Option} T
 * @param {T[]} options
 * @param {{held: {id: string|null, reason: string}, send: (option: T, reason: string) => Promise<void>}} on
 */
export function choiceBlock(options, { held, send }) {
  const stat = h('div', { class: 'pt-qstat' });
  const button = h('button', { class: 'btn primary', type: 'button', text: tp('pt.send') });
  const reason = h('input', { class: 'pt-permission-reason', type: 'text', maxlength: '200', hidden: true });
  let inFlight = false;
  const chosen = () => options.find((o) => o.id === held.id);
  const buttons = options.map((option, i) => h('button', { class: 'pt-copt', type: 'button', 'aria-pressed': 'false' },
    h('span', { class: 'pt-k', text: String.fromCharCode(65 + i) }),
    h('span', { class: 'pt-copt-t' }, h('span', { class: 'pt-copt-l', text: option.label }),
      option.detail ? h('span', { class: 'pt-copt-d', text: option.detail }) : null)));
  const paint = () => {
    buttons.forEach((b, i) => {
      const on = options[i].id === held.id;
      b.classList.toggle('chosen', on);
      b.setAttribute('aria-pressed', String(on));
      b.disabled = inFlight;
    });
    const wanted = chosen()?.reason;
    reason.hidden = !wanted;
    reason.placeholder = wanted?.placeholder || '';
    reason.setAttribute('aria-label', wanted?.placeholder || '');
    reason.disabled = inFlight;
    button.disabled = inFlight || !chosen();
  };
  const submit = async () => {
    const option = chosen();
    if (!option || inFlight) return;
    inFlight = true;
    clear(stat);
    paint();
    try {
      await send(option, option.reason ? reason.value.trim() : '');
    } catch (e) {
      if (e.status !== 401) stat.appendChild(errorBox(e));
    }
    inFlight = false;
    paint();
  };
  buttons.forEach((b, i) => b.addEventListener('click', () => {
    held.id = held.id === options[i].id ? null : options[i].id;
    paint();
  }));
  reason.value = held.reason;
  reason.addEventListener('input', () => { held.reason = reason.value; });
  reason.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key === 'Enter') { ev.preventDefault(); submit(); }
  });
  button.addEventListener('click', submit);
  paint();
  return {
    answers: h('div', { class: 'pt-copts' }, buttons),
    side: h('div', { class: 'pt-free' }, reason, h('div', { class: 'pt-reply' }, button), stat),
    chosen: () => buttons[options.findIndex((o) => o.id === held.id)] || null,
  };
}
