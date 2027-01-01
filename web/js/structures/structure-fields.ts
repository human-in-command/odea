import { h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';

export function choice<Value>(name: string, options: readonly (readonly [string, Value])[], current: Value, pick: (value: Value) => void): HTMLElement {
  return h('div', { class: 'seg' }, options.map(([text, value], index) => h('button', {
    type: 'button', text, class: value === current ? 'on' : '', 'aria-pressed': String(value === current),
    dataset: { field: `${name}:${index}` }, onclick: () => pick(value),
  })));
}

export function entry(name: string, value: string, label: string, take: (text: string) => string): HTMLInputElement {
  const input = h('input', { class: 'st-entry', type: 'text', value, dataset: { field: name }, 'aria-label': label }) as HTMLInputElement;
  input.addEventListener('change', () => { input.value = take(input.value); });
  return input;
}

export const removal = (name: string, label: string, onclick: () => void): HTMLElement =>
  h('button', { type: 'button', class: 'st-x', dataset: { field: name }, title: label, 'aria-label': label, text: '×', onclick }) as HTMLElement;

export function adder(name: string, label: string, options: readonly (readonly [string, string])[], pick: (value: string) => void): HTMLElement | null {
  if (!options.length) return null;
  const select = h('select', { class: 'st-entry', dataset: { field: name }, 'aria-label': label },
    h('option', { value: '', text: label }), options.map(([value, text]) => h('option', { value, text }))) as HTMLSelectElement;
  select.addEventListener('change', () => { if (select.value) pick(select.value); });
  return select;
}

export function chips(name: string, items: readonly (readonly [string, () => void])[], more: HTMLElement | null): HTMLElement {
  return h('div', { class: 'st-line-of' },
    items.map(([text, remove], index) => h('span', { class: 'st-chip' }, text, removal(`${name}:${index}`, `${tp('structures.remove')} ${text}`, remove))),
    more) as HTMLElement;
}

export function toggles(name: string, options: readonly (readonly [string, string])[], picked: Set<string>): HTMLElement {
  return h('div', { class: 'seg st-toggles' }, options.map(([value, text]) => {
    const button = h('button', { type: 'button', text, class: picked.has(value) ? 'on' : '', 'aria-pressed': String(picked.has(value)),
      dataset: { field: `${name}:${value}` } }) as HTMLButtonElement;
    button.addEventListener('click', () => {
      if (!picked.delete(value)) picked.add(value);
      button.classList.toggle('on', picked.has(value));
      button.setAttribute('aria-pressed', String(picked.has(value)));
    });
    return button;
  })) as HTMLElement;
}
