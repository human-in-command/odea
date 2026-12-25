/*
 * Odea v2 — the user's interface, decks-screen-answer.js:
 * the answer column of the deck screen (below the content on narrower screens): the remark on
 * the whole deck, "Your answers", one "Send" and filing without answering. Once sent, it says
 * so and takes an addition. The nodes are built once, so a reread never takes the field away
 * from the human.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { appendAll, clear, h, when } from '../core/core.js';
import { threadBannerState } from './decks-pure.js';
import { answerCount, answerElsewhere, answerLabels, answerLines, choicePanels, sentElsewhere, typedAnswers, typedBlockIds, unsentAnswer } from './decks-answer-pure.js';
import { pendingRemarkCount } from './decks-round-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { shortName } from './decks-screen-shared.js';

/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */
/** @typedef {import('./decks-screen-shared.js').DeckBlock} DeckBlock */

/**
 * What `createDeckAnswer` receives.
 * @typedef {Pick<DeckDeps, 'state' | 'answerEl' | 'tid' | 'docId' | 'brs' | 'isPastRound' | 'canWrite' | 'readOnlyReasonFor' | 'openThread' | 'reopenThread' | 'read' | 'archiveAction' | 'listAction' | 'isNatureReading' | 'exitPast'> & { local: DeckDeps['local'], showBlock: (id: number) => void, fileUnanswered: (unsent: boolean) => void, closeAnswers: () => void }} AnswerContext
 */

/**
 * What can still be done with a read-only document.
 * @param {AnswerContext} ctx
 */
function readOnlyActions({ state, local, isPastRound, openThread, reopenThread, read, archiveAction, listAction }) {
  const d = /** @type {NonNullable<typeof state.doc>} */ (state.doc);
  const filed = !!(state.human && state.human.state === 'filed');
  const roActions = [];
  const tb = threadBannerState(local.threadState ? { state: local.threadState } : null);
  if (tb && tb.canReopen) {
    const reopenBtn = h('button', {
      class: 'btn primary trv-review-reopen',
      type: 'button',
      text: tb.reopenShortLabel,
      title: tb.reopenLabel,
    });
    reopenBtn.addEventListener('click', () => reopenThread(reopenBtn));
    roActions.push(reopenBtn);
  }
  if (isPastRound()) {
    const latestBtn = h('button', { class: 'btn trv-review-latest', type: 'button', text: tp('te.review_back_latest') });
    latestBtn.addEventListener('click', () => { state.selectedRound = null; state.sig = ''; read(); });
    roActions.push(latestBtn);
  }
  if (d.archived_at && openThread()) {
    const restoreBtn = h('button', { class: 'btn trv-review-restore', type: 'button', text: tp('de.restore') });
    restoreBtn.addEventListener('click', () => archiveAction('restore'));
    roActions.push(restoreBtn);
  }
  if (!d.archived_at && !filed) {
    const dismissBtn = h('button', { class: 'btn trv-review-dismiss', type: 'button', text: tp('docs.dismiss'), title: tp('te.file_tip_short') });
    dismissBtn.addEventListener('click', () => listAction('file'));
    roActions.push(dismissBtn);
  }
  return roActions;
}

/**
 * "Your answers", a line per panel with a choice; picking one goes to its panel.
 * @param {ReturnType<typeof answerLines>} lines
 * @param {(id: number) => void} pick
 */
export function answerList(lines, pick) {
  return h('div', { class: 'trv-ans-list' }, h('h3', { text: tp('te.answer_yours') }),
    lines.map((l) => {
      const x = h('button', { class: `trv-ans-line is-${l.kind}`, type: 'button', dataset: { bloc: String(l.block.id) } },
        h('span', { class: 'trv-ans-name', text: shortName(l.block) }),
        h('span', { class: 'trv-ans-value' }, h('span', { class: 'trv-ans-label', text: l.label }),
          l.note ? h('span', { class: 'trv-ans-note', text: `\u00a0·\u00a0${l.note}` }) : null));
      x.addEventListener('click', () => pick(l.block.id));
      return x;
    }));
}

/**
 * The answer left and nothing was changed since. A deck filed without answering is marked
 * reviewed too, so only the server's `answered` and a "Send" of this visit say so.
 * @param {AnswerContext['state']} state
 */
export function answerSent(state) {
  if (answerElsewhere(state.doc)) return !!state.feedbackSent && !pendingRemarkCount(state.doc);
  return !unsentAnswer(state.doc, state.silentChoices) && !!(state.feedbackSent || state.doc?.answered);
}

/** @param {NonNullable<ReturnType<typeof answerElsewhere>>} where */
export function whereToAnswer({ href, text }) {
  return href ? h('a', { class: 'trv-ans-origin', href, text }) : h('p', { class: 'trv-ans-origin faint', text });
}

/**
 * The nodes of the column, built once and filled at each rendering.
 * @param {AnswerContext} ctx
 */
function buildNodes({ tid, docId, brs }) {
  const sentHead = h('div', { class: 'trv-ans-sent', role: 'status' });
  const field = h('textarea', { class: 'trv-ans-text', rows: '3' });
  field.value = brs.readDocument(docId);
  const list = h('div', { class: 'trv-ans-slot' });
  const send = h('button', { class: 'btn primary sends-agent trv-ans-send', type: 'button' });
  const outcome = h('p', { class: 'trv-ans-outcome faint', role: 'status' });
  const file = h('button', { class: 'trv-ans-file', type: 'button', text: tp('te.file_no_reply'), title: tp('te.file_no_reply_tip') });
  const discuss = h('a', { class: 'trv-ans-discuss', href: `/threads/${tid}`, text: tp('te.answer_discuss') });
  const close = h('button', { class: 'btn small trv-ans-close', type: 'button', text: tp('common.close') });
  return { sentHead, field, list, send, outcome, file, discuss, close };
}

/** @typedef {ReturnType<typeof buildNodes>} AnswerNodes */

/**
 * What the answer on screen holds.
 * @param {Pick<AnswerContext, 'state' | 'brs' | 'docId'>} o
 */
function answerOf({ state, brs, docId }) {
  return {
    remarks: pendingRemarkCount(state.doc),
    draft: brs.readDocument(docId),
    typed: typedAnswers(state.blocks, (id) => brs.read(id)).length,
    blocks: answerElsewhere(state.doc) ? [] : state.blocks,
  };
}

/**
 * "Send" and the line under it, which follow the field as it is typed.
 * @param {AnswerContext} ctx
 * @param {AnswerNodes} nodes
 */
function drawSend(ctx, { field, send, outcome }) {
  const { state, brs } = ctx;
  const d = state.doc;
  if (!d) return;
  const answer = answerOf(ctx);
  const sent = answerSent(state);
  const elsewhere = !!answerElsewhere(d);
  const asks = !elsewhere && choicePanels(state.blocks).length > 0;
  const n = sent ? 0 : answerCount(answer);
  const label = tp(sent ? 'te.answer_add' : elsewhere ? 'te.answer_remark' : asks ? 'te.answer_mine' : 'te.answer_send');
  send.textContent = n ? `${label} · ${n}` : label;
  // a deck that asks choices has nothing to send while none is made and no remark is written
  const nothing = sent || elsewhere ? !answer.draft.trim() && !answer.remarks && !answer.typed : asks && !n;
  send.disabled = state.busy || state.sending.size > 0 || nothing;
  // a panel left without a choice but remarked on says so by its remark
  const typedIds = typedBlockIds(state.blocks, (id) => brs.read(id));
  const empty = elsewhere ? 0 : answerLines(state.blocks, d.pending_remark_ids, typedIds).filter((l) => l.kind === 'empty').length;
  const line = sent || nothing ? '' : empty ? tn('te.answer_empty_note', empty) : tp('te.answer_back');
  send.title = line;
  outcome.textContent = line;
  field.classList.toggle('mine', !!answer.draft.trim());
}

/**
 * @param {AnswerContext} ctx
 * @param {AnswerNodes} nodes
 */
function drawAnswerOf(ctx, nodes) {
  const { state, answerEl, canWrite, readOnlyReasonFor, isNatureReading, brs, docId, showBlock } = ctx;
  const { sentHead, field, list, send, outcome, file, discuss, close } = nodes;
  const d = state.doc;
  answerEl.hidden = !d || (state.mode === 'mobile' && !state.answersOpen);
  if (!d) return;
  const readOnly = !canWrite();
  answerEl.classList.toggle('is-readonly', readOnly);
  if (readOnly) {
    const actions = readOnlyActions(ctx);
    clear(answerEl);
    appendAll(answerEl, [
      close,
      h('div', { class: 'trv-review-ro-reason', role: 'status', text: readOnlyReasonFor(null) }),
      actions.length ? h('div', { class: 'trv-review-actions' }, ...actions) : null]);
    return;
  }
  if (field.parentNode !== answerEl) clear(answerEl).append(close, sentHead, field, list, send, outcome, file, discuss);
  const sent = answerSent(state);
  const elsewhere = answerElsewhere(d);
  answerEl.classList.toggle('is-sent', sent);
  sentHead.hidden = !sent;
  clear(sentHead);
  if (sent) {
    appendAll(sentHead, [
      h('h3', { text: d.reviewed_at ? tp('te.answer_sent_at', { when: when(d.reviewed_at) }) : tp('te.answer_sent') }),
      h('p', { class: 'faint', text: elsewhere ? sentElsewhere(state.blocks)
        : tp(isNatureReading() ? 'te.answer_sent_doc' : 'te.answer_sent_deck') })]);
  }
  // the discussion's composer writes the same general draft
  if (field !== document.activeElement) field.value = brs.readDocument(docId);
  const labels = answerLabels(d);
  field.placeholder = sent ? tp('te.answer_add_ph') : labels.placeholder;
  field.setAttribute('aria-label', sent ? tp('te.answer_add_ph') : labels.ariaLabel);
  const typedIds = typedBlockIds(state.blocks, (id) => brs.read(id));
  const lines = elsewhere ? [] : answerLines(state.blocks, sent ? null : d.pending_remark_ids, typedIds);
  clear(list);
  if (lines.length) list.append(answerList(lines, showBlock));
  list.classList.toggle('has-origin', !!elsewhere);
  if (elsewhere) list.append(whereToAnswer(elsewhere));
  file.hidden = sent || !!d.archived_at || !!(state.human && state.human.state === 'filed');
  drawSend(ctx, nodes);
}

/**
 * The label of "Your answers" on a phone: "Sent" once sent, else the number on "Send".
 * @param {Pick<AnswerContext, 'state' | 'brs' | 'docId'>} o
 * @returns {string}
 */
export function answersLabelOf(o) {
  return answerSent(o.state) ? tp('te.answer_sent') : `${tp('te.answer_yours')} · ${answerCount(answerOf(o))}`;
}

/**
 * the answer column of the deck screen: the remark on the whole deck, "Your answers", one
 * "Send" and filing without answering.
 * @param {AnswerContext} deps
 */
export function createDeckAnswer({
  state, local, answerEl, tid, docId, brs, isPastRound, canWrite, readOnlyReasonFor, openThread, reopenThread, read, archiveAction, listAction, isNatureReading, exitPast, showBlock, fileUnanswered, closeAnswers,
}) {
  const ctx = /** @type {AnswerContext} */ ({ state, local, answerEl, tid, docId, brs, isPastRound, canWrite, readOnlyReasonFor, openThread, reopenThread, read, archiveAction, listAction, isNatureReading, exitPast, showBlock: (/** @type {number} */ id) => { closeAnswers(); showBlock(id); }, fileUnanswered });
  const nodes = buildNodes(ctx);
  const drawAnswer = () => drawAnswerOf(ctx, nodes);
  nodes.close.addEventListener('click', () => closeAnswers());

  async function sendAnswer() {
    if (nodes.send.disabled) return;
    const sent = exitPast();
    drawSend(ctx, nodes);
    await sent;
    nodes.field.value = brs.readDocument(docId);
    drawAnswer();
  }
  nodes.send.addEventListener('click', sendAnswer);
  nodes.file.addEventListener('click', () => fileUnanswered(!answerSent(state)
    && answerCount(answerOf(ctx)) > 0));
  nodes.field.addEventListener('input', () => { brs.keepDocument(docId, nodes.field.value); drawSend(ctx, nodes); });
  nodes.field.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); sendAnswer(); }
  });

  const drawSendNow = () => drawSend(ctx, nodes);
  return { drawAnswer, drawSendNow };
}
