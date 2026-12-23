/*
 * Odea v2 — the user's interface, network-names.js:
 * the text of the labels of the Network view: a human, a guest (with their access state), a
 * thread (subject and coming wake-up). Stateless: elements are redone only when their
 * signature changes.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $, h } from '../core/core.js';
import { armedWakeup } from './network-pure.js';
import { clockIcon } from '../wakeups/wakeups-display.js';
import { dateOrTime, wakeupTip } from '../wakeups/wakeups-display-pure.js';
import { presenceLine } from '../participants/guest-presence-pure.js';
import { t as tr } from '../i18n/i18n.js';

/**
 * The label of a human: "emma · humain". No code nor repository: they have none; the name
 * is enough, the type says the rest. The machine lives in the tooltip (handle name@machine).
 * @param {{name?: string}|null|undefined} x
 */
export function humLabel(x) {
  return x && x.name ? x.name.charAt(0).toUpperCase() + x.name.slice(1) : '';
}

/**
 * the label of a guest, "Jean" then "INVITÉ" in amber (redone only if the name changes).
 */
/** @type {Record<string, string>} */
const SHORT_STATE = { ecoute: 'en écoute', actif: 'actif', vu: 'vu récemment', muet: 'muet' };

/**
 * @param {HTMLElement|null|undefined} el
 * @param {{name?: string, display_name?: string, active?: boolean,
 *   presence?: NonNullable<Parameters<typeof presenceLine>[0]>['presence']}} x
 */
export function guestTag(el, x) {
  const name = x.display_name || humLabel(x);
  // their presence ("listening", "silent for 40 min") reads there.
  const near = x.active ? presenceLine({ presence: x.presence }) : null;
  const sig = `${name}|${x.active ? 1 : 0}|${near ? near.etat : ''}`;
  if (!el || el.dataset.inv === sig) return;
  el.dataset.inv = sig;
  // closed access, pale (they spoke in the period).
  el.classList.toggle('clos', !x.active);
  el.replaceChildren(...[document.createTextNode(name),
    h('span', { class: 'gl-inv', text: x.active ? tr('net.guest') : tr('net.guest_closed') }),
    near ? h('span', { class: `gl-pres ${near.etat}`, text: tr('net.guest_' + near.etat) || SHORT_STATE[near.etat] || '' }) : null].filter(Boolean));
  el.title = near ? `${name} — ${near.texte}` : '';
}

/**
 * The subject of a thread, cut at 40 characters, then its number of messages over the
 * period, on hover only.
 */
function labelThread(/** @type {{subject: string}} */ t) {
  return t.subject.length > 34 ? t.subject.slice(0, 33) + '…' : t.subject;
}

/**
 * the label of a thread, and before its subject, if it has a coming wake-up, the clock and
 * its time ("13:01", or "16/11" another day), before the subject, so the ellipsis never cuts
 * it. No mark in 3D: a thread whose label is hidden (overlap) does not show it. Rebuilt only
 * when the time or subject changes.
 */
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
  if (whenAt) {
    el.prepend(h('span', { class: 'gl-wakeup', title: wakeupTip(pr) },
      clockIcon(), whenAt));
  }
}
