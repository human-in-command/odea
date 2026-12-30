
import { clear, h, textNotice } from '../core/core.ts';
import { bindDialog } from '../core/dialog.ts';
import { renderText, renderMermaid } from '../messages/messages.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import {
  summary, blockChoices, statusClass, headerBody, isHeader, isSection, isTouch, swiped,
  stackBottom, summaryLabel, positionLabel, chipLabel, remarksLabel, statusLabel,
  onBlockLabel, choiceShortcut, blockCommentButtonState, verdictButtonTitle,
} from './decks-pure.ts';
import { answerElsewhere, answerLines, choicesElsewhere, recommendedKey, typedBlockIds } from './decks-answer-pure.ts';
import { choiceStep } from './decks-phone-pure.ts';
import { answerList, buildProgressBar, whereToAnswer } from './decks-screen-answer.ts';
import { docOwnerName, isInPreparation, preparationAgentsLabel, preparationHead, preparationOf } from './decks-progress-pure.ts';
import { STATUS_ICON, MOBILE_BUTTONS, byDefault, ic, shortName, readableChoices } from './decks-screen-shared.ts';
import { choiceHolder } from './decks-screen-work.ts';

export type DeckState = import('./decks-screen-work.ts').DeckState;
export type ScreenBlock = import('./decks-screen-work.ts').ScreenBlock;
export type DeckWords = import('./decks-screen-work.ts').DeckWords;
export type DeckDrafts = import('./decks-screen-work.ts').DeckDrafts;
export type DeckView = import('./decks-blocks-pure.ts').DeckView;
export type DeckSection = import('./decks-blocks-pure.ts').DeckSection;
export type DeckChoice = import('./decks-choices-pure.ts').DeckChoice;

export type MobileContext = {
   state: DeckState, center: HTMLElement, stack: HTMLElement, sheet: HTMLElement,
   selBar: HTMLElement, mProg: HTMLElement, mSom: HTMLElement, mSec: HTMLElement,
   filterM: HTMLElement, actionsM: HTMLElement, brs: DeckDrafts,
   block: (id: number | null) => ScreenBlock | null, panelOf: (id: number) => number,
   choice: () => DeckChoice[], words: () => DeckWords, canWrite: () => boolean,
   openView: (view: string) => void,
   banner: (view: DeckView) => Node | null, draftBanner: (view: DeckView) => Node | null,
   readOnlyReasonFor: (block?: ScreenBlock | null) => string,
   chooseHeader: (id: number) => void, blockActions: (block: ScreenBlock) => Node | null,
   sectionAttachment: (head: ScreenBlock) => Node | null, card: (block: ScreenBlock) => HTMLElement,
   decide: (id: number, clicked: string, advance: boolean) => void, doLater: () => void,
   readingNote: (block?: ScreenBlock | null) => string,
   decidable: (block: ScreenBlock | null) => boolean, turnCard: (direction: number) => void,
   aShow: () => ScreenBlock[], ids: () => number[], visible: () => DeckView,
   choose: (id: number, scroll: boolean) => void, draw: (force?: boolean) => void,
   drawRemarks: () => void, focusInput: () => void, syncBack: () => void,
   answersLabel: () => string, answerEl: HTMLElement, docId: number,
   sendRemark: (id: number | null, anchor: null, text: string) => Promise<unknown>,
   showRefusal: (err: Element, e: unknown) => void,
 };

function createAnswerSheet({ answerEl, actionsM, state, syncBack, draw, answersLabel }: { answerEl: HTMLElement, actionsM: HTMLElement, state: DeckState, syncBack: () => void, draw: (force?: boolean) => void, answersLabel: () => string }) {
  const ctrl = bindDialog({
    label: tp('te.answer_aria'),
    modal: false,
    closeOnOutsideClick: true,
    outsideIgnore: '.trv-m-answers',
    bindTriggerClick: false,
    initialFocus: () => (answerEl.querySelector('.trv-ans-close') as HTMLElement | null),
    onClose: () => {
      answerEl.removeAttribute('role');
      answerEl.removeAttribute('aria-label');
      state.answersOpen = false;
      state.sheetOpen = false;
      syncBack();
      const again = (actionsM.querySelector('[data-f="o-answers"]') as HTMLElement | null);
      if (again) {
        again.textContent = answersLabel();
        again.focus({ preventScroll: true });
      }
    },
  });
  return {
    open(closeRemarks: () => void) {
      if (ctrl.isOpen()) return;
      closeRemarks();
      state.answersOpen = true;
      state.sheetOpen = true;
      draw(true);
      ctrl.open({ panel: answerEl });
      syncBack();
    },
    close() { if (ctrl.isOpen()) ctrl.close({ restoreFocus: false }); },
    destroy: () => ctrl.destroy(),
  };
}

function createMobileSheetController({ sheet, stack, state, syncBack, drawRemarks, focusInput, closeAnswers }: { sheet: HTMLElement, stack: HTMLElement, state: DeckState, syncBack: () => void, drawRemarks: () => void, focusInput: () => void, closeAnswers: () => void }) {
  function applyClosed() {
    closeAnswers();
    state.sheetOpen = false;
    if (state.mode === 'mobile') state.sectionHeader = null;
    sheet.hidden = true;
    state.remarksSig = '';
    state.composerSig = '';
    state.sheetView = 'tout';
    for (const x of stack.querySelectorAll('mark.trv-pas.actif')) x.classList.remove('actif');
    syncBack();
  }
  const ctrl = bindDialog({
    panel: sheet,
    label: tp('te.disc_aria'),
    modal: false,
    closeOnOutsideClick: false,
    bindTriggerClick: false,
    initialFocus: null,
    onClose: ({ reason }: { reason: string }) => { if (reason === 'escape' && state.sheetOpen) applyClosed(); },
  });
  function openSheet(open: boolean) {
    if (!open) {
      if (ctrl.isOpen()) ctrl.close({ restoreFocus: false });
      applyClosed();
      return;
    }
    state.sheetOpen = true;
    state.remarksSig = '';
    state.composerSig = '';
    if (!ctrl.isOpen()) ctrl.open({ focus: false });
    drawRemarks();
    focusInput();
    syncBack();
  }
  return { openSheet, destroySheet: () => ctrl.destroy() };
}

function withdrawDecision(c: Element) { const d = c.querySelector(':scope > .trv-dec'); if (d) d.remove(); }

/** What the page draws with: the screen, and the sheets it opens. */
export type PageContext = MobileContext & { openSheet: (open: boolean) => void, openAnswers: () => void };

function followFinger({ state, turnCard }: MobileContext, stack: HTMLElement) {
  let departure = (null as { x: number, y: number, id: number, bouge: boolean } | null);
  // Let horizontally scrollable tables/code keep pointer gestures.
  const wide = (el: Element) => {
    for (let x = (el as Element | null); x && x !== stack; x = x.parentElement) {
      if (x.scrollWidth > x.clientWidth + 1 && /auto|scroll/.test(getComputedStyle(x).overflowX)) return true;
    }
    return false;
  };
  stack.addEventListener('pointerdown', (ev) => {
    if (ev.pointerType === 'mouse' || (state.mode !== 'mobile' && !state.oneAtATime) || isInPreparation(state.doc)) return;
    // Allow swipe/tap gestures to start on attachment image frames.
    const target = (ev.target as Element);
    const blocked = target.closest && target.closest('button, a, textarea, input');
    if ((blocked && !blocked.classList.contains('attachment-frame')) || wide(target)) { departure = null; return; }
    departure = { x: ev.clientX, y: ev.clientY, id: ev.pointerId, bouge: false };
  });
  stack.addEventListener('pointermove', (ev) => {
    if (!departure || departure.id !== ev.pointerId) return;
    const c = (stack.querySelector('.trv-card') as HTMLElement | null);
    const dx = ev.clientX - departure.x;
    if (!isTouch(dx, ev.clientY - departure.y)) departure.bouge = true;
    if (c && Math.abs(dx) > 12) c.style.setProperty('transform', `translateX(${dx}px)`);
  });
  const fingerEnd = (ev: PointerEvent) => {
    if (!departure || departure.id !== ev.pointerId) return;
    const g = ev.type === 'pointercancel' ? null : swiped(ev.clientX - departure.x, ev.clientY - departure.y);
    const moves = departure.bouge || !isTouch(ev.clientX - departure.x, ev.clientY - departure.y);
    departure = null;
    const c = (stack.querySelector('.trv-card') as HTMLElement | null);
    if (c) c.style.removeProperty('transform');
    // Swallow click after pointer move so short swipes never open the viewer.
    if (moves) {
      const swallowed = (e: Event) => { e.stopPropagation(); e.preventDefault(); };
      stack.addEventListener('click', swallowed, { capture: true, once: true });
      setTimeout(() => stack.removeEventListener('click', swallowed, { capture: true }), 400);
    }
    if (g) turnCard(g);
  };
  stack.addEventListener('pointerup', fingerEnd);
  stack.addEventListener('pointercancel', fingerEnd);
}

function drawSectionTitle({ state, mSec, brs, readOnlyReasonFor, blockActions, chooseHeader, sectionAttachment }: MobileContext, v: DeckView, b: ScreenBlock | null) {
    const s = b && v.sections.find((x) => x.blocks.includes(b));
    clear(mSec);
    mSec.hidden = !(s && s.head);
    if (s && s.head) {
      const remainder = headerBody(s.head);
      const n = (s.head.remarks || []).length;
      const secRo = readOnlyReasonFor(s.head);
      const secRqState = blockCommentButtonState({ readOnlyReason: secRo, remarkCount: n });
      const rq = h('button', { class: 'trv-rq trv-m-sec-rq', type: 'button', disabled: secRqState.disabled,
        title: secRo ? secRqState.title : tp('te.sec_remarks_tip'),
        'aria-label': `${tp('te.sec_remarks_tip')} : ${remarksLabel(n)}` },
        ic('bulle'), n ? String(n) : null, brs.has(s.head.id) ? h('i', { class: 'trv-rq-br', 'aria-hidden': 'true' }) : null);
      const id = s.head.id;
      rq.addEventListener('click', () => {
        if (secRqState.mode === 'disabled') return;
        state.target = id;
        state.composerSig = '';
        chooseHeader(id);
      });
      mSec.append(...[h('div', { class: 'trv-m-sec-t' }, h('b', { text: s.title }), blockActions(s.head), rq),
        remainder ? h('div', { class: 'msg-body trv-md' }, renderText(remainder)) : null,
        sectionAttachment(s.head)].filter(Boolean));
    }
}

function writtenChoices({ decide }: MobileContext, { b, ch, frozen, roReason }: { b: ScreenBlock, ch: DeckChoice[], frozen: boolean, roReason: string }) {
    const mChoice = h('div', { class: `trv-choice-m${ch.length > 4 ? ' n3' : ''}`, role: 'group', 'aria-label': tp('te.decide_aria') },
      ch.map((c, i) => {
        const on = b.status === c.key;
        const reco = c.key === recommendedKey(b);
        const x = h('button', { class: `trv-choice-b st-${statusClass(c.key)}${reco ? ' reco' : ''}${on ? ' on' : ''}`, type: 'button', 'aria-pressed': String(on),
          disabled: frozen, title: verdictButtonTitle({ choiceLabel: reco ? tp('te.choice_recommended', { label: c.label }) : c.label, isActive: on, readOnlyReason: roReason }), dataset: { f: `o-st-${c.key}` } },
        h('kbd', { class: 'trv-dec-k', 'aria-hidden': 'true', text: choiceShortcut(c, i, ch) }), h('span', { text: c.label }),
        reco ? h('span', { class: 'trv-advice', text: tp('pt.recommended_badge') }) : null);
        x.addEventListener('click', () => decide(b.id, c.key, true));
        return x;
      }));
  return mChoice;
}

function fitChoices({ actionsM, stack, row1, mChoice, rqB, answers }: { actionsM: HTMLElement, stack: HTMLElement, row1: HTMLElement, mChoice: HTMLElement, rqB: HTMLElement, answers: HTMLElement }) {
  if (typeof actionsM.getBoundingClientRect !== 'function') return;
  row1.classList.add('is-row');
  mChoice.classList.add('is-row');
  const oneLine = (el: HTMLElement) => el.offsetHeight <= 1.6 * parseFloat(getComputedStyle(el).fontSize);
  const rowFits = mChoice.scrollWidth <= mChoice.clientWidth + 1 && [...mChoice.querySelectorAll<HTMLElement>('.trv-choice-b')].every((x) => {
    const label = [...x.children].find((c) => c.tagName === 'SPAN' && !c.classList.contains('trv-advice'));
    return x.scrollWidth <= x.clientWidth + 1 && (!label || oneLine((label as HTMLElement)));
  });
  if (!rowFits) {
    row1.classList.remove('is-row');
    mChoice.classList.remove('is-row');
    mChoice.classList.add('is-stack');
    answers.before(rqB);
  }
  const step = choiceStep({ rowFits, stackHeight: actionsM.getBoundingClientRect().height, screenHeight: window.innerHeight });
  if (step !== 'end') return;
  const card = stack.querySelector('.trv-one') || stack.lastElementChild;
  if (card) card.appendChild(mChoice);
  row1.remove();
}

export function arrowRow({ turnCard, openAnswers, answersLabel, atEnd }: { turnCard: (direction: number) => void, openAnswers: () => void, answersLabel: () => string, atEnd: boolean }): { row: HTMLElement, answers: HTMLElement } {
  const nav = (dir: number, icon: string, title: string) => {
    const x = h('button', { class: 'trv-m-nav', type: 'button', title, 'aria-label': title, dataset: { f: `o-nav${dir}` }, disabled: dir > 0 && atEnd }, ic(icon));
    x.addEventListener('click', () => turnCard(dir));
    return x;
  };
  const answers = h('button', { class: 'trv-m-answers', type: 'button', dataset: { f: 'o-answers' } }, answersLabel());
  answers.addEventListener('click', () => openAnswers());
  return { row: h('div', { class: 'trv-m-row2' }, nav(-1, 'retour', tp('te.prev_block_tip')), answers, nav(1, 'suivant', tp('te.next_block_tip'))), answers };
}

export function drawCardButtons(ctx: PageContext, b: ScreenBlock, ch: DeckChoice[]) {
  const { state, actionsM, brs, canWrite, readOnlyReasonFor, readingNote, decidable, turnCard, decide, openSheet, openAnswers, stack, answersLabel } = ctx;
  const n = (b.remarks || []).length;
  const roReason = readOnlyReasonFor(b);
  const rqState = blockCommentButtonState({ readOnlyReason: roReason, remarkCount: n });
  const frozen = !!roReason || state.sending.has(b.id);
  const circle = (
    cls: string, iconEl: Node, label: string,
    what: () => void, extra = {},
  ) => {
    const x = h('button', { class: `trv-circle ${cls}`, type: 'button', dataset: { f: `o-${cls.split(' ')[0]}` }, ...extra },
      h('span', { class: 'trv-circle-c' }, iconEl), h('span', { class: 'trv-circle-l', text: label }));
    x.addEventListener('click', what);
    return x;
  };
  const label = (st: string) => statusLabel(st, ch);
  const status = (st: keyof typeof STATUS_ICON) => {
    const on = b.status === st;
    const reco = st === recommendedKey(b);
    const x = circle(`st-${st}${reco ? ' reco' : ''}${on ? ' on' : ''}`, ic(STATUS_ICON[st]), label(st), () => decide(b.id, st, true),
      { 'aria-pressed': String(on), disabled: frozen,
        title: verdictButtonTitle({ choiceLabel: reco ? tp('te.choice_recommended', { label: label(st) }) : label(st), isActive: on, readOnlyReason: roReason }) });
    if (reco) x.appendChild(h('span', { class: 'trv-advice', text: tp('pt.recommended_badge') }));
    return x;
  };
  const rqB = h('button', { class: `trv-m-rq${brs.has(b.id) ? ' brouillon' : ''}`, type: 'button', disabled: rqState.disabled, title: rqState.title,
    dataset: { f: 'o-rq' },
    'aria-label': tp('te.write_block_aria', { id: b.id, rem: remarksLabel(n) }) + (brs.has(b.id) ? tp('te.a_draft_suffix') : '') },
  ic('bulle'), n ? String(n) : null, brs.has(b.id) ? h('i', { class: 'trv-rq-br', 'aria-hidden': 'true' }) : null);
  rqB.addEventListener('click', () => {
    if (rqState.mode === 'disabled') return;
    state.cardPassage = null;
    state.target = b.id;
    state.composerSig = '';
    openSheet(true);
  });
  const { row: row2, answers } = arrowRow({ turnCard, openAnswers, answersLabel, atEnd: false });
  const note = canWrite() ? null : h('div', { class: 'faint trv-dec-note', text: readingNote(b) });
  const elsewhere = choicesElsewhere(state.doc);
  if (!decidable(b) || elsewhere) {
    answers.before(rqB);
    clear(actionsM).append(...[elsewhere && decidable(b) ? readableChoices(b) : null, row2, note].filter(Boolean));
    return;
  }
  if (byDefault(ch)) {
    const row1 = h('div', { class: 'trv-circles' }, MOBILE_BUTTONS.map(status), status('kept'), rqB);
    clear(actionsM).append(...[row1, row2, note].filter(Boolean));
    return;
  }
  const mChoice = writtenChoices(ctx, { b, ch, frozen, roReason });
  mChoice.classList.add('trv-m-choices');
  const row1 = h('div', { class: 'trv-m-row1' }, mChoice, rqB);
  clear(actionsM).append(...[row1, row2, note].filter(Boolean));
  fitChoices({ actionsM, stack, row1, mChoice, rqB, answers });
}

function createMobilePreparation(ctx: PageContext) {
  const {
    state, stack, mProg, mSom, mSec, filterM, actionsM, words, canWrite, docId, sendRemark, showRefusal,
    card, draw, brs,
  } = ctx;

  // Persistent mobile preparation dock keeps progress and remark field always visible without scrolling.
  const prepHead = h('div', { class: 'trv-m-prep-head' });
  const prepBarSlot = h('div', { class: 'trv-m-prep-bar' });
  const prepSub = h('p', { class: 'trv-m-prep-sub faint' });
  const prepField = h('textarea', { class: 'trv-m-prep-text', rows: '2' });
  const prepSend = h('button', { class: 'btn primary trv-m-prep-send', type: 'button' });
  const prepErr = h('div', { class: 'cmp-stat', role: 'alert' });
  const prepForm = h('div', { class: 'trv-m-prep-form' }, prepField, prepSend);
  const prepDock = h('div', { class: 'trv-m-prep-dock' }, prepHead, prepBarSlot, prepSub, prepForm, prepErr);

  function syncMobilePrepSend() {
    const owner = docOwnerName(state.doc);
    prepSend.textContent = owner ? tp('te.prep_send_to', { owner }) : tp('te.prep_send_owner');
    const draft = brs.readDocument(docId).trim();
    prepSend.disabled = state.busy || state.gestures > 0 || !draft;
    prepField.classList.toggle('mine', !!draft);
  }
  async function sendMobileDraftRemark() {
    if (prepSend.disabled) return;
    const text = prepField.value.trim();
    if (!text) { prepField.focus(); return; }
    state.busy = true;
    clear(prepErr);
    syncMobilePrepSend();
    try {
      await sendRemark(null, null, text);
      if (brs.readDocument(docId).trim() === text) brs.keepDocument(docId, '');
      prepField.value = brs.readDocument(docId);
      const owner = docOwnerName(state.doc);
      textNotice(owner ? tp('te.draft_remark_sent_to', { owner }) : tp('te.draft_remark_sent'));
    } catch (e) {
      showRefusal(prepErr, e);
    } finally {
      state.busy = false;
      if (!state.unmounted) { syncMobilePrepSend(); draw(true); }
    }
  }
  prepField.addEventListener('input', () => { brs.keepDocument(docId, prepField.value); syncMobilePrepSend(); });
  prepField.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); sendMobileDraftRemark(); }
  });
  prepSend.addEventListener('click', sendMobileDraftRemark);

  function drawMobilePreparation(v: DeckView) {
    mSom.hidden = true;
    mProg.hidden = true;
    mSec.hidden = true;
    filterM.hidden = true;
    stack.classList.add('is-preparation');
    actionsM.classList.add('is-preparation');
    const pScroll = stack.scrollTop;
    clear(stack);
    if (!v.cards.length) {
      stack.appendChild(h('p', { class: 'faint trv-empty', text: tp('te.no_blocks_yet', { ce: words().Ce }) }));
    } else {
      for (const b of v.cards) {
        const c = card(b);
        withdrawDecision(c);
        stack.appendChild(c);
      }
    }
    stack.scrollTop = pScroll;
    renderMermaid();
    const head = preparationHead(state.doc, state.blocks);
    const agents = preparationAgentsLabel(preparationOf(state.doc));
    clear(prepHead).append(
      h('span', { class: 'trv-prep-kicker', text: tp('te.prep_kicker') }),
      h('span', { class: 'trv-m-prep-count', text: [head.label, agents].filter(Boolean).join(' · ') }),
    );
    clear(prepBarSlot);
    if (head.bar.length) prepBarSlot.appendChild(buildProgressBar(head.bar, head.label));
    prepSub.textContent = tp('te.prep_nothing_asked');
    prepForm.hidden = !canWrite();
    if (prepField !== document.activeElement) prepField.value = brs.readDocument(docId);
    prepField.placeholder = tp('te.prep_remark_ph');
    prepField.setAttribute('aria-label', tp('te.prep_remark_aria'));
    syncMobilePrepSend();
    if (prepDock.parentNode !== actionsM) clear(actionsM).appendChild(prepDock);
  }

  return drawMobilePreparation;
}

function createPage(ctx: PageContext) {
  const {
    state, stack, mProg, mSom, mSec, filterM, actionsM, block, choice, words, canWrite,
    banner, draftBanner, card, aShow, ids, choose, draw, brs, turnCard, openAnswers, answersLabel,
  } = ctx;
  const endRow = () => arrowRow({ turnCard, openAnswers, answersLabel, atEnd: true }).row;

  const drawMobilePreparation = createMobilePreparation(ctx);

  function drawEnd() {
    const f = stackBottom(aShow(), state.later, choice(), state.reader?.remaining);
    mSec.hidden = true;
    const review = (id: number) => { state.atEnd = false; state.filter = 'tout'; choose(id, false); };
    const takeBack = h('button', { class: 'btn trv-end-b', type: 'button', text: tp('te.review_start'), dataset: { f: 'fin' } });
    takeBack.addEventListener('click', () => { state.atEnd = false; const l = ids(); if (l.length) review(l[0]); else draw(true); });
    const where = answerElsewhere(state.doc);
    if (where) {
      stack.appendChild(h('div', { class: 'trv-end' }, whereToAnswer(where), takeBack));
      clear(actionsM).append(endRow());
      return;
    }
    const lines = answerLines(state.blocks, state.doc && state.doc.pending_remark_ids, typedBlockIds(state.blocks, (id) => brs.read(id)));
    if (lines.length) {
      stack.appendChild(h('div', { class: 'trv-end' }, answerList(lines, review), takeBack));
      clear(actionsM).append(endRow());
      return;
    }
    stack.appendChild(h('div', { class: 'trv-end' },
      h('span', { class: 'trv-end-ic', 'aria-hidden': 'true' }, ic('ok')),
      h('h3', { text: f.title }),
      f.subtitle ? h('p', { class: 'faint', text: f.subtitle }) : null,
      f.later.length ? h('div', { class: 'trv-end-l' },
        h('div', { class: 'trv-kicker', text: `${tp('te.later_cap')} · ${f.later.length}` }),
        f.later.map((x) => {
          const l = h('button', { class: 'trv-end-x', type: 'button' }, h('span', { class: 'trv-num', text: `#${x.id}` }), h('span', { text: shortName(x) }));
          l.addEventListener('click', () => review(x.id));
          return l;
        })) : null,
      takeBack));
    clear(actionsM).append(endRow());
  }

  function drawMobile(v: DeckView) {
    if (isInPreparation(state.doc)) {
      drawMobilePreparation(v);
      return;
    }
    stack.classList.remove('is-preparation');
    actionsM.classList.remove('is-preparation');
    mSom.hidden = true;
    const list = v.cards.map((b) => b.id);
    const b = block(state.current);
    const ch = blockChoices(choiceHolder(b));
    const bi = summary(state.blocks, choice());
    const later = stackBottom(state.blocks, state.later, choice()).later.length;
    const toDecide = bi.total > 0;
    clear(mProg);
    mProg.hidden = false;
    mProg.append(
      h('span', { text: b ? tp('te.block_pos', { pos: positionLabel(list, b.id) }) : tn('docs.blocks', list.length) }),
      ...(toDecide ? [h('div', { class: 'trv-prog', role: 'img', 'aria-label': tn('trv.blocks_decided_of', bi.decided, { total: bi.total }) },
        bi.parts.map((p) => h('i', { class: p.cssClass, style: `width:${p.pct}%` }))),
      h('span', { text: later ? tp('te.n_later', { n: later }) : tp('te.bilan_decided', { b: summaryLabel(bi) }) })] : []));
    const ban = banner(v);
    const banBr = draftBanner(v);
    clear(filterM);
    const filterTop = v.cards.length ? [ban, banBr].filter(Boolean) : [];
    filterM.hidden = !filterTop.length;
    filterM.append(...(filterTop as Node[]));
    drawSectionTitle(ctx, v, b);
    // Preserve scroll position when redrawing the same card; reset for a new card.
    const pScroll = stack.scrollTop;
    const sameCard = !!b && !state.atEnd && stack.dataset.bloc === String(b.id);
    stack.dataset.bloc = b && !state.atEnd ? String(b.id) : '';
    clear(stack);
    if (state.atEnd) { drawEnd(); return; }
    if (!b) {
      if (state.blocks.length && ban) stack.append(...([ban, banBr].filter(Boolean) as Node[]));
      else stack.appendChild(h('p', { class: 'faint trv-empty', text: state.blocks.length
        ? tp('te.no_block_show') : tp('te.no_blocks_yet', { ce: words().Ce }) }));
      clear(actionsM);
      return;
    }
    const c = card(b);
    c.classList.add('trv-one');
    withdrawDecision(c);
    stack.appendChild(c);
    stack.scrollTop = sameCard ? pScroll : 0;
    setTimeout(() => { delete stack.dataset.sens; }, 250);
    renderMermaid();
    drawCardButtons(ctx, b, ch);
  }

  return drawMobile;
}

function createBlockTargets({ state, center, block, panelOf, words, choose, draw, drawRemarks, focusInput, ids, visible }: MobileContext) {
  function withdrawChip() {
    state.target = null;
    state.composerSig = '';
    drawRemarks();
    focusInput();
  }

  function blockChip(b: ScreenBlock) {
    const x = h('button', { class: 'trv-chip', type: 'button',
      'aria-label': tp('te.chip_remove_aria', { id: b.id }),
      title: tp('te.chip_remove_tip', { le: words().le }) },
    h('span', { text: chipLabel(b.id) }),
    h('span', { class: 'trv-chip-x', 'aria-hidden': 'true', text: '✕' }));
    x.addEventListener('click', () => withdrawChip());
    return x;
  }

  function showBlock(id: number) {
    const b = block(id);
    if (!b) return;
    state.atEnd = false;
    const seen = ids().includes(panelOf(id))
      || (isHeader(b) && visible().sections.some((s) => s.head && s.head.id === id));
    const first = state.oneAtATime && isHeader(b) && !ids().includes(id)
      ? visible().sections.find((s) => s.head && s.head.id === id)?.blocks[0] : null;
    if (first) { choose(first.id, false); return; }
    // Clear active filter and sinceFeedback when jumping to a block from discussion.
    if (!seen) { state.filter = 'tout'; state.sinceFeedback = false; }
    if (isHeader(b) && !(state.mode === 'mobile' && ids().includes(id))) {
      state.sectionHeader = id;
      draw();
      const el = center.querySelector(`[data-bloc="${id}"]`);
      if (el && el.scrollIntoView) el.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    } else choose(id, true);
  }

  function blockLink(id: number) {
    const b = block(id);
    const btn = h('button', { class: 'trv-on', type: 'button', text: onBlockLabel(id, b ? shortName(b) : '') });
    btn.addEventListener('click', () => showBlock(id));
    return btn;
  }

  return { blockChip, showBlock, blockLink };
}

export function createDeckMobile(ctx: MobileContext) {
  followFinger(ctx, ctx.stack);
  followFinger(ctx, ctx.center);
  const answers = createAnswerSheet(ctx);
  const { openSheet, destroySheet } = createMobileSheetController({ ...ctx, closeAnswers: answers.close });
  const openAnswers = () => answers.open(() => openSheet(false));
  const drawMobile = createPage({ ...ctx, openSheet, openAnswers });
  const { blockChip, showBlock, blockLink } = createBlockTargets(ctx);
  return { drawMobile, openSheet, destroySheet: () => { answers.destroy(); destroySheet(); }, closeAnswers: answers.close, openAnswers, blockChip, showBlock, blockLink };
}
