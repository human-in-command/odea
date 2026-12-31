import { api, clear, errorBox, h } from '../core/core.ts';
import { toolDisplayName } from '../core/tools.ts';
import { formatShortDayTime } from '../core/formats-pure.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { asksKey, keyRequestLines, modeConsequenceKeys, requestAwaitsAnswer, settingValueKey, subscriptionRequestsSignature } from './for-you-subscription-request-pure.ts';
import type { SubscriptionRequestCard } from './for-you-subscription-request-pure.ts';

let shown: HTMLElement | null = null;
let shownSignature = '';

export function subscriptionRequestsBox(list: SubscriptionRequestCard[], reload: () => void): HTMLElement | null {
  if (!list.length) {
    shown = null;
    shownSignature = '';
    return null;
  }
  const signature = `${currentAppLanguage()}|${subscriptionRequestsSignature(list)}`;
  if (shown && signature === shownSignature) return shown;
  shownSignature = signature;
  shown = h('section', { class: 'se-list', role: 'region', 'aria-label': tp('sr.title') },
    h('div', { class: 'section-title' }, h('span', { text: tp('sr.title') })),
    list.map((card) => requestCard(card, reload)));
  return shown;
}

function requestCard(card: SubscriptionRequestCard, reload: () => void): HTMLElement {
  const pending = requestAwaitsAnswer(card);
  return h('article', { class: 'card se-card', dataset: { request: String(card.id), state: card.state } },
    h('header', { class: 'se-head' },
      h('h3', { class: 'se-session', text: card.label }),
      h('span', { class: 'se-role', text: card.provider })),
    card.requester ? h('p', { class: 'se-who', text: tp('ke.from', { who: card.requester }) }) : null,
    (asksKey(card) ? keyTexts(card) : settingTexts(card)).map((text) => h('p', { class: 'se-status', text })),
    card.why ? h('p', { class: 'se-who', text: tp('sr.why', { why: card.why }) }) : null,
    card.thread_id ? h('p', { class: 'se-thread' },
      h('a', { class: 'link', href: `/threads/${card.thread_id}`, text: tp('ke.thread', { id: String(card.thread_id) }) })) : null,
    h('p', { class: 'se-activity', text: activityText(card) }),
    pending ? answers(card, reload) : null);
}

function activityText(card: SubscriptionRequestCard): string {
  if (!requestAwaitsAnswer(card)) return tp('ke.on_its_way', { machine: card.machine });
  const when = formatShortDayTime(new Date(card.expires_at));
  return tp(asksKey(card) ? 'ke.expires' : 'sr.expires', { when });
}

function keyTexts(card: SubscriptionRequestCard): string[] {
  const named = { ...card, stops_tools: (card.stops_tools || []).map(toolDisplayName) };
  return [tp('ke.title'), ...keyRequestLines(named).map((line) => tp(line.key, line.values))];
}

function settingTexts(card: SubscriptionRequestCard): string[] {
  const named = (value: string): string => {
    const key = settingValueKey(card.setting, value);
    if (key) return tp(key);
    return card.setting === 'preferred_tool' ? toolDisplayName(value) : value;
  };
  const change = tp(`sr.change_${card.setting}`, { before: named(card.value_before), value: named(card.value) });
  return [change, ...modeConsequenceKeys(card).map((key) => tp(key))];
}

function answers(card: SubscriptionRequestCard, reload: () => void): HTMLElement {
  const accept = h('button', { class: 'btn primary', type: 'button', text: tp(asksKey(card) ? 'ke.accept' : 'sr.accept') });
  const refuse = h('button', { class: 'btn', type: 'button', text: tp('ke.refuse') });
  const failure = h('div', { class: 'se-failure', role: 'alert' });
  const decide = async (decision: 'approve' | 'refuse') => {
    accept.disabled = true;
    refuse.disabled = true;
    clear(failure);
    try {
      if (decision === 'approve') {
        await api('POST', `/api/v3/ui/subscription-requests/${card.id}/approve`);
      } else {
        await api('POST', `/api/v3/ui/subscription-requests/${card.id}/refuse`);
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
