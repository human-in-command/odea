// @ts-check
/*
 * Odea v2 — the user's interface, for-you-past-card.js:
 * a question of the history that waits no more, read from the frieze: what was asked, who
 * settled it, when and with what.
 *
 * Native ES module, no build tool.
 */

import { h, navigate } from '../core/core.js';
import { refNodes, renderText } from '../messages/messages.js';
import { tp, currentAppLanguage } from '../i18n/i18n-pure.js';
import { formatDateTime, formatHourMinute } from '../core/formats-pure.js';
import { splitOption } from './for-you-pure.js';
import { answerWords, chosenOptions, isToday, settledBy, settledByThread, splitQuestion, threadNote } from './for-you-frieze-pure.js';
import { t } from '../i18n/i18n.js';

/** @typedef {import('./for-you-frieze-pure.js').HistoryItem} HistoryItem */

/** @param {string} iso */
export function whenText(iso) {
  const at = new Date(iso);
  const format = isToday(iso, new Date()) ? formatHourMinute : formatDateTime;
  return format(at, currentAppLanguage());
}

/** @param {HistoryItem} item */
function settledLine(item) {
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

/**
 * The options as the card showed them, the chosen ones in colour.
 * @param {HistoryItem} item
 */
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
 * Where the card had its field: the words written, and what was corrected after.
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

/**
 * The card of a settled question, in reading.
 * @param {HistoryItem} item
 */
export function pastCard(item) {
  const { title, body } = splitQuestion(item.content);
  return h('article', { class: 'pt-card pt-fr-past', 'aria-label': tp('frise.past_aria') },
    h('div', { class: 'pt-cwho' },
      h('b', { class: 'pt-cname', text: item.author_session_role || item.author_repo || item.author_handle }),
      h('button', { class: 'pt-cfil', type: 'button', text: `· ${item.thread_subject || `#${item.thread_id}`}`,
        onclick: () => navigate(`/threads/${item.thread_id}`) })),
    settledLine(item),
    threadLine(item),
    title ? h('h2', { class: 'pt-ctitle' + (title.length > 140 ? ' pt-fr-long' : '') }, refNodes(title)) : null,
    body ? h('div', { class: 'pt-cbody pt-qtext deplie' }, renderText(body)) : null,
    choices(item),
    written(item),
    h('button', { class: 'btn small pt-fr-open', type: 'button', text: t('pt.open_thread'),
      onclick: () => navigate(`/threads/${item.thread_id}#m${item.request_id}`) }));
}
