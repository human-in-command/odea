
import { api, clear, errorBox, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.js';
import { launchConsentView } from './launch-consent-pure.ts';

/**
 * @param onGiven rereads the screen: the button's answer is not shown ahead of it.
 */
export function launchConsentBlock(c: Parameters<typeof launchConsentView>[0] & { machineId: number | string, toolId: string }, onGiven: () => unknown): HTMLElement {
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
        // Caught value is unknown under strict typing; read status for errorBox.
        const err = (e as {status?: number});
        if (err.status !== 401) stat.appendChild(errorBox(e));
      }
    });
  }
  return h('div', { class: 'lc-block' },
    h('p', { class: 'lc-sentence', text: view.sentence }),
    view.status ? h('p', { class: 'lc-status' + (view.failed ? ' err' : ''), text: view.status }) : null,
    button, stat);
}
