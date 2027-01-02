import { h, navigate } from '../core/core.ts';
import { refNodes, renderText } from '../messages/messages.ts';
import { eachAnswerStateEl } from '../messages/question-answers.ts';
import { tp, currentAppLanguage } from '../i18n/i18n-pure.ts';
import { formatDateTime, formatHourMinute } from '../core/formats-pure.ts';
import { normalizePermissions, permissionLabel } from '../threads/gateway-pure.ts';
import { isReading } from '../documents/all-documents-basics-pure.ts';
import { shownBlocks } from '../decks/decks-version-pure.ts';
import { loadDeckDetail, richPanelCards } from './for-you-deck.ts';
import { splitOption } from './for-you-pure.ts';
import {
  answerWords, chosenOptions, entryActor, entryHeader, entryOutcomeText, entrySettledBy, entryText, entryTitle,
  isToday, settledBy, settledByThread, splitQuestion, threadNote,
} from './for-you-frieze-pure.ts';
import { t } from '../i18n/i18n.ts';

export type HistoryItem = import('./for-you-frieze-pure.ts').HistoryItem;
export type HistoryEntry = import('./for-you-frieze-pure.ts').HistoryEntry;

export function whenText(iso: string) {
  const at = new Date(iso);
  const format = isToday(iso, new Date()) ? formatHourMinute : formatDateTime;
  return format(at, currentAppLanguage());
}

function settledLine(item: HistoryItem) {
  if (item.waiting) {
    return h('p', { class: 'pt-fr-state is-reminded' },
      h('b', { text: tp('frise.reminded_waiting') }), ` · ${whenText(item.created_at)}`);
  }
  if (settledByThread(item)) {
    return h('p', { class: 'pt-fr-state by-closed' },
      h('b', { text: tp('frise.thread_closed_no_answer', { date: whenText(item.thread_closed_at || '') }) }));
  }
  const by = settledBy(item);
  const auto = item.auto;
  const at = item.answered_at || (auto && auto.sent_at) || item.withdrawn_at || item.expired_at || item.created_at;
  const who = by === 'you' ? tp('frise.by_you', { name: item.answered_by_name || '' })
    : by === 'other' ? tp('frise.answered') : tp(`frise.by_${by}`);
  return h('p', { class: `pt-fr-state by-${by}` }, h('b', { text: who }), ` · ${whenText(at)}`);
}

function threadLine(item: HistoryItem) {
  const note = threadNote(item);
  return note ? h('p', { class: 'pt-fr-thread-closed', text: tp(note.key, { date: whenText(item.thread_closed_at || '') }) }) : null;
}

function noChoiceBanner(item: HistoryItem) {
  if (item.waiting) return null;
  if (chosenOptions(item).length || item.answer_text || (item.auto && item.auto.option != null)) return null;
  const by = settledBy(item);
  if (by !== 'withdrawn' && by !== 'closed' && by !== 'closed_by_you' && by !== 'expired') return null;
  const key = by === 'withdrawn' ? 'frise.no_choice_withdrawn'
    : by === 'expired' ? 'frise.no_choice_expired' : 'frise.no_choice_closed';
  return h('p', { class: `pt-fr-no-choice by-${by}`, text: tp(key) });
}

function choices(item: HistoryItem) {
  const options = Array.isArray(item.options) ? (item.options as string[]) : [];
  if (!options.length) return null;
  const chosen = new Set(chosenOptions(item));
  return h('div', { class: 'pt-copts' }, options.map((option, i) => {
    const d = splitOption(option);
    const picked = chosen.has(i);
    return h('div', { class: 'pt-copt' + (picked ? ` chosen by-${settledBy(item)}` : '') },
      h('span', { class: 'pt-k', text: picked ? '✓' : String.fromCharCode(65 + i) }),
      h('span', { class: 'pt-copt-t' }, h('span', { class: 'pt-copt-l' }, refNodes(d.title, true)),
        d.detail ? h('span', { class: 'pt-copt-d' }, refNodes(d.detail, true)) : null),
      picked ? h('span', { class: 'pt-fr-picked', text: tp('frise.picked') }) : null);
  }));
}

function written(item: HistoryItem) {
  const words = item.answer_text || (item.options ? '' : answerWords(item));
  const correction = item.auto && item.auto.correction;
  if (!words && !correction) return null;
  return h('div', { class: 'pt-fr-reply' },
    words ? h('blockquote', { class: `pt-fr-words by-${settledBy(item)}` }, renderText(words)) : null,
    correction ? h('p', { class: 'pt-fr-corrected' }, h('b', { text: tp('frise.corrected') }), ' ', correction) : null);
}

function entryFacts(entry: HistoryEntry): [string, string][] {
  const facts: [string, string][] = [];
  const kindLabel = tp(`frise.hist_kind_${entry.kind}`);
  if (entry.kind === 'deck') {
    facts.push([tp('frise.hist_label_kind'), entry.deck_round != null
      ? `${kindLabel} · ${tp('frise.hist_deck_round', { n: entry.deck_round })}` : kindLabel]);
    if ((entry.deck_blocks_total || 0) > 0) {
      facts.push([tp('frise.hist_label_note'), tp('frise.hist_deck_blocks', {
        decided: entry.deck_blocks_decided || 0, total: entry.deck_blocks_total || 0,
      })]);
    }
  } else if (entry.kind === 'gateway_proposal') {
    const actionKey = `frise.hist_gw_action_${entry.sub_state || 'create'}`;
    const actionText = [tp(actionKey), entry.duration_h ? tp('frise.hist_gw_duration', { h: entry.duration_h }) : '']
      .filter(Boolean).join(' · ');
    facts.push([tp('frise.hist_label_kind'), `${kindLabel} · ${actionText}`]);
    if (entry.actor_handle) facts.push([tp('frise.hist_label_actor'), entry.actor_handle]);
    if (entry.detail) facts.push([tp('frise.hist_label_permissions'), permissionLabel(normalizePermissions(entry.detail))]);
  } else if (entry.kind === 'enrollment') {
    facts.push([tp('frise.hist_label_kind'), entry.sub_state === 'application'
      ? tp('frise.hist_enroll_app') : tp('frise.hist_enroll_machine')]);
    if (entry.machine_name) facts.push([tp('frise.hist_label_machine'), entry.machine_name]);
    if (entry.user_code || entry.requested_ip) {
      facts.push([tp('frise.hist_label_note'), [
        entry.user_code ? tp('frise.hist_enroll_code', { code: entry.user_code }) : '',
        entry.requested_ip || '',
      ].filter(Boolean).join(' · ')]);
    }
    if (entry.detail) facts.push([tp('frise.hist_label_reason'), entry.detail]);
  } else {
    facts.push([tp('frise.hist_label_kind'), kindLabel]);
    if (entry.tool) facts.push([tp('frise.hist_label_tool'), entry.tool]);
    if (entry.machine_name) facts.push([tp('frise.hist_label_machine'), entry.machine_name]);
    if (entry.kind === 'permission' && (entry.actor_session_role || entry.actor_session_code)) {
      facts.push([tp('frise.hist_label_session'), [entry.actor_session_role, entry.actor_session_code].filter(Boolean).join(' · ')]);
    }
    if (entry.kind === 'join_request' || entry.kind === 'agent_invite' || entry.kind === 'project_alert'
      || entry.kind === 'subscription_request' || entry.kind === 'secret_approval' || entry.kind === 'session_end'
      || entry.kind === 'structure_request') {
      const actor = entry.kind === 'join_request' ? entryActor(entry) : entry.actor_handle;
      if (actor) facts.push([tp('frise.hist_label_actor'), actor]);
    }
    if (entry.kind === 'agent_invite' && entry.detail) facts.push([tp('frise.hist_label_team'), entry.detail]);
    if (entry.kind === 'agent_invite' && entry.outcome === 'approved') {
      facts.push([tp('frise.hist_label_permissions'), tp(entry.sub_state === 'approved_team' ? 'frise.hist_invite_team' : 'frise.hist_invite_thread')]);
    }
    if (entry.kind === 'join_request' && entry.detail) facts.push([tp('frise.hist_label_note'), entry.detail]);
    if (entry.kind === 'project_alert' && entry.base_version != null && entry.new_version != null) {
      facts.push([tp('frise.hist_label_note'), tp('frise.hist_alert_versions', { base: entry.base_version, next: entry.new_version })]);
    }
  }
  if (entry.decided_by) facts.push([tp('frise.hist_label_decided_by'), entry.decided_by]);
  return facts;
}

function entryTarget(entry: HistoryEntry): { label: string, path: string } | null {
  if (entry.kind === 'deck' && entry.thread_id) {
    return { label: tp(isReading(entry.sub_state) ? 'msg.open_doc' : 'msg.open_deck'), path: `/threads/${entry.thread_id}/doc/t${entry.id}` };
  }
  if ((entry.kind === 'join_request' || entry.kind === 'agent_invite' || entry.kind === 'gateway_proposal'
    || entry.kind === 'secret_approval') && entry.thread_id) {
    return { label: t('pt.open_thread'), path: `/threads/${entry.thread_id}` };
  }
  if (entry.kind === 'subscription_request') return { label: tp('sys.see_subscriptions'), path: '/subscriptions' };
  if (entry.kind === 'structure_request') return { label: tp('structures.req_see'), path: '/structures' };
  if (entry.kind === 'enrollment') return { label: tp('frise.open_enrollments'), path: '/enrollments' };
  if (entry.kind === 'permission' || entry.kind === 'launch_consent') return { label: tp('frise.open_machines'), path: '/machines' };
  if (entry.kind === 'project_alert' && entry.repository_id) return { label: t('pt.project_alert_open'), path: `/projects/${entry.repository_id}` };
  return null;
}

function entryTopTarget(entry: HistoryEntry): { label: string, path: string } | null {
  if (entry.thread_id && (entry.kind === 'deck' || entry.kind === 'join_request'
    || entry.kind === 'agent_invite' || entry.kind === 'gateway_proposal' || entry.kind === 'subscription_request'
    || entry.kind === 'secret_approval')) {
    return { label: t('pt.open_thread'), path: `/threads/${entry.thread_id}` };
  }
  return entryTarget(entry);
}

function deckMetaLine(entry: HistoryEntry) {
  const parts = [
    tp('frise.hist_kind_deck'),
    entry.deck_round != null ? tp('frise.hist_deck_round', { n: entry.deck_round }) : '',
    (entry.deck_blocks_total || 0) > 0 ? tp('frise.hist_deck_blocks', {
      decided: entry.deck_blocks_decided || 0, total: entry.deck_blocks_total || 0,
    }) : '',
    entry.decided_by ? `${tp('frise.hist_label_decided_by')} ${entry.decided_by}` : '',
  ].filter(Boolean);
  return h('p', { class: 'pt-fr-deck-meta', text: parts.join(' · ') });
}

function pastEntryCard(entry: HistoryEntry) {
  const by = entrySettledBy(entry);
  const isYou = by === 'you';
  const title = entryTitle(entry, tp);
  const [primary, secondary] = entryHeader(entry, tp);
  const threadLink = (entry.kind === 'deck' || entry.kind === 'join_request'
    || entry.kind === 'agent_invite' || entry.kind === 'gateway_proposal') && entry.thread_id;
  const primaryNode = threadLink
    ? h('button', { class: 'pt-cfil', type: 'button', text: primary, onclick: () => navigate(`/threads/${entry.thread_id}`) })
    : (entry.kind === 'project_alert' && entry.repository_id
      ? h('button', { class: 'pt-cfil', type: 'button', text: primary, onclick: () => navigate(`/projects/${entry.repository_id}`) })
      : h('span', { class: 'pt-cfil', text: primary }));
  const target = entryTarget(entry);
  const isRichDeck = entry.kind === 'deck' && !!entry.thread_id && !!entry.id && !!target;
  const facts = isRichDeck ? [] : entryFacts(entry);
  const richPanels = isRichDeck ? h('div', { class: 'p2-dk-panels-rich' }) : null;
  if (isRichDeck && richPanels && target) {
    loadDeckDetail((entry.thread_id as number), (entry.id as number)).then((doc) => {
      const all = ((doc.blocks || [] as unknown) as import('../decks/decks-blocks-pure.ts').DeckBlock[]);
      const blocks = shownBlocks(all, doc.version_view, null);
      richPanels.replaceChildren(...richPanelCards(blocks, (entry.thread_id as number), target.path));
      if (richPanels.childElementCount) window.dispatchEvent?.(new Event('pt-boards-read'));
    });
  }
  const topTarget = entryTopTarget(entry);
  const stateMod = isYou ? ' by-you' : (by === 'withdrawn' || by === 'closed' ? ` by-${by}` : '');
  return h('article', { class: `pt-card pt-fr-past pt-fr-past-entry${stateMod}`, 'aria-label': tp('frise.hist_past_entry_aria') },
    h('div', { class: 'pt-cwho' },
      h('b', { class: 'pt-cname', text: secondary }),
      primaryNode,
      entry.created_at ? h('span', { class: 'pt-cage', text: whenText(entry.created_at) }) : null),
    topTarget ? h('div', { class: 'pt-actions' },
      h('button', { class: 'pt-g pt-fr-open', type: 'button', text: topTarget.label,
        onclick: () => navigate(topTarget.path) })) : null,
    h('p', { class: `pt-fr-state by-${by}` },
      isYou ? h('span', { class: 'pt-fr-entry-check', 'aria-hidden': 'true', text: '✓' }) : null,
      h('b', { text: entryOutcomeText(entry, tp) }),
      ` · ${whenText(entry.decided_at || entry.created_at)}`),
    h('h2', { class: 'pt-ctitle' + (title.length > 140 ? ' pt-fr-long' : ''), text: title }),
    h('div', { class: 'pt-cbody pt-qtext deplie' },
      isRichDeck ? deckMetaLine(entry) : null,
      (entry.summary || entry.kind === 'subscription_request') && entryText(entry) ? h('div', { class: 'pt-fr-entry-summary' }, renderText(entryText(entry))) : null,
      richPanels,
      facts.length ? h('dl', { class: 'pt-fr-facts' + (isYou ? ' by-you' : '') }, facts.map(([label, val]) =>
        h('div', { class: 'pt-fr-fact' }, h('dt', { text: label }), h('dd', { text: val })))) : null),
    isRichDeck && target ? h('button', { class: 'btn primary pt-fr-open-doc', type: 'button', text: target.label,
      onclick: () => navigate(target.path) }) : null);
}

export function pastCard(item: HistoryItem | HistoryEntry) {
  if ('kind' in item && item.kind) return pastEntryCard(item);
  const q = (item as HistoryItem);
  const by = settledBy(q);
  const stateMod = by === 'withdrawn' || by === 'closed' || by === 'closed_by_you' || by === 'expired' ? ` by-${by}` : '';
  const { title, body } = splitQuestion(q.content);
  return h('article', { class: `pt-card pt-fr-past${stateMod}`, 'aria-label': tp('frise.past_aria') },
    h('div', { class: 'pt-cwho' },
      h('b', { class: 'pt-cname', text: q.author_session_role || q.author_repo || q.author_handle }),
      h('button', { class: 'pt-cfil', type: 'button', text: `· ${q.thread_subject || `#${q.thread_id}`}`,
        onclick: () => navigate(`/threads/${q.thread_id}`) }),
      q.created_at ? h('span', { class: 'pt-cage', text: whenText(q.created_at) }) : null),
    h('div', { class: 'pt-actions' },
      h('button', { class: 'pt-g pt-fr-open', type: 'button', text: t('pt.open_thread'),
        onclick: () => navigate(`/threads/${q.thread_id}#m${q.request_id}`) })),
    settledLine(q),
    threadLine(q),
    title ? h('h2', { class: 'pt-ctitle' + (title.length > 140 ? ' pt-fr-long' : '') }, refNodes(title)) : null,
    body ? h('div', { class: 'pt-cbody pt-qtext deplie' }, renderText(body)) : null,
    eachAnswerStateEl(q.answer_state, {
      variant: 'past',
      optionTexts: q.options,
      formatTime: whenText,
      renderOptionText: (label) => refNodes(label, true),
    }),
    noChoiceBanner(q),
    choices(q),
    written(q));
}
