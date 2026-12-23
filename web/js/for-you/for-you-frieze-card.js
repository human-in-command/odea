// @ts-check
/*
 * Odea v2 — the user's interface, for-you-frieze-card.js:
 * what the frieze changes on the card of the pile: a title when the question has none, since
 * when it waits, the confidence beside each option, "Send" and "close" that wait to be asked.
 */
import { $, clear, h } from '../core/core.js';
import { refNodes, renderText } from '../messages/messages.js';
import { tp, currentAppLanguage } from '../i18n/i18n-pure.js';
import { optionConfidenceText } from '../messages/card-signals-pure.js';
import { ptState } from './for-you-shared.js';
import { splitQuestion } from './for-you-frieze-pure.js';
import { whenText } from './for-you-past-card.js';
/** @typedef {import('./for-you-frieze-pure.js').Row} Row */

/** A sentence this long is set smaller. */
const LONG_TITLE = 140;

/** @param {string} title */
export function titleNode(title) {
  return h('h2', { class: 'pt-ctitle' + (title.length > LONG_TITLE ? ' pt-fr-long' : '') }, refNodes(title));
}

/**
 * A question without a short title: its first sentence in large, the rest as running text,
 * never the same sentence twice.
 * @param {HTMLElement} card
 */
function headline(card) {
  const q = ptState.data && ptState.data.questions.find((x) => x.request_id === Number(card.dataset.rid));
  const body = $('.pt-cbody', card);
  if (!q || !body || $('.pt-ctitle', card)) return;
  const { title, body: rest } = splitQuestion(q.content);
  if (!title) return;
  body.before(titleNode(title));
  // the same box keeps its fold button
  if (rest) { clear(body).append(...h('div', null, renderText(rest)).childNodes); return; }
  body.remove();
  const read = $('.pt-read', card);
  if (read) read.remove();
}

/**
 * The agent's confidence beside each option of the card.
 * @param {HTMLElement} card
 */
function showConfidences(card) {
  const q = ptState.data && ptState.data.questions.find((x) => x.request_id === Number(card.dataset.rid));
  if (!q || $('.pt-fr-conf', card)) return;
  const buttons = /** @type {HTMLElement[]} */ ([...card.querySelectorAll('.pt-copt')]);
  buttons.forEach((button, i) => {
    const text = optionConfidenceText(q.confidences, i, currentAppLanguage());
    if (!text) return;
    const bar = h('i', { style: `--sure:${Number(q.confidences && q.confidences[i]) || 0}%` });
    button.appendChild(h('span', { class: 'pt-fr-conf', title: tp('card.confidence_tip') }, text, bar));
  });
}

/** Nothing to send: the pill is off. @param {HTMLElement} card */
function syncSend(card) {
  const send = /** @type {HTMLButtonElement | null} */ ($('.pt-reply .btn.primary', card));
  const field = /** @type {HTMLTextAreaElement | null} */ ($('.pt-text', card));
  const travelling = ptState.inFlight.has(Number(card.dataset.rid));
  if (send) send.disabled = travelling || (!$('.pt-opt input:checked', card) && !(field && field.value.trim()));
}

/**
 * On the frieze the card asks less at once: "Send" waits for something to send, and the note
 * of a closing shows at the first click on "close the question", which closes at the second.
 * @param {HTMLElement} card
 */
function armCard(card) {
  syncSend(card);
  if (card.dataset.armed) return;
  card.dataset.armed = '1';
  for (const type of ['input', 'change']) card.addEventListener(type, () => syncSend(card));
  card.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    const close = /** @type {Element} */ (ev.target).closest('.pt-close');
    if (!close || card.classList.contains('pt-fr-closing') || !card.closest('.pt-frise')) return;
    ev.stopPropagation();
    card.classList.add('pt-fr-closing');
    const note = $('.pt-close-note', card);
    if (note) note.focus();
  }, true);
}

/**
 * Dresses the card of the pile for the frieze: since when it waits and who, the confidence of
 * each option, a quieter way to answer.
 * @param {Row[]} rows
 */
export function dressCard(rows) {
  const zone = $('#view-pourtoi .pt-stack');
  const card = zone && $('.pt-card.above', zone);
  if (!card) return;
  const row = rows.find((r) => r.rid === Number(card.dataset.rid));
  const old = $('.pt-fr-state', card);
  if (old) old.remove();
  headline(card);
  showConfidences(card);
  armCard(card);
  if (!row) return;
  const line = h('p', { class: 'pt-fr-state' },
    h('b', { text: tp(row.kind === 'later' ? 'frise.set_later' : 'frise.waiting') }),
    ` · ${tp('frise.since', { date: whenText(row.at) })} · ${tp('frise.expects_you', { name: row.author })}`);
  const who = $('.pt-qaddr', card) || $('.pt-cwho', card);
  if (who) who.after(line);
}

