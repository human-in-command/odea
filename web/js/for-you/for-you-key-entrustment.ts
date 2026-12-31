import { api, clear, errorBox, h } from '../core/core.ts';
import { toolDisplayName } from '../core/tools.ts';
import { formatShortDayTime } from '../core/formats-pure.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { keyEntrustmentAwaitsAnswer, keyEntrustmentLines, keyEntrustmentsSignature } from './for-you-key-entrustment-pure.ts';
import type { KeyEntrustmentCard } from './for-you-key-entrustment-pure.ts';

let shown: HTMLElement | null = null;
let shownSignature = '';

export function keyEntrustmentsBox(list: KeyEntrustmentCard[], reload: () => void): HTMLElement | null {
  if (!list.length) {
    shown = null;
    shownSignature = '';
    return null;
  }
  const signature = `${currentAppLanguage()}|${keyEntrustmentsSignature(list)}`;
  if (shown && signature === shownSignature) return shown;
  shownSignature = signature;
  shown = h('section', { class: 'se-list', role: 'region', 'aria-label': tp('ke.aria') },
    h('div', { class: 'section-title' }, h('span', { text: tp('ke.title') })),
    list.map((card) => keyEntrustmentCard(card, reload)));
  return shown;
}

function keyEntrustmentCard(card: KeyEntrustmentCard, reload: () => void): HTMLElement {
  const pending = keyEntrustmentAwaitsAnswer(card);
  return h('article', { class: 'card se-card', dataset: { entrustment: String(card.id), state: card.state } },
    h('header', { class: 'se-head' },
      h('h3', { class: 'se-session', text: card.label }),
      h('span', { class: 'se-role', text: card.provider })),
    card.requester ? h('p', { class: 'se-who', text: tp('ke.from', { who: card.requester }) }) : null,
    keyEntrustmentLines({ ...card, stops_tools: (card.stops_tools || []).map(toolDisplayName) }).map((line) => h('p', { class: 'se-status', text: tp(line.key, line.values) })),
    card.thread_id ? h('p', { class: 'se-thread' },
      h('a', { class: 'link', href: `/threads/${card.thread_id}`, text: tp('ke.thread', { id: String(card.thread_id) }) })) : null,
    h('p', { class: 'se-activity', text: pending
      ? tp('ke.expires', { when: formatShortDayTime(new Date(card.expires_at)) })
      : tp('ke.on_its_way', { machine: card.machine }) }),
    pending ? answers(card, reload) : null);
}

function answers(card: KeyEntrustmentCard, reload: () => void): HTMLElement {
  const accept = h('button', { class: 'btn primary', type: 'button', text: tp('ke.accept') });
  const refuse = h('button', { class: 'btn', type: 'button', text: tp('ke.refuse') });
  const failure = h('div', { class: 'se-failure', role: 'alert' });
  const decide = async (decision: 'approve' | 'refuse') => {
    accept.disabled = true;
    refuse.disabled = true;
    clear(failure);
    try {
      if (decision === 'approve') {
        await api('POST', `/api/v3/ui/key-entrustments/${card.id}/approve`);
      } else {
        await api('POST', `/api/v3/ui/key-entrustments/${card.id}/refuse`);
      }
    } catch (e) {
      clear(failure).appendChild(errorBox(e));
      accept.disabled = false;
      refuse.disabled = false;
      return;
    }
    reload();
  };
  accept.addEventListener('click', () => decide('approve'));
  refuse.addEventListener('click', () => decide('refuse'));
  return h('div', { class: 'se-answers' }, accept, refuse, failure);
}
