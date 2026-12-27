// @ts-check

import { h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';

/**
 * @param {string} command
 * @returns {HTMLElement}
 */
export function ptCodeShort(command) {
  return h('div', { class: 'pt-compactions' },
    h('div', { class: 'card pt-compact' },
      h('div', { class: 'pt-compact-head' },
        h('span', { class: 'pt-compact-name', text: tp('pt.short_code') })),
      h('p', { class: 'pt-compact-line', text: tp('pt.short_code_detail') }),
      command ? h('code', { class: 'pt-qmeta mono pt-command', text: command }) : null));
}
