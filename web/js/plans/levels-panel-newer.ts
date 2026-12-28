
import { api } from '../core/core.ts';
import { h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { newerModelLines } from './levels-panel-newer-pure.ts';

async function send(box: HTMLElement, onChanged: () => unknown, method: string, path: string, body: object) {
  const buttons = box.querySelectorAll('button');
  const error = ((box.querySelector('.lv-newer-error')) as HTMLElement);
  buttons.forEach((b) => { b.disabled = true; });
  error.textContent = '';
  try {
    await api(method, path, body);
  } catch (e) {
    buttons.forEach((b) => { b.disabled = false; });
    error.textContent = tp('levels.newer_failed');
    return;
  }
  await onChanged();
}

export function renderNewerModels(view: Parameters<typeof newerModelLines>[0], rank: number, names: Parameters<typeof newerModelLines>[2], onChanged: () => unknown): HTMLElement[] {
  return newerModelLines(view, rank, names).map((line) => {
    const box = h('div', { class: 'lv-newer' },
      h('p', { class: 'lv-newer-text' }, h('b', { text: line.text }), ' ', h('small', { text: line.account })),
      h('p', { class: 'lv-newer-meta', text: line.price }),
      line.machines ? h('p', { class: 'lv-newer-warn', text: line.machines }) : null,
      h('div', { class: 'lv-newer-actions' },
        h('button', {
          class: 'lv-fold-pill',
          type: 'button',
          text: tp('levels.newer_use'),
          onclick: (ev: Event) => {
            ev.stopPropagation();
            send(box, onChanged, 'PUT', '/api/v3/ui/model-selection/levels', line.use);
          },
        }),
        h('button', {
          class: 'lv-fold-pill',
          type: 'button',
          text: tp('levels.newer_keep'),
          onclick: (ev: Event) => {
            ev.stopPropagation();
            send(box, onChanged, 'POST', '/api/v3/ui/model-selection/hidden-newer-models', line.keep);
          },
        })),
      h('p', { class: 'lv-newer-error', role: 'alert' }));
    return box;
  });
}
