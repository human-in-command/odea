import { h } from '../core/core-dom.ts';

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
