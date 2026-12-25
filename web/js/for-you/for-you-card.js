// @ts-check
/*
 * Odea v2 — the user's interface, for-you-card.js:
 * the card of the question "For You" has open, at every width: its content and its form, the
 * gestures under it ("Later", "Remind me", "Open the thread", "Next"), Enter and Escape.
 *
 * Never imports `for-you.js` or `for-you-frieze.js`.
 */

import { $, $$, api, sessionAddress, clear, h, navigate, sessionStyle } from '../core/core.js';
import { refNodes, refPlainText, renderText } from '../messages/messages.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { t } from '../i18n/i18n.js';
import {
  cardAction, questionSignature, questionAuthor as questionCardAuthor, enterSends,
  afterWithdrawal, currentItem, splitOption, keepAlive, selectionState,
  initials, stackOrder, later, bringBackLate, following, questionTitle, optionButtonState,
} from './for-you-pure.js';
import {
  PHONE, ptState, ptSave, readLater, writeLater, forYouCorner, doIcon, shortAge, authorSmall,
  doQuestionAuthor, questionAuthor, goalOf, threadBut,
} from './for-you-shared.js';
import { sendLabel } from './for-you-send-pure.js';
import { armSwipe } from './for-you-swipe.js';
import { canSwipeRight } from './for-you-swipe-pure.js';
import { departureLine, holdButton } from './auto-answers.js';
import { deckCard } from './for-you-deck.js';
import { deckEntries, deckSignature } from './for-you-deck-pure.js';

/** @typedef {import('./for-you-sections-pure.js').Question} Question */
/** @typedef {import('./for-you-deck-pure.js').DeckEntry} DeckEntry */

/**
 * The badge of an author: their initials, in the color of their session.
 * @param {Question} q
 */
function authorPill(q) {
  return h('span', { class: 'pt-av', 'aria-hidden': 'true', text: initials(doQuestionAuthor(q)),
    style: sessionStyle(q.author_session_code, q.author_repo) });
}

/**
 * Draws the card of the current question and its gestures. The card stays in place while its
 * question has not changed (node, typed text, formulas); only another question enters.
 * @param {HTMLElement} zone
 */
export function drawCard(zone) {
  const beforeAbove = $('.pt-card.above', zone);
  const before = beforeAbove && !beforeAbove.style.transform
    ? { rid: Number(beforeAbove.dataset.rid), sig: beforeAbove.dataset.sig } : null;
  const beforeActions = $('.pt-actions', zone);
  /** @type {{questions: Question[], all_questions?: Question[]}} */
  const data = ptState.data || { questions: [] };
  const decks = deckEntries(data);
  const aliveOnes = [...data.questions.filter((q) => !ptState.done.has(q.request_id)), ...decks];
  const allAlive = [...(data.all_questions || data.questions).filter((q) => !ptState.done.has(q.request_id)), ...decks];
  const laterIds = keepAlive(readLater(), allAlive.map((q) => q.request_id));
  if (ptState.data && !ptState.err) writeLater(laterIds);
  const { toDecide, later: laterList } = stackOrder(aliveOnes, laterIds, true);
  ptState.order = toDecide.map((q) => q.request_id);
  ptState.current = currentItem(ptState.order, ptState.current);
  const here = toDecide.find((q) => q.request_id === ptState.current) || null;
  const facts = ptState.done.size;
  const sig = !here ? null : 'deck' in here ? deckSignature(here.deck) : questionSignature(here, goalOf(here.thread_id));
  const action = cardAction(before, here ? { rid: here.request_id, sig } : null);
  if (action === 'garder') { beforeAbove.remove(); if (beforeActions) beforeActions.remove(); }
  clear(zone);

  if (here) {
    const card = action === 'garder' ? beforeAbove : 'deck' in here ? deckCard(here) : decisionCard(here, zone);
    if (action !== 'garder' && 'deck' in here) armSwipe(card, { onLeft: () => putLater(zone) });
    card.dataset.sig = sig;
    if (action === 'entrer') {
      card.classList.add('entree');
      card.addEventListener('animationend', () => card.classList.remove('entree'), { once: true });
    }
    zone.appendChild(h('div', { class: 'pt-scene' }, card));
    if (action === 'garder' && beforeActions) {
      $('.pt-g.suiv', beforeActions).disabled = nothingElse();
      zone.appendChild(beforeActions);
    } else zone.appendChild(cardActions(here, zone));
  } else if (facts || laterList.length) {
    zone.appendChild(h('div', { class: 'pt-scene fin' }, stackBottom(facts, laterList.length, zone)));
  }
  ptState.callbacks.stackDrawn?.();
}

/**
 * The end tick: nothing left to decide now, what was decided here and what is kept for later.
 * @param {number} facts
 * @param {number} laterN
 * @param {HTMLElement} zone
 */
function stackBottom(facts, laterN, zone) {
  const title = tp(laterN ? 'pt.pile_done_now' : 'pt.pile_all_done');
  const text = laterN ? tn('pt.kept_for_later', laterN) + (facts ? `, ${tn('pt.decided_here', facts)}` : '.')
    : tn('pt.decided_here', facts);
  return h('div', { class: 'pt-end' },
    h('div', { class: 'pt-end-halo' }, doIcon('coche')),
    h('h2', { class: 'pt-end-t', text: title }),
    h('p', { class: 'pt-end-p', text: text }),
    // under 1280 px, the action that takes back what was put later
    laterN ? h('button', { class: 'btn pt-end-resume', type: 'button', onclick: () => resumeLater(zone),
      text: tp('pt.resume_later', { quoi: tn('pt.later_q_phrase', laterN) }) }) : null);
}

/** Everything put later comes back; with nothing shown, the first set aside goes first. */
function resumeLater(/** @type {HTMLElement} */ zone) {
  const ids = readLater();
  writeLater([]);
  if (ptState.current == null || !ptState.order.includes(ptState.current)) ptState.current = ids[0] ?? null;
  travel(() => drawCard(zone));
}

/** A move of the list around a redraw of the card; without a list, the redraw alone. */
function travel(/** @type {() => void} */ change) {
  if (ptState.callbacks.travelPile) ptState.callbacks.travelPile(change);
  else change();
}

const nextOrder = () => [...ptState.order].reverse();

function nothingElse() {
  const permissions = /** @type {{permissions?: unknown[] | null}} */ (ptState.data || {}).permissions;
  return ptState.order.length < 2 && !(permissions && permissions.length);
}

/**
 * "Later" or "Next" on the card.
 * @param {'tard' | 'suivante'} direction
 * @param {HTMLElement} zone
 */
function push(direction, zone) {
  const rid = ptState.current;
  if (rid == null) return;
  if (direction === 'tard') {
    const openForm = $('.pt-card.above .pt-free .pt-q', zone);
    if (openForm) ptSave(rid, openForm);
  }
  const next = ptState.callbacks.followingRow?.(rid);
  if (direction === 'tard') {
    writeLater(later(readLater(), rid));
    ptState.callbacks.offerLaterUndo?.(rid);
  }
  if (next) {
    ptState.callbacks.leaveFor(next);
    return;
  }
  ptState.current = direction === 'tard' ? afterWithdrawal(nextOrder(), rid) : following(nextOrder(), rid);
  travel(() => drawCard(zone));
}

const putLater = (/** @type {HTMLElement} */ zone) => push('tard', zone);

/**
 * The gestures under the answers: later, remind me, open the thread, more, next. On a narrow
 * screen "open the thread" and the less used ones sit behind "more".
 * @param {Question | DeckEntry} q
 * @param {HTMLElement} zone
 */
function cardActions(q, zone) {
  const action = (/** @type {string} */ cls, /** @type {string} */ label,
    /** @type {Parameters<typeof doIcon>[0]} */ icon, /** @type {() => void} */ f, /** @type {boolean} */ off = false) => h('button', { class: `pt-g ${cls}`, type: 'button',
    disabled: off || null, onclick: f }, h('span', { class: 'pt-circle' }, doIcon(icon)), h('span', { text: label }));
  const openThread = () => navigate(`/threads/${q.thread_id}`);
  const row = h('div', { class: 'pt-actions' },
    action('tard', t('pt.later'), 'tard', () => putLater(zone)),
    'deck' in q ? null : remindAction(q, zone), // a reminder is kept on a request
    action('fil', t('pt.open_thread'), 'fil', openThread),
    moreAction(openThread),
    action('suiv', t('pt.next_card'), 'suiv', () => push('suivante', zone), nothingElse()));
  // A card about to be answered automatically shows when it leaves (at the top), and "I'll answer" takes it.
  if ('deck' in q || !q.auto_departs_at) return row;
  return h('div', { class: 'pt-autos' }, holdButton(q), row);
}

/**
 * "•••": open the thread, and the gestures of the form that have no room on a narrow screen.
 * Each entry presses the button of the form, so both do the same.
 * @param {() => void} openThread
 */
function moreAction(openThread) {
  const menu = h('div', { class: 'pt-more-menu', role: 'menu', hidden: true });
  const button = h('button', { class: 'pt-g plus', type: 'button', 'aria-expanded': 'false', 'aria-haspopup': 'menu',
    'aria-label': tp('te.more_actions') }, h('span', { text: '•••' }));
  const show = (/** @type {boolean} */ open) => {
    menu.hidden = !open;
    button.setAttribute('aria-expanded', String(open));
  };
  const entry = (/** @type {string} */ label, /** @type {() => void} */ run) => h('button', { type: 'button', role: 'menuitem', text: label,
    onclick: () => { show(false); run(); } });
  button.addEventListener('click', () => {
    if (!menu.hidden) { show(false); return; }
    const card = button.closest('.pt-card');
    const proxies = card ? [...card.querySelectorAll('.pt-qhead .pt-multi-b, .pt-qhead .pt-relance, .pt-qhead .pt-close')] : [];
    clear(menu).append(entry(t('pt.open_thread'), openThread),
      ...proxies.map((p) => entry(p.textContent || '', () => /** @type {HTMLElement} */ (p).click())));
    show(true);
    closeMoreOutside();
  });
  return h('div', { class: 'pt-more-wrap', onkeydown: (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key !== 'Escape' || menu.hidden) return;
    ev.stopPropagation();
    show(false);
    button.focus();
  } }, button, menu);
}

let outsideArmed = false;

/** A press anywhere else closes an open "•••" menu. */
function closeMoreOutside() {
  if (outsideArmed) return;
  outsideArmed = true;
  document.addEventListener('pointerdown', (ev) => {
    const target = /** @type {Element} */ (ev.target);
    if (target.closest?.('.pt-more-wrap')) return;
    for (const menu of document.querySelectorAll('#view-pourtoi .pt-more-menu:not([hidden])')) {
      /** @type {HTMLElement} */ (menu).hidden = true;
      menu.previousElementSibling?.setAttribute('aria-expanded', 'false');
    }
  });
}

/**
 * An answer sent from here (option tapped, form, closing): the card advances if it was the
 * one shown. Also from the thread screen, where the hidden card follows.
 * @param {number} rid
 */
export function afterCard(rid) {
  const zone = $('#view-pourtoi .pt-stack');
  if (!zone) return;
  const aboveWas = ptState.current === rid;
  if (aboveWas) ptState.current = afterWithdrawal(nextOrder(), rid);
  const next = () => { if (zone.isConnected) { drawCard(zone); ptState.callbacks.ptUpdateOnPlace(); } };
  const card = $(`.pt-card.above[data-rid="${rid}"]`, zone);
  if (card && aboveWas) setTimeout(() => travel(next), 450);
  else next();
}

/**
 * The boxes, field and send button of the form of a decision card.
 * @typedef {object} CardForm
 * @property {HTMLElement} form
 * @property {HTMLButtonElement} button
 * @property {HTMLTextAreaElement} field
 */

/**
 * The boxes of a card form, in the order of the options.
 * @param {HTMLElement} form
 * @returns {HTMLInputElement[]}
 */
const slots = (form) => $$('.pt-opt input', form);

/** @param {HTMLElement} form */
const checkedList = (form) => slots(form).map((b, i) => (b.checked ? i : -1)).filter((i) => i >= 0);

/**
 * The options as large buttons in three columns; null without options.
 * @param {Question} q
 * @param {string[]} options
 * @param {(i: number) => void} touchOption
 */
function optionButtons(q, options, touchOption) {
  if (!options.length) return null;
  return h('div', { class: 'pt-copts' }, options.map((o, i) => {
    const d = splitOption(o);
    const reco = q.recommended === i;
    return h('button', { class: 'pt-copt' + (reco ? ' reco' : ''), type: 'button', dataset: { i: String(i) },
      onclick: () => touchOption(i) },
    h('span', { class: 'pt-k', text: String.fromCharCode(65 + i) }),
    h('span', { class: 'pt-copt-t' }, h('span', { class: 'pt-copt-l' }, refNodes(d.title, true)),
      d.detail ? h('span', { class: 'pt-copt-d' }, refNodes(d.detail, true)) : null),
    reco ? h('span', { class: 'pt-advice', text: t('pt.recommended_badge') }) : null);
  }));
}

/**
 * The visual state from the boxes: the chosen option in cyan and the label "Send B" (the
 * state comes from `selectionState`, tested apart).
 * @param {Question} q
 * @param {CardForm} cardForm
 * @param {HTMLElement | null} opts
 * @param {boolean} multi
 */
function updateSelection(q, { form, button }, opts, multi) {
  slots(form).forEach((b, i) => {
    const bt = opts && $(`.pt-copt[data-i="${i}"]`, opts);
    if (!bt) return;
    const st = optionButtonState({ checked: b.checked, multi, index: i, recommended: q.recommended === i });
    bt.classList.toggle('chosen', st.chosen);
    bt.classList.toggle('checked', st.checked);
    const key = $('.pt-k', bt);
    if (key) key.textContent = st.keyText;
    bt.setAttribute('aria-pressed', st.ariaPressed);
    bt.title = tp(st.titleKey);
  });
  const state = selectionState({ checked: checkedList(form), multi });
  if (button) {
    const chosen = !multi && state.o.length ? String.fromCharCode(65 + state.o[0]) : null;
    clear(button);
    const label = sendLabel(ptState.failed.get(q.request_id), chosen);
    button.appendChild(h('span', { text: tp(label.key, label.values) }));
    if (chosen) button.appendChild(h('span', { class: 'pt-env-hint', text: 'Enter · Esc' }));
    button.classList.toggle('with-choice', !!chosen);
  }
}

/**
 * Enter (without Shift) sends from the field. On phones, Enter makes a new line; the button
 * sends.
 * @param {CardForm} cardForm
 */
function armEnter({ field, button }) {
  field.addEventListener('keydown', (ev) => {
    // A held Enter (the one that chose the option) neither sends nor adds lines.
    if (enterSends(ev.key, ev.shiftKey, PHONE.matches)) {
      ev.preventDefault();
      if (enterSends(ev.key, ev.shiftKey, PHONE.matches, ev.repeat)) button.click();
    }
  });
}

/**
 * The top of a card: the stamps a swipe shows, who asks, since when and in which thread.
 * @param {Question} q
 */
function cardTop(q) {
  return [h('div', { class: 'pt-stamp tard', 'aria-hidden': 'true', text: tp('pt.later') }),
    h('div', { class: 'pt-stamp ok', 'aria-hidden': 'true', text: tp('pt.stamp_sent') }),
    h('div', { class: 'pt-cwho', title: q.author_handle ? sessionAddress(questionAuthor(q)) : '' },
      authorPill(q),
      h('b', { class: 'pt-cname', text: doQuestionAuthor(q) }),
      h('button', { class: 'pt-cfil', type: 'button', title: threadBut(q.thread_id),
        text: `· ${q.thread_subject || `fil #${q.thread_id}`}`, onclick: () => navigate(`/threads/${q.thread_id}`) }),
      q.late ? h('span', { class: 'tag pt-late', text: tp('pt.late_tag') }) : null,
      forYouCorner(q, h('span', { class: 'pt-cage', dataset: { rid: String(q.request_id) }, text: shortAge(q) }))),
    authorSmall(questionCardAuthor(q)),
    // The departure sits at the top, where it is read without scrolling a long card.
    'deck' in q || !q.auto_departs_at ? null : departureLine(q)];
}

/**
 * A decision as a card: who, since when and in which thread; the title, the body; the options
 * as large buttons. "Choose, then
 * send": tapping an option selects it (cyan) without sending anything, the text field takes
 * over, the button becomes "Send B"; Enter sends, Escape or a second tap cancels the choice,
 * tapping another option changes it. Below, always: free text and Send (`ptQuestion`), "several choices"
 * (tapping checks) and "close the question". The "several choices" mode and the
 * selection survive a redrawn card, the selection through the draft
 * (`odea.pt.<request_id>`), like the text.
 * @param {Question} q
 * @param {HTMLElement} zone
 * @returns {HTMLElement}
 */
function decisionCard(q, zone) {
  const rid = q.request_id;
  const { title, body } = questionTitle(q.content);
  const stat = h('div', { class: 'pt-qstat', role: 'alert' });
  const bodyEl = body ? h('div', { class: 'pt-cbody pt-qtext' }, renderText(body)) : null;
  /** @type {string[]} */
  const options = q.options || [];
  const form = ptState.callbacks.ptQuestion(q, options.length ? { rows: '2' } : { placeholder: tp('pt.your_opinion'), rows: '4' });
  const cardForm = { form, button: $('.pt-reply .btn.primary', form), field: $('.pt-text', form) };
  const opts = optionButtons(q, options, touchOption);
  const redraw = () => updateSelection(q, cardForm, opts, card.classList.contains('multi'));
  /**
   * Sets the state in the boxes (the draft follows through the change event), redraws, and
   * when one has just chosen, gives the field focus.
   * @param {{o: number[]}} state
   * @param {boolean} [mainTaken]
   */
  function putDown(state, mainTaken) {
    slots(form).forEach((b, i) => {
      const on = state.o.includes(i);
      if (b.checked !== on) { b.checked = on; b.dispatchEvent(new Event('change', { bubbles: true })); }
    });
    redraw();
    if (mainTaken && cardForm.field) cardForm.field.focus();
  }
  function touchOption(/** @type {number} */ i) {
    const multi = card.classList.contains('multi');
    const state = selectionState({ checked: checkedList(form), touched: i, multi });
    // On phones the field does not take the focus: the on-screen keyboard would cover the
    // options.
    putDown(state, !multi && !PHONE.matches && state.o.length > 0);
  }
  /** Leaving "several choices" unchecks everything: a hidden check never leaves. */
  function putMulti(/** @type {boolean} */ yes) {
    card.classList.toggle('multi', yes);
    if (yes) ptState.multi.add(rid);
    else {
      ptState.multi.delete(rid);
      for (const b of slots(form)) if (b.checked) { b.checked = false; b.dispatchEvent(new Event('change', { bubbles: true })); }
    }
    if (multiB) {
      multiB.textContent = yes ? t('pt.single') : t('pt.multi');
      multiB.setAttribute('aria-pressed', String(yes));
    }
    redraw();
  }
  const multiB = options.length > 1 ? h('button', { class: 'pt-multi-b', type: 'button',
    text: t('pt.multi'), 'aria-pressed': 'false',
    title: tp('pt.multi_tip'),
    onclick: () => putMulti(!card.classList.contains('multi')) }) : null;
  if (multiB) $('.pt-qhead .pt-fill', form).before(multiB);

  // Escape cancels the choice, wherever it is typed on the card: the selection is never lost
  // by accident, it shows (cyan) and is undone with one key.
  armEnter(cardForm);

  const card = h('article', { class: 'pt-card above', dataset: { rid: String(rid) },
    'aria-label': title ? refPlainText(title) : tp('pt.decision_aria') },
  ...cardTop(q),
  title ? h('h2', { class: 'pt-ctitle' }, refNodes(title)) : null,
  bodyEl, opts, h('div', { class: 'pt-free' }, form), stat);
  card.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key !== 'Escape' || !checkedList(form).length) return;
    ev.preventDefault();
    ev.stopPropagation();
    putDown(selectionState({ checked: checkedList(form), cancel: true }));
  });
  // A draft may hold several ticks (from the thread): shown as such, never sent under the
  // label of a single choice.
  if (ptState.multi.has(rid) || checkedList(form).length > 1) putMulti(true);
  else redraw();
  const hasRecommended = q.recommended != null && q.recommended >= 0 && q.recommended < options.length;
  armSwipe(card, {
    onLeft: () => putLater(zone),
    onRight: () => {
      if (!hasRecommended || card.classList.contains('multi') || q.recommended == null) return;
      putDown({ o: [q.recommended] }, false);
      window.dispatchEvent?.(new Event('pt-card-grew'));
    },
    canRight: () => canSwipeRight({ hasRecommended, isMulti: card.classList.contains('multi') }),
  });
  return card;
}

const REMIND_DELAYS = ['1h', '1d', '1w'];

/**
 * "Remind me": a separate button next to "Later". It offers three delays; the choice is stored
 * on the server (for every device), and the card leaves only once the server confirms.
 * @param {Question} q
 * @param {HTMLElement} zone
 */
function remindAction(q, zone) {
  const wrap = h('div', { class: 'pt-remind' });
  const err = h('span', { class: 'pt-remind-err', role: 'alert' });
  const main = h('button', { class: 'pt-g rappel', type: 'button', 'aria-expanded': 'false',
    onclick: () => {
      const open = wrap.classList.toggle('open');
      main.setAttribute('aria-expanded', String(open));
    } }, h('span', { class: 'pt-circle' }, doIcon('rappel')), h('span', { text: t('pt.remind_me') }));
  const menu = h('div', { class: 'pt-remind-menu', role: 'group', 'aria-label': t('pt.remind_me') },
    ...REMIND_DELAYS.map((d) => h('button', { class: 'btn', type: 'button', text: t(`pt.remind_${d}`),
      onclick: async () => {
        err.textContent = '';
        try {
          await api('POST', '/api/v3/ui/remind', { request_id: q.request_id, delay: d });
        } catch (e) {
          if (e.status !== 401) err.textContent = (e && e.message) || t('pt.remind_failed');
          return;
        }
        const rid = q.request_id;
        const next = ptState.callbacks.followingRow?.(rid);
        writeLater(bringBackLate(readLater(), rid)); // back from the reminder, it goes first, not last
        if (!next) ptState.current = afterWithdrawal(nextOrder(), rid);
        if (ptState.data && ptState.data.questions) {
          ptState.data.questions = ptState.data.questions.filter((x) => x.request_id !== rid);
        }
        if (next) ptState.callbacks.leaveFor(next);
        else travel(() => drawCard(zone));
      } })));
  wrap.append(main, menu, err);
  return wrap;
}
