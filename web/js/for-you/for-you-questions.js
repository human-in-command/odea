/*
 * Odea v2 — the user's interface, for-you-questions.js:
 * question form (`ptQuestion`, `ptSend`) and the `PROGRESS_CHECK` message.
 *
 * Imports `for-you-shared.js`; never imports `for-you.js` or sibling `for-you-*.js` modules.
 */

import { $, $$, sessionAddress, api, clear, errorBox, h, navigate } from '../core/core.js';
import { lengthWarning } from '../composer/composer.js';
import { PROGRESS_CHECK } from '../composer/shortcuts-pure.js';
import { refNodes, renderText } from '../messages/messages.js';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { REREAD_MS, failureKey, sendChecked, sendLabel } from './for-you-send-pure.js';
import { optionConfidenceText, stakesKey } from '../messages/card-signals-pure.js';
import { RESTARTS, questionAuthor as questionCardAuthor } from './for-you-pure.js';
import { t } from '../i18n/i18n.js';
import { stickAfterThreadResponse, pendingQuestionBelow } from '../threads/question-bubble-pure.js';
import {
  ptState, ptReadDraft, ptEraseDraft, ptSave, ptKey, ptRemaining, updateForYouBadge,
  ageQuestion, authorHeader, authorSmall, doQuestionAuthor, questionAuthor,
} from './for-you-shared.js';

/** @typedef {import('./for-you-sections-pure.js').Question} Question */
/** @typedef {import('./for-you-shared.js').QuestionSettings} QuestionSettings */
/**
 * The conversation stream of the thread screen, with the two scroll marks it owns.
 * @typedef {HTMLElement & {__stuck?: boolean, __questionRepliedAt?: number}} ThreadStream
 */

export { PROGRESS_CHECK };

/**
 * The server refuses with 409 `already_resolved` a question answered or withdrawn since it was drawn (#709).
 * @param {{status?: number, body?: {error?: unknown} | null} | null | undefined} e
 */
function isAlreadyResolved(e) {
  return Boolean(e && e.status === 409 && e.body && e.body.error === 'already_resolved');
}

/**
 * Dismisses a settled question card for good and moves to the next one.
 * @param {HTMLElement} qEl
 */
function dismissResolved(qEl) {
  const rid = Number(qEl.dataset.rid);
  ptState.callbacks.ptWithdrawnHere(rid);
  ptEraseDraft(rid);
  updateForYouBadge(ptRemaining());
  qEl.replaceWith(h('div', { class: 'pt-gone', text: tp('pt.resolved_q') }));
}

/**
 * A question settled elsewhere stays readable under a veil, without answer
 * controls, saying so and offering one click to dismiss it or to open its
 * thread on the question (#709).
 * @param {HTMLElement | null} qEl
 */
function veilResolved(qEl) {
  if (!qEl || qEl.classList.contains('pt-resolved')) return;
  qEl.classList.add('pt-resolved');
  for (const sel of ['.pt-qopts', '.pt-reply', '.pt-close-note', '.pt-qhead .pt-relance',
    '.pt-qhead .pt-close', '.pt-qstat']) {
    const el = $(sel, qEl);
    if (el) el.remove();
  }
  const rid = Number(qEl.dataset.rid);
  const tid = qEl.dataset.tid;
  qEl.appendChild(h('div', { class: 'pt-resolved-bar' },
    h('span', { class: 'pt-resolved-t', role: 'status', text: tp('pt.resolved_q') }),
    tid ? h('button', { class: 'btn small', type: 'button', text: tp('pt.see_thread'),
      onclick: () => navigate(`/threads/${tid}#m${rid}`) }) : null,
    h('button', { class: 'btn small primary', type: 'button', text: tp('pt.dismiss_q'),
      onclick: () => dismissResolved(qEl) })));
}

/**
 * @param {HTMLElement} qEl
 */
function paintFailure(qEl) {
  const failed = ptState.failed.get(Number(qEl.dataset.rid));
  if (!failed) return qEl;
  const stat = clear($('.pt-qstat', qEl));
  stat.appendChild(h('div', { class: 'error-line', text: tp(failureKey(failed.kind)) }));
  if (failed.error) stat.appendChild(errorBox(/** @type {Parameters<typeof errorBox>[0]} */ (failed.error)));
  const send = $('.pt-reply .btn.primary', qEl);
  if (send && !failed.fixed) send.textContent = tp(sendLabel(failed).key);
  return qEl;
}

/**
 * @param {HTMLElement} qEl
 */
function settle(qEl) {
  ptState.failed.delete(Number(qEl.dataset.rid));
  if (qEl.classList.contains('pt-q-thread')) veilResolved(qEl);
  else dismissResolved(qEl);
}

/**
 * Sends the answer of ONE question (one button per question). Returns 'ok', 'vide' (nothing
 * checked or written) or 'echec' (the error is shown in the question).
 * @param {HTMLElement} qEl
 * @param {string | null} [fixed]
 */
async function ptSend(qEl, fixed = null) {
  const rid = Number(qEl.dataset.rid);
  if (ptState.done.has(rid) || ptState.inFlight.has(rid)) return 'vide';
  // `fixe` = the text of a follow-up button, without the checked boxes.
  const opts = fixed ? [] : $$('.pt-opt input', qEl).map((b, i) => (b.checked ? i : -1)).filter((i) => i >= 0);
  const text = fixed || $('.pt-text', qEl).value.trim();
  if (!opts.length && !text) return 'vide';
  ptState.inFlight.add(rid);
  ptState.sends.add(`answer-${rid}`);
  qEl.classList.add('envoi');
  /** @type {{request_id: number, options?: number[], body?: string}} */
  const body = { request_id: rid };
  if (opts.length) body.options = opts;
  if (text) body.body = text;
  const outcome = await sendChecked({
    failed: ptState.failed.has(rid),
    post: () => api('POST', '/api/v3/ui/answer', body),
    read: () => api('GET', `/api/v3/ui/requests/${rid}`, undefined, { delayMs: REREAD_MS }),
  });
  ptState.inFlight.delete(rid);
  ptState.sends.delete(`answer-${rid}`);
  if (outcome.state !== 'sent') {
    qEl.classList.remove('envoi');
    if (outcome.state === 'settled') settle(qEl);
    else if (outcome.state === 'failed') {
      ptState.failed.set(rid, { kind: outcome.kind, error: outcome.error, fixed: !!fixed });
      paintFailure(qEl);
      window.dispatchEvent?.(new Event('pt-card-grew')); // the refusal takes room in the card
    }
    return 'echec';
  }
  ptState.failed.delete(rid);
  const card = qEl.closest('.pt-card');
  if (card) card.classList.add('sent');
  // Direct answer in the thread (`.pt-q-fil`): immediately remove `.attend` from this card
  // and freeze scrolling if at least one unanswered question remains lower (or if the user
  // was reading higher up), so that neither `ResizeObserver` nor the answer message in
  // `followThread` scroll all the way down.
  const cardMsg = qEl.closest('.msg');
  const stream = /** @type {ThreadStream | null} */ (qEl.closest('.thread-stream'));
  if (cardMsg) cardMsg.classList.remove('attend');
  if (stream && cardMsg) {
    const repTop = cardMsg.getBoundingClientRect().top;
    const topsOthers = $$('.msg.attend', stream).map((el) => el.getBoundingClientRect().top);
    stream.__stuck = stickAfterThreadResponse({
      wasStuck: stream.__stuck !== false,
      questionBelow: pendingQuestionBelow(repTop, topsOthers),
    });
    if (!stream.__stuck) stream.__questionRepliedAt = Date.now();
  }
  ptState.callbacks.ptWithdrawnHere(rid);
  ptEraseDraft(rid);
  qEl.replaceWith(h('div', { class: 'pt-gone', text: tp('pt.reply_sent') }));
  updateForYouBadge(ptRemaining());
  return 'ok';
}

/**
 * The agent's confidence in option `i` of a question, next to its label; null without a figure.
 * @param {{ confidences?: number[]|null }} q
 * @param {number} i
 */
function ptConfidence(q, i) {
  const text = optionConfidenceText(q.confidences, i, currentAppLanguage());
  return text ? h('span', { class: 'pt-conf', title: tp('card.confidence_tip'), text }) : null;
}

/**
 * The stakes a question declares, as one line; null when it declares none.
 * @param {{ stakes?: string|null }} q
 */
function ptStakes(q) {
  const key = stakesKey(q.stakes);
  return key ? h('div', { class: 'pt-stakes' }, tp('card.stakes_label'), ' ', tp(key)) : null;
}

/**
 * A question: the question highlighted, who asks it and since when, the options as large
 * buttons (multiple choice, the recommended one put forward), free text, "Send" for it
 * alone. Draft restored, saved while typing, erased on success. `reglages` (the "For You"
 * card): `placeholder` and `rows` of the free text.
 * @param {Question} q
 * @param {QuestionSettings} [settings]
 * @returns {HTMLElement}
 */
export function ptQuestion(q, settings = {}) {
  const rid = q.request_id;
  const draft = ptReadDraft(rid) || { o: [], t: '' };
  const qstat = h('div', { class: 'pt-qstat', role: 'alert' });
  const body = h('div', { class: 'pt-qopts' });

  if (q.options && q.options.length) {
    /** @type {string[]} */
    const labels = q.options;
    const valides = (draft.o || []).filter((i) => i >= 0 && i < labels.length);
    labels.forEach((label, i) => {
      const input = h('input', { type: 'checkbox' });
      input.checked = valides.includes(i);
      input.addEventListener('change', () => ptSave(rid, block));
      body.appendChild(h('label', { class: 'pt-opt' + (q.recommended === i ? ' reco' : ''),
        title: q.recommended === i ? tp('pt.agent_reco_tip') : null },
        input,
        h('span', { class: 'pt-letter', text: String.fromCharCode(65 + i) }),
        h('span', { class: 'pt-opt-t' }, refNodes(label, true)),
        ptConfidence(q, i),
        q.recommended === i ? h('span', { class: 'pt-reco', text: t('pt.recommended') }) : null));
    });
  }

  // No more maxlength (it cut a paste without warning, and bounded at 8,000 a text the
  // server refused at 4,000): the same warning as the composer follows typing, at the same
  // cap as the server (message-length-pure.js, `apiv3.MessageMaxLen`).
  const text = h('textarea', { class: 'pt-text', rows: settings.rows || (q.options && q.options.length ? '1' : '3'),
    placeholder: settings.placeholder || (q.options && q.options.length ? t('pt.opt_placeholder')
      : t('pt.free_placeholder')) });
  text.value = draft.t || '';
  text.addEventListener('input', () => ptKey(rid, block));
  text.addEventListener('change', () => ptSave(rid, block));
  const textWarning = lengthWarning(text);

  const send = h('button', { class: 'btn primary', type: 'button', text: t('pt.send') });
  send.addEventListener('click', async () => {
    send.disabled = true;
    const r = await ptSend(block);
    send.disabled = false;
    // Answered from the Threads screen: the thread follows through the action signal, and
    // the answer appears there.
    if (r === 'vide') clear(qstat).appendChild(h('div', { class: 'faint',
      text: tp('pt.pick_or_write') }));
  });

  // Manual closing: one discreet click, no confirmation — a frequent gesture. The optional
  // note, visible under the card, goes along with the close when filled: its author sees
  // it as the withdrawal reason.
  const closeNote = h('input', { type: 'text', class: 'pt-close-note', autocomplete: 'off',
    placeholder: tp('pt.close_note_ph'), 'aria-label': tp('pt.close_note_ph'),
    maxlength: '200' });

  async function close() {
    const comment = closeNote.value.trim();
    const button = block.querySelector('.pt-close');
    if (button) button.disabled = true;
    try {
      await api('POST', `/api/v3/ui/question/${encodeURIComponent(rid)}/close`,
        comment ? { comment } : null);
    } catch (e) {
      if (isAlreadyResolved(e)) {
        // Already settled elsewhere: the close dismisses the card and moves
        // to the next one instead of failing (#709).
        ptState.callbacks.ptWithdrawnHere(rid);
        ptEraseDraft(rid);
        updateForYouBadge(ptRemaining());
        block.replaceWith(h('div', { class: 'pt-gone', text: tp('pt.resolved_q') }));
        return;
      }
      if (button) button.disabled = false;
      if (e.status !== 401) clear(qstat).appendChild(errorBox(e));
      return;
    }
    ptState.callbacks.ptWithdrawnHere(rid);
    ptEraseDraft(rid);
    updateForYouBadge(ptRemaining());
    block.replaceWith(h('div', { class: 'pt-gone', text: tp('pt.closed_q') }));
    // the next refresh confirms (the author is warned server side)
  }

  // `inThread`: the controls alone, placed under the card of the question in the thread:
  // author and text are already there, only once.
  const thread = !!settings.inThread;
  const block = h('div', { class: 'pt-q' + (q.late ? ' late' : '') + (thread ? ' pt-q-thread' : ''), dataset: { rid: String(rid) } },
    // The author as a header, before the question.
    thread ? null : authorHeader(doQuestionAuthor(q), questionCardAuthor(q),
      q.author_handle ? sessionAddress(questionAuthor(q)) : ''),
    // THE QUESTION ITSELF, highlighted (UX feedback).
    !thread && q.content ? h('div', { class: 'pt-qtext' }, renderText(q.content)) : null,
    h('div', { class: 'pt-qhead' },
      h('span', { class: 'pt-qmeta', text: ageQuestion(q) }),
      q.project_name ? h('span', { class: 'pt-qmeta pt-qproject', text: tp('aa.project_of', { name: q.project_name }) }) : null,
      q.late ? h('span', { class: 'tag pt-late', text: tp('pt.late_tag') }) : null,
      h('span', { class: 'pt-fill' }),
      // Fixed-text follow-ups, the question closes as after "Send".
      RESTARTS.map((r, ri) => h('button', { class: 'chip ghost pt-relance', type: 'button',
        text: ri === 0 ? t('pt.relance_concise') : ri === 1 ? t('pt.relance_context') : r.label,
        title: r.text, onclick: async (/** @type {Event} */ ev) => {
          const b = /** @type {HTMLButtonElement} */ (ev.currentTarget); // a button listener
          b.disabled = true;
          await ptSend(block, r.text);
          b.disabled = false;
        } })),
      h('button', { class: 'pt-close', type: 'button', text: t('pt.close_q'),
        title: tp('pt.close_q_tip'),
        onclick: close })),
    thread ? null : authorSmall(questionCardAuthor(q)),
    body,
    ptStakes(q),
    // Text and send on one line: several questions read at a glance.
    // The length warning follows, hidden while the text is under the cap.
    h('div', { class: 'pt-reply' }, text, send),
    textWarning,
    // The optional closing note, visible: no extra click when it stays empty.
    thread ? null : closeNote,
    qstat);
  if (q.thread_id != null) block.dataset.tid = String(q.thread_id);
  return paintFailure(block);
}
