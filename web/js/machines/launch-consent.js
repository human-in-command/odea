/*
 * Odea v2 — launch-consent.js:
 * The consent block of a tool on a machine: the sentence, the button and what
 * became of it. Shared by "For You" and the Machines screen.
 */

import { api, clear, errorBox, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { launchConsentView } from './launch-consent-pure.js';

/**
 * @param {Parameters<typeof launchConsentView>[0] & { machineId: number | string, toolId: string }} c
 *   `toolId`: the tool as the server names it; `tool`: the name shown.
 * @param {() => unknown} onGiven rereads the screen: the button's answer is not shown ahead of it.
 * @returns {HTMLElement}
 */
export function launchConsentBlock(c, onGiven) {
  const view = launchConsentView(c);
  const stat = h('div', { class: 'lc-stat', role: 'status' });
  const button = view.canGive ? h('button', { class: 'btn primary small lc-give', type: 'button',
    text: tp('consent.accept'), dataset: { key: `consent|${c.machineId}|${c.toolId}` } }) : null;
  if (button) {
    button.addEventListener('click', async () => {
      button.disabled = true;
      clear(stat);
      try {
        await api('POST', `/api/v3/ui/machines/${c.machineId}/consent`, { tool: c.toolId });
        await onGiven();
      } catch (e) {
        button.disabled = false;
        // A caught value is unknown under strict typing; the refusal status is read from it, and errorBox takes the error as it is.
        const err = /** @type {{status?: number}} */ (e);
        if (err.status !== 401) stat.appendChild(errorBox(e));
      }
    });
  }
  return h('div', { class: 'lc-block' },
    h('p', { class: 'lc-sentence', text: view.sentence }),
    view.status ? h('p', { class: 'lc-status' + (view.failed ? ' err' : ''), text: view.status }) : null,
    button, stat);
}
