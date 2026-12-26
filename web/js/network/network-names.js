
import { $, appendAll, clear, h } from '../core/core.js';
import { armedWakeup } from './network-pure.js';
import { clockIcon } from '../wakeups/wakeups-display.js';
import { dateOrTime, wakeupTip } from '../wakeups/wakeups-display-pure.js';
import { presenceLine } from '../participants/guest-presence-pure.js';
import { t as tr } from '../i18n/i18n.js';

import { humLabel } from './network-view-names-pure.js';

export { humLabel };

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

function diamondIcon() {
  const NS = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(NS, 'svg');
  for (const [k, v] of [['viewBox', '0 0 12 12'], ['width', '10'], ['height', '10'],
    ['aria-hidden', 'true'], ['class', 'ic ic-diamond']]) svg.setAttribute(k, v);
  const p = document.createElementNS(NS, 'path');
  p.setAttribute('d', 'M6 1.5 10.5 6 6 10.5 1.5 6Z');
  p.setAttribute('fill', 'currentColor');
  svg.appendChild(p);
  return svg;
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
  if (whenAt) el.dataset.wake = '1'; else delete el.dataset.wake;
  const kids = [];
  // Prepend wake-up badge before subject so ellipsis truncation never hides it.
  if (whenAt) {
    kids.push(h('span', { class: 'gl-wakeup', title: wakeupTip(pr) },
      clockIcon(), h('span', { class: 'gl-wakeup-when', text: whenAt })));
  } else {
    kids.push(diamondIcon());
  }
  kids.push(h('span', { class: 'gl-name', text: subject }));
  appendAll(clear(el), kids);
}
