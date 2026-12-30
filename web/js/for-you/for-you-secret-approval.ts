import { ago, api, clear, errorBox, h, toolName } from '../core/core.ts';
import { formatShortDayTime } from '../core/formats-pure.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { secretApprovalsSignature, secretRecipientText, secretThreadName } from './for-you-secret-approval-pure.ts';
import type { SecretApproval } from './for-you-secret-approval-pure.ts';

let shown: HTMLElement | null = null;
let shownSignature = '';

export function secretApprovalsBox(list: SecretApproval[], reload: () => void): HTMLElement | null {
  if (!list.length) {
    shown = null;
    shownSignature = '';
    return null;
  }
  const signature = `${currentAppLanguage()}|${secretApprovalsSignature(list)}`;
  if (shown && signature === shownSignature) return shown;
  shownSignature = signature;
  shown = h('section', { class: 'se-list', role: 'region', 'aria-label': tp('sa.aria') },
    h('div', { class: 'section-title' }, h('span', { text: tp('sa.title') })),
    list.map((card) => secretApprovalCard(card, reload)));
  return shown;
}

function secretApprovalCard(card: SecretApproval, reload: () => void): HTMLElement {
  const recipient = secretRecipientText(card, toolName(card.recipient_tool));
  return h('article', { class: 'card se-card', dataset: { secret: String(card.id), state: 'pending' } },
    h('header', { class: 'se-head' },
      h('h3', { class: 'se-session', text: card.label || tp('sa.no_label') }),
      card.sender_role ? h('span', { class: 'se-role', text: card.sender_role }) : null),
    h('p', { class: 'se-who', text: tp('sa.from', { who: card.sender, code: card.sender_session_code, when: ago(card.requested_at) }) }),
    h('p', { class: 'se-status', text: tp(recipient.key, recipient.values) }),
    h('p', { class: 'se-thread' }, tp('sa.thread') + ' ',
      h('a', { class: 'link', href: `/threads/${card.thread_id}`, text: secretThreadName(card) })),
    h('p', { class: 'se-activity', text: tp('sa.expires', { when: formatShortDayTime(new Date(card.expires_at)) }) }),
    answers(card, reload));
}

function answers(card: SecretApproval, reload: () => void): HTMLElement {
  const accept = h('button', { class: 'btn primary', type: 'button', text: tp('sa.accept') });
  const refuse = h('button', { class: 'btn', type: 'button', text: tp('sa.refuse') });
  const failure = h('div', { class: 'se-failure', role: 'alert' });
  const decide = async (decision: 'approve' | 'refuse') => {
    accept.disabled = true;
    refuse.disabled = true;
    clear(failure);
    try {
      if (decision === 'approve') {
        await api('POST', `/api/v3/ui/secret-approvals/${card.id}/approve`);
      } else {
        await api('POST', `/api/v3/ui/secret-approvals/${card.id}/refuse`);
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
