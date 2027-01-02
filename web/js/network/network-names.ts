
import { $, h } from '../core/core.ts';
import { armedWakeup } from './network-pure.ts';
import { clockIcon } from '../wakeups/wakeups-display.ts';
import { dateOrTime, wakeupTip } from '../wakeups/wakeups-display-pure.ts';
import { presenceLine } from '../participants/guest-presence-pure.ts';
import { t as tr } from '../i18n/i18n.ts';

import type { UiOverviewThread, UiOverviewWakeup } from '../../../tests/front/types/api.generated.js';
import { humLabel } from './network-view-names-pure.ts';
import { shownCrewName } from './network-structure-layer-pure.ts';
import { structureLayerActive, structureSign } from './network-structure-sign.ts';

export { humLabel };

const SHORT_STATE: Record<string, string> = { ecoute: 'en écoute', actif: 'actif', vu: 'vu récemment', muet: 'muet' };

export function guestTag(
  el: HTMLElement | null | undefined,
  x: {
    name?: string;
    display_name?: string;
    active?: boolean;
    presence?: NonNullable<Parameters<typeof presenceLine>[0]>['presence'];
  },
) {
  const name = x.display_name || humLabel(x);
  const near = x.active ? presenceLine({ presence: x.presence }) : null;
  const sig = `${name}|${x.active ? 1 : 0}|${near ? near.etat : ''}`;
  if (!el || el.dataset.inv === sig) return;
  el.dataset.inv = sig;
  el.classList.toggle('clos', !x.active);
  el.replaceChildren(...[document.createTextNode(name),
    h('span', { class: 'gl-inv', text: x.active ? tr('net.guest') : tr('net.guest_closed') }),
    near ? h('span', { class: `gl-pres ${near.etat}`, text: tr('net.guest_' + near.etat) || SHORT_STATE[near.etat] || '' }) : null].filter(Boolean) as Node[]);
  el.title = near ? `${name} — ${near.texte}` : '';
}

function labelThread(t: { subject: string }) {
  return t.subject.length > 34 ? t.subject.slice(0, 33) + '…' : t.subject;
}

export function threadTag(el: HTMLElement, t: { subject: string; next_wakeup?: UiOverviewWakeup | null; crew?: UiOverviewThread['crew'] }) {
  const pr = armedWakeup(t);
  const whenAt = pr ? dateOrTime(pr.at) : '';
  const subject = labelThread(t);
  const structure = shownCrewName(t, structureLayerActive());
  const sig = `${whenAt}|${subject}|${structure}`;
  if (el.dataset.sig === sig) return;
  el.dataset.sig = sig;
  el.textContent = subject;
  if (structure) el.prepend(structureSign(structure));
  el.classList.toggle('held', !!structure);
  // Prepend wake-up badge before subject so ellipsis truncation never hides it.
  if (whenAt) {
    el.prepend(h('span', { class: 'gl-wakeup', title: wakeupTip(pr) },
      clockIcon(), whenAt));
  }
}
