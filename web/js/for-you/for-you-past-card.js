// @ts-check

import { h, navigate } from '../core/core.ts';
import { refNodes, renderText } from '../messages/messages.js';
import { tp, currentAppLanguage } from '../i18n/i18n-pure.js';
import { formatDateTime, formatHourMinute } from '../core/formats-pure.ts';
import { normalizePermissions, permissionLabel } from '../threads/gateway-pure.js';
import { isReading } from '../documents/all-documents-basics-pure.ts';
import { shownBlocks } from '../decks/decks-version-pure.ts';
import { loadDeckDetail, richPanelCards } from './for-you-deck.js';
import { splitOption } from './for-you-pure.js';
import {
  answerWords, chosenOptions, entryActor, entryHeader, entryOutcomeText, entrySettledBy, entryText, entryTitle,
  isToday, settledBy, settledByThread, splitQuestion, threadNote,
} from './for-you-frieze-pure.js';
import { t } from '../i18n/i18n.js';

/** @typedef {import('./for-you-frieze-pure.js').HistoryItem} HistoryItem */
/** @typedef {import('./for-you-frieze-pure.js').HistoryEntry} HistoryEntry */

/** @param {string} iso */
export function whenText(iso) {
  const at = new Date(iso);
  const format = isToday(iso, new Date()) ? formatHourMinute : formatDateTime;
  return format(at, currentAppLanguage());
}

/** @param {HistoryItem} item */
function settledLine(item) {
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
  const at = item.answered_at || (auto && auto.sent_at) || item.withdrawn_at || item.created_at;
  const who = by === 'you' ? tp('frise.by_you', { name: item.answered_by_name || '' })
    : by === 'other' ? tp('frise.answered') : tp(`frise.by_${by}`);
  return h('p', { class: `pt-fr-state by-${by}` }, h('b', { text: who }), ` · ${whenText(at)}`);
}

/** @param {HistoryItem} item */
function threadLine(item) {
  const note = threadNote(item);
  return note ? h('p', { class: 'pt-fr-thread-closed', text: tp(note.key, { date: whenText(item.thread_closed_at || '') }) }) : null;
}

/** @param {HistoryItem} item */
function noChoiceBanner(item) {
  if (item.waiting) return null;
  if (chosenOptions(item).length || item.answer_text || (item.auto && item.auto.option != null)) return null;
  const by = settledBy(item);
  if (by !== 'withdrawn' && by !== 'closed' && by !== 'closed_by_you') return null;
  const key = by === 'withdrawn' ? 'frise.no_choice_withdrawn' : 'frise.no_choice_closed';
  return h('p', { class: `pt-fr-no-choice by-${by}`, text: tp(key) });
}

/** @param {HistoryItem} item */
function choices(item) {
  const options = Array.isArray(item.options) ? /** @type {string[]} */ (item.options) : [];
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

/**
 * @param {HistoryItem} item
 */
function written(item) {
  const words = item.answer_text || (item.options ? '' : answerWords(item));
  const correction = item.auto && item.auto.correction;
  if (!words && !correction) return null;
  return h('div', { class: 'pt-fr-reply' },
    words ? h('blockquote', { class: `pt-fr-words by-${settledBy(item)}` }, renderText(words)) : null,
    correction ? h('p', { class: 'pt-fr-corrected' }, h('b', { text: tp('frise.corrected') }), ' ', correction) : null);
}

/** @param {HistoryEntry} entry @returns {[string, string][]} */
function entryFacts(entry) {
  /** @type {[string, string][]} */
  const facts = [];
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
    if (entry.kind === 'join_request' || entry.kind === 'agent_invite' || entry.kind === 'project_alert') {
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

/** @param {HistoryEntry} entry @returns {{ label: string, path: string } | null} */
function entryTarget(entry) {
  if (entry.kind === 'deck' && entry.thread_id) {
    return { label: tp(isReading(entry.sub_state) ? 'msg.open_doc' : 'msg.open_deck'), path: `/threads/${entry.thread_id}/doc/t${entry.id}` };
  }
  if ((entry.kind === 'join_request' || entry.kind === 'agent_invite' || entry.kind === 'gateway_proposal') && entry.thread_id) {
    return { label: t('pt.open_thread'), path: `/threads/${entry.thread_id}` };
  }
  if (entry.kind === 'enrollment') return { label: tp('frise.open_enrollments'), path: '/enrollments' };
  if (entry.kind === 'permission' || entry.kind === 'launch_consent') return { label: tp('frise.open_machines'), path: '/machines' };
  if (entry.kind === 'project_alert' && entry.repository_id) return { label: t('pt.project_alert_open'), path: `/projects/${entry.repository_id}` };
  return null;
}

/** @param {HistoryEntry} entry @returns {{ label: string, path: string } | null} */
function entryTopTarget(entry) {
  if (entry.thread_id && (entry.kind === 'deck' || entry.kind === 'join_request'
    || entry.kind === 'agent_invite' || entry.kind === 'gateway_proposal')) {
    return { label: t('pt.open_thread'), path: `/threads/${entry.thread_id}` };
  }
  return entryTarget(entry);
}

/** @param {HistoryEntry} entry */
function deckMetaLine(entry) {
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

/** @param {HistoryEntry} entry */
function pastEntryCard(entry) {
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
    loadDeckDetail(/** @type {number} */ (entry.thread_id), /** @type {number} */ (entry.id)).then((doc) => {
      const all = /** @type {import('../decks/decks-blocks-pure.ts').DeckBlock[]} */ (/** @type {unknown} */ (doc.blocks || []));
      const blocks = shownBlocks(all, doc.version_view, null);
      richPanels.replaceChildren(...richPanelCards(blocks, /** @type {number} */ (entry.thread_id), target.path));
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
      entry.summary && entryText(entry) ? h('div', { class: 'pt-fr-entry-summary' }, renderText(entry.summary)) : null,
      richPanels,
      facts.length ? h('dl', { class: 'pt-fr-facts' + (isYou ? ' by-you' : '') }, facts.map(([label, val]) =>
        h('div', { class: 'pt-fr-fact' }, h('dt', { text: label }), h('dd', { text: val })))) : null),
    isRichDeck && target ? h('button', { class: 'btn primary pt-fr-open-doc', type: 'button', text: target.label,
      onclick: () => navigate(target.path) }) : null);
}

/** @param {HistoryItem | HistoryEntry} item */
export function pastCard(item) {
  if ('kind' in item && item.kind) return pastEntryCard(item);
  const q = /** @type {HistoryItem} */ (item);
  const by = settledBy(q);
  const stateMod = by === 'withdrawn' || by === 'closed' || by === 'closed_by_you' ? ` by-${by}` : '';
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
    noChoiceBanner(q),
    choices(q),
    written(q));
}
