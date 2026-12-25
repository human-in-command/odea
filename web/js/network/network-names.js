
import { $, h } from '../core/core.js';
import { armedWakeup } from './network-pure.js';
import { clockIcon } from '../wakeups/wakeups-display.js';
import { dateOrTime, wakeupTip } from '../wakeups/wakeups-display-pure.js';
import { presenceLine } from '../participants/guest-presence-pure.js';
import { t as tr } from '../i18n/i18n.js';

/**
 * @param {{name?: string}|null|undefined} x
 */
export function humLabel(x) {
  return x && x.name ? x.name.charAt(0).toUpperCase() + x.name.slice(1) : '';
}

/** @type {Record<string, string>} */
const SHORT_STATE = { ecoute: 'en écoute', actif: 'actif', vu: 'vu récemment', muet: 'muet' };

/**
 * @param {HTMLElement|null|undefined} el
 * @param {{name?: string, display_name?: string, active?: boolean,
 *   presence?: NonNullable<Parameters<typeof presenceLine>[0]>['presence']}} x
 */
export function guestTag(el, x) {
  const name = x.display_name || humLabel(x);
  const near = x.active ? presenceLine({ presence: x.presence }) : null;
  const sig = `${name}|${x.active ? 1 : 0}|${near ? near.etat : ''}`;
  if (!el || el.dataset.inv === sig) return;
  el.dataset.inv = sig;
  el.classList.toggle('clos', !x.active);
  el.replaceChildren(...[document.createTextNode(name),
    h('span', { class: 'gl-inv', text: x.active ? tr('net.guest') : tr('net.guest_closed') }),
    near ? h('span', { class: `gl-pres ${near.etat}`, text: tr('net.guest_' + near.etat) || SHORT_STATE[near.etat] || '' }) : null].filter(Boolean));
  el.title = near ? `${name} — ${near.texte}` : '';
}

function labelThread(/** @type {{subject: string}} */ t) {
  return t.subject.length > 34 ? t.subject.slice(0, 33) + '…' : t.subject;
}

/**
 * @param {HTMLElement} el
 * @param {{subject: string, next_wakeup?: import('../../../tests/front/types/api.generated.js').UiOverviewWakeup|null}} t
 */
export function threadTag(el, t) {
  const pr = armedWakeup(t);
  const whenAt = pr ? dateOrTime(pr.at) : '';
  const subject = labelThread(t);
  const sig = `${whenAt}|${subject}`;
  if (el.dataset.sig === sig) return;
  el.dataset.sig = sig;
  el.textContent = subject;
  // Prepend wake-up badge before subject so ellipsis truncation never hides it.
  if (whenAt) {
    el.prepend(h('span', { class: 'gl-wakeup', title: wakeupTip(pr) },
      clockIcon(), whenAt));
  }
}
