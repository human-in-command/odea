/*
 * Odea v2 — levels-panel-newer.js:
 * under a level of the "Levels" panel, the newer model it does not use yet (#1742), with
 * "Use it" and "Keep the current one". Nothing changes on screen before the server
 * answered: the panel is then read again. Pure logic: levels-panel-newer-pure.js.
 */

import { api } from '../core/core.js';
import { h } from '../core/core-dom.js';
import { tp } from '../i18n/i18n-pure.js';
import { newerModelLines } from './levels-panel-newer-pure.js';

/** Sends one choice with both buttons held, then has the panel read again. */
/**
 * @param {HTMLElement} box
 * @param {() => unknown} onChanged
 * @param {string} method
 * @param {string} path
 * @param {object} body
 */
async function send(box, onChanged, method, path, body) {
  const buttons = box.querySelectorAll('button');
  const error = /** @type {HTMLElement} */ (box.querySelector('.lv-newer-error'));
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

/** The blocks of one level, none when nothing newer is offered there. */
/**
 * @param {Parameters<typeof newerModelLines>[0]} view
 * @param {number} rank
 * @param {Parameters<typeof newerModelLines>[2]} names
 * @param {() => unknown} onChanged
 * @returns {HTMLElement[]}
 */
export function renderNewerModels(view, rank, names, onChanged) {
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
          onclick: (/** @type {Event} */ ev) => {
            ev.stopPropagation();
            send(box, onChanged, 'PUT', '/api/v3/ui/model-selection/levels', line.use);
          },
        }),
        h('button', {
          class: 'lv-fold-pill',
          type: 'button',
          text: tp('levels.newer_keep'),
          onclick: (/** @type {Event} */ ev) => {
            ev.stopPropagation();
            send(box, onChanged, 'POST', '/api/v3/ui/model-selection/hidden-newer-models', line.keep);
          },
        })),
      h('p', { class: 'lv-newer-error', role: 'alert' }));
    return box;
  });
}
