
import { $, $$, sessionAddress, api, clear, errorBox, h, navigate } from '../core/core.ts';
import { errorInfo, errorStatus } from '../core/core-pure.ts';
import { lengthWarning } from '../composer/composer.ts';
import { PROGRESS_CHECK } from '../composer/shortcuts-pure.ts';
import { refNodes, renderText } from '../messages/messages.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { getCurrentUser } from '../shell/state.ts';
import { REREAD_MS, failureKey, sendChecked, sendLabel } from './for-you-send-pure.ts';
import { optionConfidenceText, stakesKey } from '../messages/card-signals-pure.ts';
import { RESTARTS, questionAuthor as questionCardAuthor } from './for-you-pure.ts';
import { t } from '../i18n/i18n.ts';
import { stickAfterThreadResponse, pendingQuestionBelow } from '../threads/question-bubble-pure.ts';
import {
  ptState, ptReadDraft, ptEraseDraft, ptSave, ptKey,
  ageQuestion, authorHeader, authorSmall, doQuestionAuthor, questionAuthor, closeNoteOf,
} from './for-you-shared.ts';

export type Question = import('./for-you-sections-pure.ts').Question;
export type QuestionSettings = import('./for-you-shared.ts').QuestionSettings;
export type ThreadStream = HTMLElement & {__stuck?: boolean, __questionRepliedAt?: number};
type AnswerReply = import('../../../tests/front/types/api.generated.js').UiQuestionAnswerJSON;
type CloseReply = import('../../../tests/front/types/api.generated.js').UiQuestionCloseJSON;

export { PROGRESS_CHECK };

/** Server returns 409 already_resolved if answered or withdrawn since draw (#709). */
function isAlreadyResolved(e: unknown) {
  const { status, body } = errorInfo(e);
  return Boolean(status === 409 && body && body.error === 'already_resolved');
}

function dismissResolved(qEl: HTMLElement) {
  const rid = Number(qEl.dataset.rid);
  ptState.callbacks.ptWithdrawnHere(rid);
  ptEraseDraft(rid);
  const card = qEl.closest('.msg');
  if (card) card.classList.remove('attend');
  qEl.replaceWith(h('div', { class: 'pt-gone', text: tp('pt.resolved_q') }));
}

/** Keep settled-elsewhere question readable under a veil in thread view (#709). */
function veilResolved(qEl: HTMLElement | null) {
  if (!qEl || qEl.classList.contains('pt-resolved')) return;
  qEl.classList.add('pt-resolved');
  ptState.callbacks.forgetCard?.(Number(qEl.dataset.rid));
  const card = qEl.closest('.msg');
  if (card) card.classList.remove('attend');
  window.dispatchEvent?.(new CustomEvent('odea:pourtoi'));
  for (const sel of ['.pt-qopts', '.pt-reply', '.pt-close-row', '.pt-qhead .pt-relance',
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

function paintFailure(qEl: HTMLElement) {
  const failed = ptState.failed.get(Number(qEl.dataset.rid));
  if (!failed) return qEl;
  const stat = clear($('.pt-qstat', qEl));
  stat.appendChild(h('div', { class: 'error-line', text: tp(failureKey(failed.kind)) }));
  if (failed.error) stat.appendChild(errorBox((failed.error as Parameters<typeof errorBox>[0])));
  const send = $('.pt-reply .btn.primary', qEl);
  if (send && !failed.fixed) send.textContent = tp(sendLabel(failed).key);
  return qEl;
}

function settle(qEl: HTMLElement) {
  ptState.failed.delete(Number(qEl.dataset.rid));
  if (qEl.classList.contains('pt-q-thread')) veilResolved(qEl);
  else dismissResolved(qEl);
}

async function ptSend(qEl: HTMLElement, fixed: string | null = null) {
  const rid = Number(qEl.dataset.rid);
  if (ptState.done.has(rid) || ptState.inFlight.has(rid)) return 'vide';
  const opts = fixed ? [] : $$('.pt-opt input', qEl).map((b, i) => (b.checked ? i : -1)).filter((i) => i >= 0);
  const text = fixed || $('.pt-text', qEl).value.trim();
  if (!opts.length && !text) return 'vide';
  ptState.inFlight.add(rid);
  ptState.sends.add(`answer-${rid}`);
  qEl.classList.add('envoi');
  const body: {request_id: number, options?: number[], body?: string} = { request_id: rid };
  if (opts.length) body.options = opts;
  if (text) body.body = text;
  const outcome = await sendChecked({
    failed: ptState.failed.has(rid),
    post: () => api('POST', '/api/v3/ui/answer', body),
    read: () => api('GET', `/api/v3/ui/requests/${rid}`, undefined, { delayMs: REREAD_MS }),
    viewerUserId: getCurrentUser()?.id ?? null,
  });
  ptState.inFlight.delete(rid);
  ptState.sends.delete(`answer-${rid}`);
  if (outcome.state !== 'sent') {
    qEl.classList.remove('envoi');
    if (outcome.state === 'settled') settle(qEl);
    else if (outcome.state === 'failed') {
      ptState.failed.set(rid, { kind: outcome.kind, error: outcome.error, fixed: !!fixed });
      paintFailure(qEl);
      window.dispatchEvent?.(new Event('pt-card-grew'));
    }
    return 'echec';
  }
  const reply = (outcome.response as AnswerReply | null | undefined);
  ptState.failed.delete(rid);
  const card = qEl.closest('.pt-card');
  if (card) card.classList.add('sent');
  // Clear .attend and freeze scroll in thread view so ResizeObserver/followThread do not jump down.
  const cardMsg = qEl.closest('.msg');
  const stream = (qEl.closest('.thread-stream') as ThreadStream | null);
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
  const serverOpts = reply?.request?.options;
  const serverText = reply?.request?.text;
  ptState.callbacks.ptWithdrawnHere(rid, rid, {
    answer_options: Array.isArray(serverOpts) && serverOpts.length ? serverOpts : (opts.length ? opts : undefined),
    answer_text: serverText || text || undefined,
    answered_at: reply?.request?.answered_at || new Date().toISOString(),
    ...(reply?.answer_state ? { answer_mode: reply.answer_state.mode, answer_state: reply.answer_state } : {}),
  });
  ptEraseDraft(rid);
  qEl.replaceWith(h('div', { class: 'pt-gone', text: tp('pt.reply_sent') }));
  return 'ok';
}

function ptConfidence(q: { confidences?: number[]|null }, i: number) {
  const text = optionConfidenceText(q.confidences, i, currentAppLanguage());
  return text ? h('span', { class: 'pt-conf', title: tp('card.confidence_tip'), text }) : null;
}

function ptStakes(q: { stakes?: string|null }, inThread: boolean = false) {
  if (!inThread && q.stakes === 'none') return null;
  const key = stakesKey(q.stakes);
  return key ? h('div', { class: 'pt-stakes' }, tp('card.stakes_label'), ' ', tp(key)) : null;
}

function closingRow(rid: number, cardOf: () => HTMLElement, qstat: HTMLElement): {row: HTMLElement, close: () => Promise<void>} {
  const note = closeNoteOf(rid);
  const closeNote = h('input', { type: 'text', class: 'pt-close-note', autocomplete: 'off',
    placeholder: tp('pt.close_note_ph'), 'aria-label': tp('pt.close_note_ph'),
    maxlength: '200' });
  closeNote.value = note.text;
  const closeGo = h('button', { class: 'btn small primary pt-close-go', type: 'button', text: tp('pt.close_confirm'),
    onclick: () => close() });
  const closeBack = h('button', { class: 'btn small pt-close-cancel', type: 'button', text: tp('pt.close_cancel'),
    onclick: () => fold() });
  const closeRow = h('div', { class: 'pt-close-row' }, closeNote, closeGo, closeBack);

  closeNote.addEventListener('input', () => { note.text = closeNote.value; });
  closeNote.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.isComposing) return;
    if (ev.key === 'Enter') {
      ev.preventDefault();
      if (!ev.repeat) close();
    } else if (ev.key === 'Escape') {
      ev.preventDefault();
      ev.stopPropagation();
      fold();
    }
  });

  function fold() {
    if (note.sending) return;
    note.open = false;
    const card = cardOf().closest('.pt-card');
    if (card) card.classList.remove('pt-fr-closing');
    window.dispatchEvent?.(new Event('pt-card-grew'));
    const top = ((card || cardOf()).querySelector('.pt-close') as HTMLElement | null);
    if (top) top.focus();
  }

  async function close() {
    if (note.sending) return;
    const comment = closeNote.value.trim();
    note.text = closeNote.value;
    note.sending = true;
    closeGo.disabled = true;
    closeBack.disabled = true;
    closeNote.disabled = true;
    clear(qstat);
    const button = ((cardOf().closest('.pt-card') || cardOf()).querySelector('.pt-close') as HTMLButtonElement | null);
    if (button) button.disabled = true;
    let reply: CloseReply | null | undefined;
    try {
      reply = (await api('POST', `/api/v3/ui/question/${encodeURIComponent(rid)}/close`,
        comment ? { comment } : null)) as CloseReply | null | undefined;
    } catch (e) {
      note.sending = false;
      if (isAlreadyResolved(e)) {
        // Already settled elsewhere: dismiss card instead of failing (#709).
        ptState.closeNotes.delete(rid);
        ptState.callbacks.ptWithdrawnHere(rid);
        ptEraseDraft(rid);
        const card = cardOf().closest('.msg');
        if (card) card.classList.remove('attend');
        cardOf().replaceWith(h('div', { class: 'pt-gone', text: tp('pt.resolved_q') }));
        return;
      }
      if (button) button.disabled = false;
      closeGo.disabled = false;
      closeBack.disabled = false;
      closeNote.disabled = false;
      if (errorStatus(e) !== 401) clear(qstat).appendChild(errorBox(e));
      return;
    }
    note.sending = false;
    ptState.closeNotes.delete(rid);
    const withdrawnBy = reply?.withdrawal?.withdrawn_by === 'author' || reply?.withdrawal?.withdrawn_by === 'reader'
      ? reply.withdrawal.withdrawn_by : 'reader';
    ptState.callbacks.ptWithdrawnHere(rid, rid, {
      withdrawn_at: reply?.withdrawal?.withdrawn_at || new Date().toISOString(),
      withdrawn_by: withdrawnBy,
      ...(reply?.answer_state ? { answer_mode: reply.answer_state.mode, answer_state: reply.answer_state } : {}),
    });
    ptEraseDraft(rid);
    const card = cardOf().closest('.msg');
    if (card) card.classList.remove('attend');
    const goneKey = reply?.answer_state?.mode === 'each' && reply.settled === false ? 'pt.closed_share' : 'pt.closed_q';
    cardOf().replaceWith(h('div', { class: 'pt-gone', text: tp(goneKey) }));
  }
  return { row: closeRow, close };
}

export function ptQuestion(q: Question, settings: QuestionSettings = {}): HTMLElement {
  const rid = q.request_id;
  const draft = ptReadDraft(rid) || { o: [], t: '' };
  const qstat = h('div', { class: 'pt-qstat', role: 'alert' });
  const body = h('div', { class: 'pt-qopts' });

  if (q.options && q.options.length) {
    const labels: string[] = q.options;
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

  // Omit maxlength (it truncated pastes at 8000 while server caps at 4000); use lengthWarning.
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
    if (r === 'vide') clear(qstat).appendChild(h('div', { class: 'faint',
      text: tp('pt.pick_or_write') }));
  });

  const closing = closingRow(rid, () => block, qstat);

  // inThread omits author/content because the thread message already renders them.
  const thread = !!settings.inThread;
  const block = h('div', { class: 'pt-q' + (q.late ? ' late' : '') + (thread ? ' pt-q-thread' : ''), dataset: { rid: String(rid) } },
    thread ? null : authorHeader(doQuestionAuthor(q), questionCardAuthor(q),
      q.author_handle ? sessionAddress(questionAuthor(q)) : ''),
    !thread && q.content ? h('div', { class: 'pt-qtext' }, renderText(q.content)) : null,
    h('div', { class: 'pt-qhead' },
      h('span', { class: 'pt-qmeta', text: ageQuestion(q) }),
      q.project_name ? h('span', { class: 'pt-qmeta pt-qproject', text: tp('aa.project_of', { name: q.project_name }) }) : null,
      q.late ? h('span', { class: 'tag pt-late', text: tp('pt.late_tag') }) : null,
      h('span', { class: 'pt-fill' }),
      RESTARTS.map((r, ri) => h('button', { class: 'chip ghost pt-relance', type: 'button',
        text: ri === 0 ? t('pt.relance_concise') : ri === 1 ? t('pt.relance_context') : r.label,
        title: r.text, onclick: async (ev: Event) => {
          const b = (ev.currentTarget as HTMLButtonElement);
          b.disabled = true;
          await ptSend(block, r.text);
          b.disabled = false;
        } })),
      h('button', { class: 'pt-close', type: 'button', text: t('pt.close_q'),
        title: tp('pt.close_q_tip'),
        onclick: closing.close })),
    thread ? null : authorSmall(questionCardAuthor(q)),
    body,
    ptStakes(q, thread),
    h('div', { class: 'pt-reply' }, text, send),
    textWarning,
    thread ? null : closing.row,
    qstat);
  if (q.thread_id != null) block.dataset.tid = String(q.thread_id);
  return paintFailure(block);
}
