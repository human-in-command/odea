
import { api, clear, copyButton, doSessionName, errorBox, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { welcomeFacts, welcomeNoticeText, welcomeOutcome, welcomeText, welcomeView } from './session-welcome-pure.js';

/** @typedef {import('./session-actions-core.js').ActionSession} ActionSession */
/** @typedef {import('./session-actions-core.js').Strip} Strip */

/**
 * @param {ActionSession} s
 * @param {{fermer: () => void}} o
 * @returns {Strip}
 */
export function welcomeStrip(s, o) {
  const title = tp('sw.title', { nom: doSessionName(s) });
  const facts = h('div', { class: 'faint ss-welcome-facts' });
  const area = h('div', { class: 'ss-welcome-area' }, h('span', { class: 'faint', text: tp('gs.loading_lower') }));
  /** @type {string} */
  let current = '';
  const copy = copyButton(() => current, tp('sw.copy_tag'));
  copy.hidden = true;
  const close = h('button', { class: 'btn', type: 'button', text: tp('common.close') });
  close.addEventListener('click', () => o.fermer());
  const el = h('div', { class: 'gs-strip confirm', role: 'group', 'aria-label': title },
    h('div', { class: 'gs-strip-title' }, h('b', { text: title })),
    h('div', { class: 'faint', text: tp('sw.read_only') }),
    facts, area,
    h('div', { class: 'gs-strip-act' }, h('span', { class: 'pt-fill' }), copy, close));
  el.focusGeste = () => {
    el.scrollIntoView({ block: 'nearest' });
    close.focus({ preventScroll: true });
  };
  api('GET', `/api/v3/sessions/${s.id}/served-welcome`).then((w) => {
    current = welcomeText(w);
    const f = welcomeFacts(w);
    const view = welcomeView(w);
    facts.textContent = [f.when, f.size, f.characters, f.form].filter(Boolean).join(' · ');
    clear(area).append(h('pre', { class: 'ss-welcome-body', text: view.text }));
    copy.hidden = false;
  }).catch((e) => {
    const outcome = welcomeOutcome(e);
    if (outcome === 'signed_out') return;
    const notice = welcomeNoticeText(outcome);
    clear(area).append(notice ? h('div', { class: 'faint', text: notice }) : errorBox(e));
  });
  return el;
}
