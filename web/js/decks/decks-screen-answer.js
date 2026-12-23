/*
 * Odea v2 — the user's interface, decks-screen-answer.js:
 * the answer column of the deck screen (below the content on narrower screens): the deck's
 * question, the choices of the panel in view, the remark field and one "Send". The nodes are
 * built once, so a reread never takes the field away from the human.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { appendAll, clear, h } from '../core/core.js';
import { summary, blockChoices, statusClass, isCard, threadBannerState } from './decks-pure.js';
import { answerAction, answerCount, answerLabels, answerOutcome, answerQuestion, panelInView, recommendedKey, unsentAnswer } from './decks-answer-pure.js';
import { pendingRemarkCount } from './decks-round-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { shortName } from './decks-screen-shared.js';

/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */
/** @typedef {import('./decks-screen-shared.js').DeckBlock} DeckBlock */

/**
 * What `createDeckAnswer` receives.
 * @typedef {Pick<DeckDeps, 'state' | 'answerEl' | 'center' | 'tid' | 'docId' | 'brs' | 'isPastRound' | 'canWrite' | 'readOnlyReasonFor' | 'openThread' | 'reopenThread' | 'read' | 'archiveAction' | 'listAction' | 'choice' | 'isNatureReading' | 'words' | 'block' | 'choose' | 'decide' | 'exitPast'> & { local: DeckDeps['local'] }} AnswerContext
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
 * The nodes of the column, built once and filled at each rendering.
 * @param {AnswerContext} ctx
 */
function buildNodes({ tid, docId, brs }) {
  const question = h('p', { class: 'trv-ans-q' });
  const panel = h('p', { class: 'trv-ans-panel faint' });
  const choices = h('div', { class: 'trv-ans-choices', role: 'group' });
  const field = h('textarea', { class: 'trv-ans-text', rows: '3' });
  field.value = brs.readDocument(docId);
  const count = h('span', { class: 'trv-review-count' });
  const prog = h('div', { class: 'trv-review-prog', role: 'img' });
  const meta = h('div', { class: 'trv-review-meta' }, count, prog);
  const send = h('button', { class: 'btn primary sends-agent trv-ans-send', type: 'button' });
  const outcome = h('p', { class: 'trv-ans-outcome faint', role: 'status' });
  const discuss = h('a', { class: 'trv-ans-discuss', href: `/threads/${tid}`, text: tp('te.answer_discuss') });
  return { question, panel, choices, field, count, prog, meta, send, outcome, discuss };
}

/** @typedef {ReturnType<typeof buildNodes>} AnswerNodes */

/**
 * The count and the outcome under "Send", which follow the field as it is typed.
 * @param {AnswerContext} ctx
 * @param {AnswerNodes} nodes
 */
function drawSend({ state, brs, docId }, { field, send, outcome }) {
  const d = state.doc;
  if (!d) return;
  const draft = brs.readDocument(docId);
  const remarks = pendingRemarkCount(d);
  const n = answerCount({ verdicts: state.silentChoices || 0, remarks, draft });
  send.textContent = n ? `${tp('te.answer_send')} · ${n}` : tp('te.answer_send');
  send.disabled = state.busy || state.sending.size > 0;
  const line = answerOutcome(answerAction({ remarks, draft, blocks: state.blocks }), d);
  send.title = line;
  outcome.textContent = line;
  field.classList.toggle('mine', !!draft.trim() && unsentAnswer(d, state.silentChoices));
}

/**
 * The choices of the panel the column shows, the recommended one marked.
 * @param {AnswerContext} ctx
 * @param {AnswerNodes} nodes
 * @param {DeckBlock | null} b
 */
function drawChoices(ctx, { panel, choices }, b) {
  const { state, choose, decide } = ctx;
  const ch = b ? blockChoices(b) : [];
  panel.hidden = choices.hidden = !b || !ch.length;
  if (!b || !ch.length) { clear(choices); choices.dataset.sig = ''; return; }
  const advised = recommendedKey(b);
  const unsent = unsentAnswer(state.doc, state.silentChoices);
  const busy = state.sending.has(b.id);
  const sig = [b.id, b.status, unsent ? 1 : 0, busy ? 1 : 0, advised, ...ch.map((c) => `${c.key}=${c.label}`)].join('|');
  panel.textContent = shortName(b);
  choices.setAttribute('aria-label', shortName(b));
  if (choices.dataset.sig === sig) return;
  choices.dataset.sig = sig;
  const held = /** @type {HTMLElement | null} */ (choices.contains(document.activeElement) ? document.activeElement : null);
  clear(choices).append(...ch.map((c) => {
    const on = b.status === c.key;
    const reco = c.key === advised;
    const x = h('button', { class: `trv-ans-choice st-${statusClass(c.key)}${reco ? ' reco' : ''}${on ? ' on' : ''}${on && unsent ? ' mine' : ''}`,
      type: 'button', 'aria-pressed': String(on), disabled: busy, dataset: { choice: c.key } },
    h('span', { class: 'trv-ans-label', text: c.label }),
    reco ? h('span', { class: 'trv-ans-reco', text: tp('te.recommended') }) : null);
    x.addEventListener('click', async (/** @type {MouseEvent} */ ev) => {
      const byKey = ev.detail === 0;
      choose(b.id, false);
      await decide(b.id, c.key, false, !byKey);
      // the decision hands the focus to the card's button: the keyboard stays here
      if (byKey) /** @type {HTMLElement | null} */ (choices.querySelector(`[data-choice="${c.key}"]`))?.focus({ preventScroll: true });
    });
    return x;
  }));
  if (held) /** @type {HTMLElement | null} */ (choices.querySelector(`[data-choice="${held.dataset.choice}"]`))?.focus({ preventScroll: true });
}

/**
 * The panel the human is reading: the chosen one while in view, else the one at the reading
 * line; none on a section heading.
 * @param {AnswerContext} ctx
 */
function shownPanel({ state, center, block }) {
  if (state.sectionHeader !== null) return null;
  let id = state.current;
  if (state.mode === 'bureau') {
    const zone = center.getBoundingClientRect();
    const cards = [.../** @type {NodeListOf<HTMLElement>} */ (center.querySelectorAll('.trv-card[data-bloc], .trv-trow[data-bloc]'))].map((el) => {
      const r = el.getBoundingClientRect();
      return { id: Number(el.dataset.bloc), top: r.top - zone.top, bottom: r.bottom - zone.top };
    });
    id = panelInView(cards, id, zone.height);
  }
  const b = id !== null ? block(id) : null;
  return b && isCard(b) ? b : null;
}

/**
 * @param {AnswerContext} ctx
 * @param {AnswerNodes} nodes
 */
function drawAnswerOf(ctx, nodes) {
  const { state, answerEl, canWrite, readOnlyReasonFor, choice, isNatureReading, words, brs, docId } = ctx;
  const { question, panel, choices, field, count, prog, meta, send, outcome, discuss } = nodes;
  const d = state.doc;
  answerEl.hidden = !d;
  if (!d) return;
  question.textContent = answerQuestion(d);
  const readOnly = !canWrite();
  answerEl.classList.toggle('is-readonly', readOnly);
  if (readOnly) {
    const actions = readOnlyActions(ctx);
    clear(answerEl);
    appendAll(answerEl, [question,
      h('div', { class: 'trv-review-ro-reason', role: 'status', text: readOnlyReasonFor(null) }),
      actions.length ? h('div', { class: 'trv-review-actions' }, ...actions) : null]);
    return;
  }
  if (field.parentNode !== answerEl) {
    clear(answerEl).append(question, panel, choices, field, meta, send, outcome, discuss);
  }
  // the discussion's composer writes the same general draft
  if (field !== document.activeElement) field.value = brs.readDocument(docId);
  const labels = answerLabels(d);
  field.placeholder = labels.placeholder;
  field.setAttribute('aria-label', labels.ariaLabel);
  drawChoices(ctx, nodes, shownPanel(ctx));
  const b = summary(state.blocks, choice());
  const remCount = (state.remarks && state.remarks.length)
    || (state.blocks || []).reduce((acc, x) => acc + ((x && x.remarks && x.remarks.length) || 0), 0);
  const reading = isNatureReading();
  count.textContent = reading ? (remCount > 0 ? tn('docs.remarks', remCount) : words().Nom) : `${b.decided} / ${b.total}`;
  prog.hidden = reading;
  prog.setAttribute('aria-label', tp('te.decided_of', { n: b.decided, m: b.total }));
  clear(prog).append(...b.parts.map((p) => h('i', { class: p.cssClass, style: `width:${p.pct}%` })));
  drawSend(ctx, nodes);
}

/**
 * the answer column of the deck screen: the question, the choices of the panel in view, the
 * remark field and one "Send".
 * @param {AnswerContext} deps
 */
export function createDeckAnswer({
  state, local, answerEl, center, tid, docId, brs, isPastRound, canWrite, readOnlyReasonFor, openThread, reopenThread, read, archiveAction, listAction, choice, isNatureReading, words, block, choose, decide, exitPast,
}) {
  const ctx = /** @type {AnswerContext} */ ({ state, local, answerEl, center, tid, docId, brs, isPastRound, canWrite, readOnlyReasonFor, openThread, reopenThread, read, archiveAction, listAction, choice, isNatureReading, words, block, choose, decide, exitPast });
  const nodes = buildNodes(ctx);
  const drawAnswer = () => drawAnswerOf(ctx, nodes);

  async function sendAnswer() {
    const sent = exitPast();
    drawSend(ctx, nodes);
    await sent;
    nodes.field.value = brs.readDocument(docId);
    drawSend(ctx, nodes);
  }
  nodes.send.addEventListener('click', sendAnswer);
  nodes.field.addEventListener('input', () => { brs.keepDocument(docId, nodes.field.value); drawSend(ctx, nodes); });
  nodes.field.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); sendAnswer(); }
  });

  // the column follows the panel being read
  let frame = 0;
  center.addEventListener('scroll', () => {
    if (frame || state.mode !== 'bureau' || !canWrite()) return;
    frame = requestAnimationFrame(() => { frame = 0; drawChoices(ctx, nodes, shownPanel(ctx)); });
  }, { passive: true });

  return { drawAnswer };
}
