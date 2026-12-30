
import { appendAll, clear, h, textNotice, when } from '../core/core.ts';
import { threadBannerState } from './decks-pure.ts';
import { answerCount, answerElsewhere, answerParts, answerIsSent, answerLabels, answerLines, choicePanels, leftEmptyNote, sentElsewhere, typedAnswers, typedBlockIds } from './decks-answer-pure.ts';
import { pendingRemarkCount } from './decks-round-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { shortName } from './decks-screen-shared.ts';
import { docOwnerName, draftPanels, isInPreparation, panelProgressView, preparationHead } from './decks-progress-pure.ts';

export type DeckDeps = import('./decks-screen-shared.ts').DeckDeps;
export type DeckBlock = import('./decks-screen-shared.ts').DeckBlock;

export type AnswerContext = Pick<DeckDeps, 'state' | 'answerEl' | 'tid' | 'docId' | 'brs' | 'isPastRound' | 'canWrite' | 'readOnlyReasonFor' | 'openThread' | 'reopenThread' | 'read' | 'archiveAction' | 'listAction' | 'isNatureReading' | 'exitPast' | 'sendRemark' | 'showRefusal'> & { local: DeckDeps['local'], showBlock: (id: number) => void, fileUnanswered: (unsent: boolean) => void, closeAnswers: () => void };

export function buildProgressBar(panels: ReturnType<typeof draftPanels>, ariaLabel: string) {
  return h('div', { class: 'trv-prep-bar', role: 'img', 'aria-label': ariaLabel },
    panels.map((entry) => h('span', { class: `trv-prep-seg is-${entry.state}` })));
}

function readOnlyActions({ state, local, isPastRound, openThread, reopenThread, read, archiveAction, listAction }: AnswerContext) {
  const d = (state.doc as NonNullable<typeof state.doc>);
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

export function answerList(lines: ReturnType<typeof answerLines>, pick: (id: number) => void) {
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

function sentOf({ state: { doc, reader, sendReply }, local: { threadState } }: Pick<AnswerContext, 'state' | 'local'>) {
  return answerIsSent({ doc, reader, sendReply, threadState });
}

export function whereToAnswer({ href, text }: NonNullable<ReturnType<typeof answerElsewhere>>) {
  return href ? h('a', { class: 'trv-ans-origin', href, text }) : h('p', { class: 'trv-ans-origin faint', text });
}

// Build nodes once so rereads never tear away the field while the human is typing.
function buildNodes({ tid, docId, brs }: AnswerContext) {
  const sentHead = h('div', { class: 'trv-ans-sent', role: 'status' });
  const field = h('textarea', { class: 'trv-ans-text', rows: '3' });
  field.value = brs.readDocument(docId);
  const list = h('div', { class: 'trv-ans-slot' });
  const send = h('button', { class: 'btn primary sends-agent trv-ans-send', type: 'button' });
  const outcome = h('p', { class: 'trv-ans-outcome faint', role: 'status' });
  const file = h('button', { class: 'trv-ans-file', type: 'button', text: tp('te.file_no_reply'), title: tp('te.file_no_reply_tip') });
  const discuss = h('a', { class: 'trv-ans-discuss', href: `/threads/${tid}`, text: tp('te.answer_discuss') });
  const close = h('button', { class: 'btn small trv-ans-close', type: 'button', text: tp('common.close') });
  const prepHead = h('div', { class: 'trv-prep-head' });
  const prepList = h('div', { class: 'trv-prep-list' });
  const prepErr = h('div', { class: 'cmp-stat', role: 'alert' });
  const prepSend = h('button', { class: 'btn primary trv-ans-send trv-prep-send', type: 'button' });
  return { sentHead, field, list, send, outcome, file, discuss, close, prepHead, prepList, prepErr, prepSend };
}

export type AnswerNodes = ReturnType<typeof buildNodes>;

function answerOf({ state, brs, docId }: Pick<AnswerContext, 'state' | 'brs' | 'docId'>) {
  return {
    remarks: pendingRemarkCount(state.doc),
    draft: brs.readDocument(docId),
    typed: typedAnswers(state.blocks, (id) => brs.read(id)).length,
    blocks: answerElsewhere(state.doc) ? [] : state.blocks,
  };
}

function drawPrepSend(ctx: AnswerContext, { field, prepSend }: AnswerNodes) {
  const { state, brs, docId } = ctx;
  const owner = docOwnerName(state.doc);
  prepSend.textContent = owner ? tp('te.prep_send_to', { owner }) : tp('te.prep_send_owner');
  const draft = brs.readDocument(docId).trim();
  prepSend.disabled = state.busy || state.gestures > 0 || !draft;
  field.classList.toggle('mine', !!draft);
}

function drawPreparationAnswer(ctx: AnswerContext, nodes: AnswerNodes) {
  const { state, answerEl, brs, docId, showBlock } = ctx;
  const { close, prepHead, prepList, field, prepSend, prepErr, discuss } = nodes;
  const d = state.doc;
  if (!d) return;
  answerEl.classList.add('is-preparation');
  answerEl.classList.remove('is-sent', 'is-readonly');
  if (prepHead.parentNode !== answerEl) {
    clear(answerEl).append(close, prepHead, prepList, field, prepSend, prepErr, discuss);
  }
  const panels = draftPanels(state.blocks);
  const head = preparationHead(d, state.blocks);
  const owner = docOwnerName(d);
  const explanation = owner ? tp('te.prep_nothing_asked_owner', { owner }) : tp('te.prep_nothing_asked');
  appendAll(clear(prepHead), [
    h('div', { class: 'trv-prep-kicker', text: tp('te.prep_kicker') }),
    head.label ? h('h3', { class: 'trv-prep-count', text: head.label }) : null,
    head.bar.length ? buildProgressBar(head.bar, head.label) : null,
    h('p', { class: 'trv-prep-note faint', text: explanation }),
  ]);
  clear(prepList);
  for (const entry of panels) {
    const pv = panelProgressView(entry.block);
    const row = h('button', { class: `trv-ans-line trv-prep-row is-${pv.state}`, type: 'button', dataset: { bloc: String(entry.block.id) } },
      h('span', { class: 'trv-ans-name', text: shortName(entry.block) }),
      h('span', { class: `trv-prep-row-st is-${pv.state}`, text: pv.state === 'written' ? tp('te.panel_written') : pv.label }));
    row.addEventListener('click', () => showBlock(entry.block.id));
    prepList.appendChild(row);
  }
  if (field !== document.activeElement) field.value = brs.readDocument(docId);
  field.placeholder = tp('te.prep_remark_ph');
  field.setAttribute('aria-label', tp('te.prep_remark_aria'));
  drawPrepSend(ctx, nodes);
}

function drawSend(ctx: AnswerContext, nodes: AnswerNodes) {
  const { field, send, outcome } = nodes;
  const { state } = ctx;
  const d = state.doc;
  if (!d) return;
  if (isInPreparation(d)) {
    drawPrepSend(ctx, nodes);
    return;
  }
  const answer = answerOf(ctx);
  const sent = sentOf(ctx);
  const elsewhere = !!answerElsewhere(d);
  const asks = !elsewhere && choicePanels(state.blocks).length > 0;
  const parts = sent ? '' : answerParts(answer);
  const label = tp(sent ? 'te.answer_add' : elsewhere ? 'te.answer_remark' : asks ? 'te.answer_mine' : 'te.answer_send');
  send.textContent = parts ? `${label} · ${parts}` : label;
  const typing = !!answer.draft.trim() || answer.typed > 0;
  const unsent = !state.reader || state.reader.unsent;
  const nothing = elsewhere ? !typing && !answer.remarks : !typing && !unsent;
  send.disabled = state.busy || state.sending.size > 0 || state.gestures > 0 || nothing;
  const line = sent || nothing ? '' : (!elsewhere && leftEmptyNote(state.blocks)) || tp('te.answer_back');
  send.title = line;
  outcome.textContent = line;
  field.classList.toggle('mine', !!answer.draft.trim());
}

function drawAnswerOf(ctx: AnswerContext, nodes: AnswerNodes) {
  const { state, answerEl, canWrite, readOnlyReasonFor, isNatureReading, brs, docId, showBlock } = ctx;
  const { sentHead, field, list, send, outcome, file, discuss, close } = nodes;
  const d = state.doc;
  const inPrep = isInPreparation(d);
  answerEl.hidden = !d || (state.mode === 'mobile' && (inPrep || !state.answersOpen));
  if (!d) return;
  if (inPrep && canWrite()) {
    drawPreparationAnswer(ctx, nodes);
    return;
  }
  answerEl.classList.remove('is-preparation');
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
  if (sentHead.parentNode !== answerEl) clear(answerEl).append(close, sentHead, field, list, send, outcome, file, discuss);
  const sent = sentOf(ctx);
  const elsewhere = answerElsewhere(d);
  answerEl.classList.toggle('is-sent', sent);
  sentHead.hidden = !sent;
  clear(sentHead);
  if (sent) {
    appendAll(sentHead, [
      h('h3', { text: d.reviewed_at ? tp('te.answer_sent_at', { when: when(d.reviewed_at) }) : tp('te.answer_sent') }),
      h('p', { class: 'faint', text: elsewhere ? sentElsewhere(state.reader?.remaining)
        : tp(isNatureReading() ? 'te.answer_sent_doc' : 'te.answer_sent_deck') })]);
  }
  // Sync with document draft edited from the discussion composer.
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
  const settled = state.reader?.state === 'answered' || state.reader?.state === 'filed';
  file.hidden = settled || !!d.archived_at || !!(state.human && state.human.state === 'filed');
  drawSend(ctx, nodes);
}

export function answersLabelOf(o: Pick<AnswerContext, 'state' | 'local' | 'brs' | 'docId'>): string {
  return sentOf(o) ? tp('te.answer_sent') : `${tp('te.answer_yours')} · ${answerCount(answerOf(o))}`;
}

export function createDeckAnswer({
  state, local, answerEl, tid, docId, brs, isPastRound, canWrite, readOnlyReasonFor, openThread, reopenThread, read, archiveAction, listAction, isNatureReading, exitPast, showBlock, fileUnanswered, closeAnswers, sendRemark, showRefusal,
}: AnswerContext) {
  const ctx = ({ state, local, answerEl, tid, docId, brs, isPastRound, canWrite, readOnlyReasonFor, openThread, reopenThread, read, archiveAction, listAction, isNatureReading, exitPast, showBlock: (id: number) => { closeAnswers(); showBlock(id); }, fileUnanswered, closeAnswers, sendRemark, showRefusal } as AnswerContext);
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
  async function sendDraftRemark() {
    if (nodes.prepSend.disabled) return;
    const text = nodes.field.value.trim();
    if (!text) { nodes.field.focus(); return; }
    state.busy = true;
    clear(nodes.prepErr);
    drawPrepSend(ctx, nodes);
    try {
      await sendRemark(null, null, text);
      if (brs.readDocument(docId).trim() === text) brs.keepDocument(docId, '');
      nodes.field.value = brs.readDocument(docId);
      const owner = docOwnerName(state.doc);
      textNotice(owner ? tp('te.draft_remark_sent_to', { owner }) : tp('te.draft_remark_sent'));
    } catch (e) {
      showRefusal(nodes.prepErr, e);
    } finally {
      state.busy = false;
      if (!state.unmounted) drawAnswer();
    }
  }
  nodes.send.addEventListener('click', sendAnswer);
  nodes.prepSend.addEventListener('click', sendDraftRemark);
  nodes.file.addEventListener('click', () => fileUnanswered(!sentOf(ctx)
    && answerCount(answerOf(ctx)) > 0));
  nodes.field.addEventListener('input', () => { brs.keepDocument(docId, nodes.field.value); drawSend(ctx, nodes); });
  nodes.field.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) {
      ev.preventDefault();
      if (isInPreparation(state.doc)) sendDraftRemark();
      else sendAnswer();
    }
  });

  const drawSendNow = () => drawSend(ctx, nodes);
  return { drawAnswer, drawSendNow };
}
