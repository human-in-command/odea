/*
 * Odea v2 — decks-screen-mobile.js: mobile single-card deck rendering, end-of-pile
 * screen, discussion bottom sheet, and block chip/navigation helpers extracted from
 * decks-screen.js.
 */

import { clear, h } from '../core/core.js';
import { bindDialog } from '../core/dialog.js';
import { renderText, renderMermaid } from '../messages/messages.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import {
  summary, blockChoices, statusClass, headerBody, isHeader, isSection, isTouch, swiped,
  stackBottom, summaryLabel, positionLabel, chipLabel, remarksLabel, statusLabel,
  onBlockLabel, choiceShortcut, blockCommentButtonState, verdictButtonTitle,
} from './decks-pure.js';
import { answerElsewhere, answerLines, choicesElsewhere, recommendedKey, typedBlockIds } from './decks-answer-pure.js';
import { choiceStep } from './decks-phone-pure.js';
import { answerList, whereToAnswer } from './decks-screen-answer.js';
import { STATUS_ICON, MOBILE_BUTTONS, byDefault, ic, shortName, readableChoices } from './decks-screen-shared.js';
import { choiceHolder } from './decks-screen-work.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-screen-work.js').ScreenBlock} ScreenBlock */
/** @typedef {import('./decks-screen-work.js').DeckWords} DeckWords */
/** @typedef {import('./decks-screen-work.js').DeckDrafts} DeckDrafts */
/** @typedef {import('./decks-blocks-pure.js').DeckView} DeckView */
/** @typedef {import('./decks-blocks-pure.js').DeckSection} DeckSection */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */

/**
 * What the phone screen draws with.
 * @typedef {{
 *   state: DeckState, center: HTMLElement, stack: HTMLElement, sheet: HTMLElement,
 *   selBar: HTMLElement, mProg: HTMLElement, mSom: HTMLElement, mSec: HTMLElement,
 *   filterM: HTMLElement, actionsM: HTMLElement, brs: DeckDrafts,
 *   block: (id: number | null) => ScreenBlock | null, panelOf: (id: number) => number,
 *   choice: () => DeckChoice[], words: () => DeckWords, canWrite: () => boolean,
 *   openView: (view: string) => void,
 *   banner: (view: DeckView) => Node | null, draftBanner: (view: DeckView) => Node | null,
 *   readOnlyReasonFor: (block?: ScreenBlock | null) => string,
 *   chooseHeader: (id: number) => void, blockActions: (block: ScreenBlock) => Node | null,
 *   sectionAttachment: (head: ScreenBlock) => Node | null, card: (block: ScreenBlock) => HTMLElement,
 *   decide: (id: number, clicked: string, advance: boolean) => void, doLater: () => void,
 *   readingNote: (block?: ScreenBlock | null) => string,
 *   decidable: (block: ScreenBlock | null) => boolean, turnCard: (direction: number) => void,
 *   aShow: () => ScreenBlock[], ids: () => number[], visible: () => DeckView,
 *   choose: (id: number, scroll: boolean) => void, draw: (force?: boolean) => void,
 *   drawRemarks: () => void, focusInput: () => void, syncBack: () => void,
 *   answersLabel: () => string, answerEl: HTMLElement,
 * }} MobileContext
 */

/**
 * The answers of a phone: the column of a computer, as a sheet from the bottom (#2404). Escape,
 * a touch outside and the back gesture close it; the focus goes back to its button.
 * @param {{ answerEl: HTMLElement, actionsM: HTMLElement, state: DeckState, syncBack: () => void, draw: (force?: boolean) => void, answersLabel: () => string }} ctx
 */
function createAnswerSheet({ answerEl, actionsM, state, syncBack, draw, answersLabel }) {
  const ctrl = bindDialog({
    label: tp('te.answer_aria'),
    modal: false,
    closeOnOutsideClick: true,
    outsideIgnore: '.trv-m-answers',
    bindTriggerClick: false,
    initialFocus: () => /** @type {HTMLElement | null} */ (answerEl.querySelector('.trv-ans-close')),
    onClose: () => {
      answerEl.removeAttribute('role');
      answerEl.removeAttribute('aria-label');
      state.answersOpen = false;
      state.sheetOpen = false;
      syncBack();
      const again = /** @type {HTMLElement | null} */ (actionsM.querySelector('[data-f="o-answers"]'));
      if (again) {
        again.textContent = answersLabel();
        again.focus({ preventScroll: true });
      }
    },
  });
  return {
    /** @param {() => void} closeRemarks the remark sheet is closed first: one sheet at a time */
    open(closeRemarks) {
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

/** @param {{ sheet: HTMLElement, stack: HTMLElement, state: DeckState, syncBack: () => void, drawRemarks: () => void, focusInput: () => void, closeAnswers: () => void }} ctx */
function createMobileSheetController({ sheet, stack, state, syncBack, drawRemarks, focusInput, closeAnswers }) {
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
    onClose: (/** @type {{ reason: string }} */ { reason }) => { if (reason === 'escape' && state.sheetOpen) applyClosed(); },
  });
  function openSheet(/** @type {boolean} */ open) {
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

// On phones, the card buttons are at the bottom of the screen: the card keeps the rest.
function withdrawDecision(/** @type {Element} */ c) { const d = c.querySelector(':scope > .trv-dec'); if (d) d.remove(); }

/** What the page draws with: the screen, and the sheets it opens. @typedef {MobileContext & { openSheet: (open: boolean) => void, openAnswers: () => void }} PageContext */

/**
 * The finger: the card follows it, then turns or comes back.
 * @param {MobileContext} ctx
 */
function followFinger({ stack, state, turnCard }) {
  let departure = /** @type {{ x: number, y: number, id: number, bouge: boolean } | null} */ (null);
  // a table or a code block wider than the card keeps the finger to scroll sideways
  const wide = (/** @type {Element} */ el) => {
    for (let x = /** @type {Element | null} */ (el); x && x !== stack; x = x.parentElement) {
      if (x.scrollWidth > x.clientWidth + 1 && /auto|scroll/.test(getComputedStyle(x).overflowX)) return true;
    }
    return false;
  };
  stack.addEventListener('pointerdown', (ev) => {
    if (ev.pointerType === 'mouse' || state.mode !== 'mobile') return;
    // the image (viewer button) lets the gesture go: a simple tap enlarges it, a swipe
    // turns
    const target = /** @type {Element} */ (ev.target);
    const blocked = target.closest && target.closest('button, a, textarea, input');
    if ((blocked && !blocked.classList.contains('attachment-frame')) || wide(target)) { departure = null; return; }
    departure = { x: ev.clientX, y: ev.clientY, id: ev.pointerId, bouge: false };
  });
  stack.addEventListener('pointermove', (ev) => {
    if (!departure || departure.id !== ev.pointerId) return;
    const c = /** @type {HTMLElement | null} */ (stack.querySelector('.trv-card'));
    const dx = ev.clientX - departure.x;
    if (!isTouch(dx, ev.clientY - departure.y)) departure.bouge = true;
    if (c && Math.abs(dx) > 12) c.style.setProperty('transform', `translateX(${dx}px)`);
  });
  const fingerEnd = (/** @type {PointerEvent} */ ev) => {
    if (!departure || departure.id !== ev.pointerId) return;
    const g = ev.type === 'pointercancel' ? null : swiped(ev.clientX - departure.x, ev.clientY - departure.y);
    const moves = departure.bouge || !isTouch(ev.clientX - departure.x, ev.clientY - departure.y);
    departure = null;
    const c = /** @type {HTMLElement | null} */ (stack.querySelector('.trv-card'));
    if (c) c.style.removeProperty('transform');
    if (moves) { // a swipe, even too short to turn, does not open the viewer
      const swallowed = (/** @type {Event} */ e) => { e.stopPropagation(); e.preventDefault(); };
      stack.addEventListener('click', swallowed, { capture: true, once: true });
      setTimeout(() => stack.removeEventListener('click', swallowed, { capture: true }), 400);
    }
    if (g) turnCard(g);
  };
  stack.addEventListener('pointerup', fingerEnd);
  stack.addEventListener('pointercancel', fingerEnd);
}

/**
 * The title of the section the shown card belongs to, with its remarks and its attachment.
 * @param {MobileContext} ctx
 * @param {DeckView} v
 * @param {ScreenBlock | null} b
 */
function drawSectionTitle({ state, mSec, brs, readOnlyReasonFor, blockActions, chooseHeader, sectionAttachment }, v, b) {
    const s = b && v.sections.find((x) => x.blocks.includes(b));
    clear(mSec);
    mSec.hidden = !(s && s.head);
    if (s && s.head) {
      const remainder = headerBody(s.head);
      const n = (s.head.remarks || []).length;
      const secRo = readOnlyReasonFor(s.head);
      const secRqState = blockCommentButtonState({ readOnlyReason: secRo, remarkCount: n });
      // the section title receives remarks too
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
      // the section attachment (the context image) under its text
      mSec.append(...[h('div', { class: 'trv-m-sec-t' }, h('b', { text: s.title }), blockActions(s.head), rq),
        remainder ? h('div', { class: 'msg-body trv-md' }, renderText(remainder)) : null,
        sectionAttachment(s.head)].filter(Boolean));
    }
}

/**
 * The choices set by the agent, written out.
 * @param {MobileContext} ctx
 * @param {{ b: ScreenBlock, ch: DeckChoice[], frozen: boolean, roReason: string }} shown
 */
function writtenChoices({ decide }, { b, ch, frozen, roReason }) {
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

/**
 * @param {{ actionsM: HTMLElement, stack: HTMLElement, row1: HTMLElement, mChoice: HTMLElement, rqB: HTMLElement, answers: HTMLElement }} o
 */
function fitChoices({ actionsM, stack, row1, mChoice, rqB, answers }) {
  if (typeof actionsM.getBoundingClientRect !== 'function') return;
  row1.classList.add('is-row');
  mChoice.classList.add('is-row');
  const oneLine = (/** @type {HTMLElement} */ el) => el.offsetHeight <= 1.6 * parseFloat(getComputedStyle(el).fontSize);
  const rowFits = mChoice.scrollWidth <= mChoice.clientWidth + 1 && [...mChoice.querySelectorAll('.trv-choice-b')].every((/** @type {HTMLElement} */ x) => {
    const label = [...x.children].find((c) => c.tagName === 'SPAN' && !c.classList.contains('trv-advice'));
    return x.scrollWidth <= x.clientWidth + 1 && (!label || oneLine(/** @type {HTMLElement} */ (label)));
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

/**
 * The row of the arrows and "Your answers": the previous panel, the answers, the next panel
 * (inactive at the end of the pile).
 * @param {{ turnCard: (direction: number) => void, openAnswers: () => void, answersLabel: () => string, atEnd: boolean }} o
 * @returns {{ row: HTMLElement, answers: HTMLElement }}
 */
function arrowRow({ turnCard, openAnswers, answersLabel, atEnd }) {
  const nav = (/** @type {number} */ dir, /** @type {string} */ icon, /** @type {string} */ title) => {
    const x = h('button', { class: 'trv-m-nav', type: 'button', title, 'aria-label': title, dataset: { f: `o-nav${dir}` }, disabled: dir > 0 && atEnd }, ic(icon));
    x.addEventListener('click', () => turnCard(dir));
    return x;
  };
  const answers = h('button', { class: 'trv-m-answers', type: 'button', dataset: { f: 'o-answers' } }, answersLabel());
  answers.addEventListener('click', () => openAnswers());
  return { row: h('div', { class: 'trv-m-row2' }, nav(-1, 'retour', tp('te.prev_block_tip')), answers, nav(1, 'suivant', tp('te.next_block_tip'))), answers };
}

/**
 * @param {PageContext} ctx
 * @param {ScreenBlock} b
 * @param {DeckChoice[]} ch
 */
export function drawCardButtons(ctx, b, ch) {
  const { state, actionsM, brs, canWrite, readOnlyReasonFor, readingNote, decidable, turnCard, decide, openSheet, openAnswers, stack, answersLabel } = ctx;
  const n = (b.remarks || []).length;
  const roReason = readOnlyReasonFor(b);
  const rqState = blockCommentButtonState({ readOnlyReason: roReason, remarkCount: n });
  const frozen = !!roReason || state.sending.has(b.id);
  const circle = (
    /** @type {string} */ cls, /** @type {Node} */ iconEl, /** @type {string} */ label,
    /** @type {() => void} */ what, extra = {},
  ) => {
    const x = h('button', { class: `trv-circle ${cls}`, type: 'button', dataset: { f: `o-${cls.split(' ')[0]}` }, ...extra },
      h('span', { class: 'trv-circle-c' }, iconEl), h('span', { class: 'trv-circle-l', text: label }));
    x.addEventListener('click', what);
    return x;
  };
  const label = (/** @type {string} */ st) => statusLabel(st, ch);
  const status = (/** @type {keyof typeof STATUS_ICON} */ st) => {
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

/**
 * The end of the pile and the phone page of one card.
 * @param {PageContext} ctx
 */
function createPage(ctx) {
  const {
    state, stack, mProg, mSom, mSec, filterM, actionsM, block, choice, words,
    banner, draftBanner, card, aShow, ids, choose, draw, brs, turnCard, openAnswers, answersLabel,
  } = ctx;
  const endRow = () => arrowRow({ turnCard, openAnswers, answersLabel, atEnd: true }).row;

  /**
   * The end of the pile: "Everything is decided.", or what remains, and the blocks put later
   * to come back to.
   */
  function drawEnd() {
    const f = stackBottom(aShow(), state.later, choice());
    mSec.hidden = true;
    const review = (/** @type {number} */ id) => { state.atEnd = false; state.filter = 'tout'; choose(id, false); };
    const takeBack = h('button', { class: 'btn trv-end-b', type: 'button', text: tp('te.review_start'), dataset: { f: 'fin' } });
    takeBack.addEventListener('click', () => { state.atEnd = false; const l = ids(); if (l.length) review(l[0]); else draw(true); });
    // a deck that asks choices ends on the human's answers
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

  function drawMobile(/** @type {DeckView} */ v) {
    mSom.hidden = true;
    const list = v.cards.map((b) => b.id);
    const b = block(state.current);
    const ch = blockChoices(choiceHolder(b));
    const bi = summary(state.blocks, choice());
    const later = stackBottom(state.blocks, state.later, choice()).later.length; // set aside and still to see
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
    // empty: the banners take the card's place
    const filterTop = v.cards.length ? [ban, banBr].filter(Boolean) : [];
    filterM.hidden = !filterTop.length;
    filterM.append(.../** @type {Node[]} */ (filterTop));
    drawSectionTitle(ctx, v, b);
    // the same card redrawn keeps the place where it was being read; another starts at its
    // top
    const pScroll = stack.scrollTop;
    const sameCard = !!b && !state.atEnd && stack.dataset.bloc === String(b.id);
    stack.dataset.bloc = b && !state.atEnd ? String(b.id) : '';
    clear(stack);
    if (state.atEnd) { drawEnd(); return; }
    if (!b) {
      if (state.blocks.length && ban) stack.append(.../** @type {Node[]} */ ([ban, banBr].filter(Boolean)));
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
    // a diagram in the card is drawn as on the desktop: the same pass as the other screens
    renderMermaid();
    drawCardButtons(ctx, b, ch);
  }

  return drawMobile;
}

/**
 * The chip of the remark input, the link to a block, and showing it.
 * @param {MobileContext} ctx
 */
function createBlockTargets({ state, center, block, panelOf, words, choose, draw, drawRemarks, focusInput, ids, visible }) {
  function withdrawChip() {
    state.target = null;
    state.composerSig = '';
    drawRemarks();
    focusInput();
  }

  /** The "on block #N ✕" chip: removing it brings the input back to the document. */
  function blockChip(/** @type {ScreenBlock} */ b) {
    const x = h('button', { class: 'trv-chip', type: 'button',
      'aria-label': tp('te.chip_remove_aria', { id: b.id }),
      title: tp('te.chip_remove_tip', { le: words().le }) },
    h('span', { text: chipLabel(b.id) }),
    h('span', { class: 'trv-chip-x', 'aria-hidden': 'true', text: '✕' }));
    x.addEventListener('click', () => withdrawChip());
    return x;
  }

  /** Scroll to the block and highlight it. The input does not change. */
  function showBlock(/** @type {number} */ id) {
    const b = block(id);
    if (!b) return;
    state.atEnd = false;
    const seen = ids().includes(panelOf(id))
      || (isHeader(b) && visible().sections.some((s) => s.head && s.head.id === id));
    // a block from before the feedback, targeted from the discussion: everything comes back
    if (!seen) { state.filter = 'tout'; state.sinceFeedback = false; }
    if (isHeader(b) && !(state.mode === 'mobile' && ids().includes(id))) {
      state.sectionHeader = id;
      draw();
      const el = center.querySelector(`[data-bloc="${id}"]`);
      if (el && el.scrollIntoView) el.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    } else choose(id, true);
  }

  function blockLink(/** @type {number} */ id) {
    const b = block(id);
    const btn = h('button', { class: 'trv-on', type: 'button', text: onBlockLabel(id, b ? shortName(b) : '') });
    btn.addEventListener('click', () => showBlock(id));
    return btn;
  }

  return { blockChip, showBlock, blockLink };
}

/** @param {MobileContext} ctx */
export function createDeckMobile(ctx) {
  followFinger(ctx);
  const answers = createAnswerSheet(ctx);
  const { openSheet, destroySheet } = createMobileSheetController({ ...ctx, closeAnswers: answers.close });
  const openAnswers = () => answers.open(() => openSheet(false));
  // the page is drawn with the sheet it opens
  const drawMobile = createPage({ ...ctx, openSheet, openAnswers });
  const { blockChip, showBlock, blockLink } = createBlockTargets(ctx);
  return { drawMobile, openSheet, destroySheet: () => { answers.destroy(); destroySheet(); }, closeAnswers: answers.close, blockChip, showBlock, blockLink };
}
