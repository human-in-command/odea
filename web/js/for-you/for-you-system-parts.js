// @ts-check

import { clear, copyText, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.js';
import { gauge } from '../participants/participants.ts';
import { formatDiffValue, formatPreflightField } from '../projects/repositories-pure.ts';
import { invitationMessage } from '../threads/gateway-pure.js';
import { formatShortDateTime } from '../core/formats-pure.ts';
import { gatewayProposalView } from './for-you-sections-pure.js';

/** @typedef {import('./for-you-system-pure.js').SystemView} SystemView */

/** @param {SystemView} view @returns {Node | null} what a kind shows under its sentences */
export function extraNodes(view) {
  const item = view.item;
  if (view.kind === 'compaction' && item.metrics && item.metrics.context_used != null) {
    return h('p', { class: 'pt-sys-context' }, `${tp('sys.context')} `, gauge(item.metrics));
  }
  if (view.kind === 'alert' && item.diff?.length) {
    const empty = tp('pt.project_alert_empty');
    return h('ul', { class: 'pt-alert-diff' }, ...item.diff.map((/** @type {any} */ d) => h('li', {},
      h('code', { text: formatPreflightField(d.field, tp) }), ': ',
      h('span', { class: 'pt-diff-before', text: formatDiffValue(d.before, empty) }), ' → ',
      h('span', { class: 'pt-diff-after', text: formatDiffValue(d.after, empty) }))));
  }
  return null;
}

/** @param {string|null|undefined} iso */
const whenAt = (iso) => { try { return formatShortDateTime(new Date(iso || '')); } catch (e) { return iso || ''; } };

/**
 * The approved gateway keeps its link and code on the card until "Done".
 * @param {HTMLElement} card
 * @param {SystemView} view
 * @param {any} answer
 * @param {() => void} done
 */
export function gatewayResult(card, view, answer, done) {
  const v = gatewayProposalView(view.item);
  const gw = answer?.gateway || {};
  const revoked = v.action === 'extend' || v.action === 'revoke';
  const text = revoked ? '' : invitationMessage(gw, whenAt);
  const nodes = [h('b', { text: v.approvedTitle })];
  if (revoked && !text) {
    nodes.push(h('p', { text: tp(v.action === 'revoke' ? 'pt.gw_prop_revoked_hint' : 'pt.gw_prop_extended_hint') }));
  } else {
    const copy = h('button', { class: 'btn', type: 'button', text: tp('pt.gw_prop_copy') });
    copy.onclick = async () => {
      const ok = await copyText(text);
      copy.textContent = ok ? tp('pt.gw_prop_copied') : tp('pt.gw_prop_copy_denied');
    };
    nodes.push(h('p', { text: tp('pt.gw_prop_share_hint') }));
    if (gw.link) nodes.push(h('div', { class: 'pt-gwp-field' }, h('span', { class: 'pt-gwp-label', text: tp('pt.gw_prop_link') }), h('code', { text: gw.link })));
    if (gw.code) nodes.push(h('div', { class: 'pt-gwp-field' }, h('span', { class: 'pt-gwp-label', text: tp('pt.gw_prop_code') }), h('code', { text: gw.code })));
    nodes.push(copy);
  }
  const finish = h('button', { class: 'btn primary', type: 'button', text: tp('sys.done'), onclick: done });
  const side = /** @type {HTMLElement} */ (card.querySelector('.pt-free') || card);
  if (card.dataset.height) card.dataset.frozen = card.dataset.height;
  card.querySelector('.pt-copts')?.remove();
  (card.querySelector('.pt-oc-text .pt-cbody') || card.querySelector('.pt-cbody') || side)
    .appendChild(h('div', { class: 'pt-gwp-result' }, nodes));
  clear(side).append(finish);
}
