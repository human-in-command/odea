import { ago, api, clear, errorBox, h } from '../core/core.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import {
  sessionEndCanAnswer, sessionEndStatusKey, sessionEndThreadName, sessionEndsSignature,
} from './for-you-session-end-pure.ts';
import type { SessionEnd } from './for-you-session-end-pure.ts';

let shown: HTMLElement | null = null;
let shownSignature = '';

export function sessionEndsBox(list: SessionEnd[], reload: () => void): HTMLElement | null {
  if (!list.length) {
    shown = null;
    shownSignature = '';
    return null;
  }
  const signature = `${currentAppLanguage()}|${sessionEndsSignature(list)}`;
  if (shown && signature === shownSignature) {
    updateActivity(shown, list);
    return shown;
  }
  shownSignature = signature;
  shown = h('section', { class: 'se-list', role: 'region', 'aria-label': tp('se.aria') },
    h('div', { class: 'section-title' }, h('span', { text: tp('se.title') })),
    list.map((card) => sessionEndCard(card, reload)));
  return shown;
}

function updateActivity(box: HTMLElement, list: SessionEnd[]) {
  for (const card of list) {
    const line = box.querySelector<HTMLElement>(`.se-activity[data-sid="${card.session_id}"]`);
    const text = activityText(card);
    if (line && line.textContent !== text) line.textContent = text;
  }
}

function activityText(card: SessionEnd): string {
  return card.last_activity_at ? tp('se.last_activity', { ago: ago(card.last_activity_at) }) : tp('se.no_activity');
}

function sessionEndCard(card: SessionEnd, reload: () => void): HTMLElement {
  const thread = sessionEndThreadName(card);
  const threadLine = thread
    ? h('p', { class: 'se-thread' }, tp('se.thread') + ' ',
      card.thread_id === null ? h('span', { text: thread }) : h('a', { class: 'link', href: `/threads/${card.thread_id}`, text: thread }))
    : null;
  return h('article', { class: 'card se-card', dataset: { sid: String(card.session_id), state: card.state } },
    h('header', { class: 'se-head' },
      h('h3', { class: 'se-session', text: tp('se.session', { code: card.session_code, tool: card.tool, machine: card.machine }) }),
      card.role ? h('span', { class: 'se-role', text: card.role }) : null),
    h('p', { class: 'se-who', text: tp('se.asks', { who: card.requester, when: ago(card.requested_at) }) }),
    h('p', { class: 'se-activity', dataset: { sid: String(card.session_id) }, text: activityText(card) }),
    threadLine,
    h('blockquote', { class: 'se-reason' },
      h('span', { class: 'se-reason-label', text: tp('se.reason') }),
      h('p', { text: card.reason })),
    h('p', { class: 'se-status', role: 'status', text: tp(sessionEndStatusKey(card)) }),
    sessionEndCanAnswer(card) ? answers(card, reload) : null);
}

function answers(card: SessionEnd, reload: () => void): HTMLElement {
  const end = h('button', { class: 'btn primary', type: 'button', text: tp('se.end') });
  const keep = h('button', { class: 'btn', type: 'button', text: tp('se.keep') });
  const failure = h('div', { class: 'se-failure', role: 'alert' });
  const decide = async (decision: 'approve' | 'refuse') => {
    end.disabled = true;
    keep.disabled = true;
    clear(failure);
    try {
      if (decision === 'approve') {
        await api('POST', `/api/v3/ui/session-termination-requests/${card.id}/approve`);
      } else {
        await api('POST', `/api/v3/ui/session-termination-requests/${card.id}/refuse`);
      }
    } catch (e) {
      clear(failure).appendChild(errorBox(e));
      end.disabled = false;
      keep.disabled = false;
      return;
    }
    reload();
  };
  end.addEventListener('click', () => decide('approve'));
  keep.addEventListener('click', () => decide('refuse'));
  return h('div', { class: 'se-answers' }, end, keep, failure);
}
