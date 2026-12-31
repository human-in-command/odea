import { $, $$, api, sessionAddress, clear, clearTints, h, navigate, sessionStyle, when } from '../core/core.ts';
import { errorInfo } from '../core/core-pure.ts';
import { refNodes, refPlainText, renderText } from '../messages/messages.ts';
import { eachAnswerStateEl } from '../messages/question-answers.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { t } from '../i18n/i18n.ts';
import {
  cardAction, questionSignature, questionAuthor as questionCardAuthor, enterSends,
  splitOption, selectionState,
  initials, questionTitle, optionButtonState,
} from './for-you-pure.ts';
import {
  PHONE, ptState, forYouCorner, doIcon, shortAge, authorSmall,
  doQuestionAuthor, questionAuthor, goalOf, threadBut,
} from './for-you-shared.ts';
import { createForYouGestures } from './for-you-gestures-pure.ts';
import { sendLabel } from './for-you-send-pure.ts';
import { armSwipe } from './for-you-swipe.ts';
import { canSwipeRight } from './for-you-swipe-pure.ts';
import { departureLine, holdButton } from './auto-answers.ts';
import { levelBadge, timedBanner } from './for-you-cadence.ts';
import { deckCard } from './for-you-deck.ts';
import { deckSignature } from './for-you-deck-pure.ts';

export type Question = import('./for-you-sections-pure.ts').Question;
export type DeckEntry = import('./for-you-deck-pure.ts').DeckEntry;

function authorPill(q: Question) {
  return h('span', { class: 'pt-av', 'aria-hidden': 'true', text: initials(doQuestionAuthor(q)),
    style: sessionStyle(q.author_session_code, q.author_repo) });
}

function shadeAuthors(data: {questions: Question[], all_questions?: Question[], tints?: Parameters<typeof clearTints>[0]}) {
  clearTints(data.tints);
}

export function drawCard(zone: HTMLElement, here: Question | DeckEntry | null) {
  const beforeAbove = $('.pt-card.above', zone);
  const before = beforeAbove && !beforeAbove.style.transform
    ? { rid: Number(beforeAbove.dataset.rid), sig: beforeAbove.dataset.sig } : null;
  const beforeActions = $('.pt-actions', zone);
  shadeAuthors(ptState.data || { questions: [] });
  const sig = !here ? null : 'deck' in here ? deckSignature(here.deck) : questionSignature(here, goalOf(here.thread_id));
  const action = cardAction(before, here ? { rid: here.request_id, sig } : null);
  if (action === 'garder') { beforeAbove.remove(); if (beforeActions) beforeActions.remove(); }
  clear(zone);
  if (!here) return;
  const card = action === 'garder' ? beforeAbove : 'deck' in here ? deckCard(here) : decisionCard(here, zone);
  if (action !== 'garder' && 'deck' in here) armSwipe(card, { onLeft: () => push('suivante'), canLeft: () => nextEnabled(card, zone) });
  card.dataset.sig = sig;
  if (action === 'entrer') {
    card.classList.add('entree');
    card.addEventListener('animationend', () => card.classList.remove('entree'), { once: true });
  }
  zone.appendChild(h('div', { class: 'pt-scene' }, card));
  zone.appendChild(action === 'garder' && beforeActions ? beforeActions : cardActions(here, zone));
}

function nextEnabled(card: HTMLElement, zone: HTMLElement) {
  const button = card.querySelector('.pt-actions .pt-g.suiv') || zone.querySelector('.pt-actions .pt-g.suiv');
  return !button || button.getAttribute('disabled') === null;
}

function push(direction: 'suivante' | 'precedente') {
  ptState.callbacks.stepPile?.(direction === 'precedente' ? -1 : 1);
}

function cardActions(q: Question | DeckEntry, zone: HTMLElement) {
  const action = (cls: string, label: string,
    icon: Parameters<typeof doIcon>[0], f: () => void) => h('button', { class: `pt-g ${cls}`, type: 'button',
    onclick: f }, h('span', { class: 'pt-circle' }, doIcon(icon)), h('span', { text: label }));
  const openThread = () => navigate(`/threads/${q.thread_id}`);
  const row = h('div', { class: 'pt-actions' },
    'deck' in q || q.expires_at ? null : remindAction(q, zone),
    action('fil', t('pt.open_thread'), 'fil', openThread),
    moreAction(openThread),
    action('prec', tp('visio.prev_img'), 'prec', () => push('precedente')),
    action('suiv', t('pt.next_card'), 'suiv', () => push('suivante')));
  if ('deck' in q || !q.auto_departs_at) return row;
  return h('div', { class: 'pt-autos' }, holdButton(q), row);
}

function moreAction(openThread: () => void) {
  const menu = h('div', { class: 'pt-more-menu', role: 'menu', hidden: true });
  const button = h('button', { class: 'pt-g plus', type: 'button', 'aria-expanded': 'false', 'aria-haspopup': 'menu',
    'aria-label': tp('te.more_actions') }, h('span', { text: '•••' }));
  const show = (open: boolean) => {
    menu.hidden = !open;
    button.setAttribute('aria-expanded', String(open));
  };
  const entry = (label: string, run: () => void) => h('button', { type: 'button', role: 'menuitem', text: label,
    onclick: () => { show(false); run(); } });
  button.addEventListener('click', () => {
    if (!menu.hidden) { show(false); return; }
    const card = button.closest('.pt-card');
    const proxies = card ? [...card.querySelectorAll('.pt-qhead .pt-multi-b, .pt-qhead .pt-relance, .pt-qhead .pt-close')] : [];
    clear(menu).append(entry(t('pt.open_thread'), openThread),
      ...proxies.map((p) => entry(p.textContent || '', () => (p as HTMLElement).click())));
    show(true);
    closeMoreOutside();
  });
  return h('div', { class: 'pt-more-wrap', onkeydown: (ev: KeyboardEvent) => {
    if (ev.key !== 'Escape' || menu.hidden) return;
    ev.stopPropagation();
    show(false);
    button.focus();
  } }, button, menu);
}

let outsideArmed = false;

function closeMoreOutside() {
  if (outsideArmed) return;
  outsideArmed = true;
  document.addEventListener('pointerdown', (ev) => {
    const target = (ev.target as Element);
    if (target.closest?.('.pt-more-wrap')) return;
    for (const menu of document.querySelectorAll('#view-pourtoi .pt-more-menu:not([hidden])')) {
      (menu as HTMLElement).hidden = true;
      menu.previousElementSibling?.setAttribute('aria-expanded', 'false');
    }
  });
}

export function afterCard(rid: number) {
  const zone = $('#view-pourtoi .pt-stack');
  if (!zone) return;
  const next = () => { if (zone.isConnected) { ptState.callbacks.redrawOpen(zone); ptState.callbacks.ptUpdateOnPlace(); } };
  const card = $(`.pt-card.above[data-rid="${rid}"]`, zone);
  if (card) {
    if (ptState.callbacks.deferLeave) ptState.callbacks.deferLeave(450, next);
    else setTimeout(next, 450);
  } else {
    next();
  }
}

export type CardForm = {
  form: HTMLElement;
  button: HTMLButtonElement;
  field: HTMLTextAreaElement;
};

const slots = (form: HTMLElement): HTMLInputElement[] => $$('.pt-opt input', form);

const checkedList = (form: HTMLElement) => slots(form).map((b, i) => (b.checked ? i : -1)).filter((i) => i >= 0);

function optionButtons(q: Question, options: string[], touchOption: (i: number) => void) {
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

function updateSelection(q: Question, { form, button }: CardForm, opts: HTMLElement | null, multi: boolean) {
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

function armEnter({ field, button }: CardForm) {
  field.addEventListener('keydown', (ev) => {
    // Ignore key repeat so holding Enter after picking an option does not send.
    if (enterSends(ev.key, ev.shiftKey, PHONE.matches)) {
      ev.preventDefault();
      if (enterSends(ev.key, ev.shiftKey, PHONE.matches, ev.repeat)) button.click();
    }
  });
}

function cardTop(q: Question) {
  return [h('div', { class: 'pt-stamp suiv', 'aria-hidden': 'true', text: tp('pt.next_card') }),
    h('div', { class: 'pt-stamp ok', 'aria-hidden': 'true', text: tp('pt.stamp_sent') }),
    h('div', { class: 'pt-cwho', title: q.author_handle ? sessionAddress(questionAuthor(q)) : '' },
      authorPill(q),
      h('b', { class: 'pt-cname', text: doQuestionAuthor(q) }),
      h('button', { class: 'pt-cfil', type: 'button', title: threadBut(q.thread_id),
        text: `· ${q.thread_subject || `fil #${q.thread_id}`}`, onclick: () => navigate(`/threads/${q.thread_id}`) }),
      q.late ? h('span', { class: 'tag pt-late', text: tp('pt.late_tag') }) : null,
      forYouCorner(q, h('span', { class: 'pt-cage', dataset: { rid: String(q.request_id) }, text: shortAge(q) }))),
    authorSmall(questionCardAuthor(q)),
    // Place departure at the top so it is visible without scrolling.
    'deck' in q || !q.expires_at ? levelBadge(q.tier === 'blocking' ? 'blocking' : undefined) : timedBanner(q.created_at, q.expires_at),
    'deck' in q || !q.auto_departs_at ? null : departureLine(q)];
}

function decisionCard(q: Question, zone: HTMLElement): HTMLElement {
  const rid = q.request_id;
  const { title, body } = questionTitle(q.content);
  const stat = h('div', { class: 'pt-qstat', role: 'alert' });
  const bodyEl = body ? h('div', { class: 'pt-cbody pt-qtext' }, renderText(body)) : null;
  const options: string[] = q.options || [];
  const form = ptState.callbacks.ptQuestion(q, options.length ? { rows: '2' } : { placeholder: tp('pt.your_opinion'), rows: '4' });
  const cardForm = { form, button: $('.pt-reply .btn.primary', form), field: $('.pt-text', form) };
  const opts = optionButtons(q, options, touchOption);
  const redraw = () => updateSelection(q, cardForm, opts, card.classList.contains('multi'));
  function putDown(state: {o: number[]}, mainTaken?: boolean) {
    slots(form).forEach((b, i) => {
      const on = state.o.includes(i);
      if (b.checked !== on) { b.checked = on; b.dispatchEvent(new Event('change', { bubbles: true })); }
    });
    redraw();
    if (mainTaken && cardForm.field) cardForm.field.focus();
  }
  function touchOption(i: number) {
    const multi = card.classList.contains('multi');
    const state = selectionState({ checked: checkedList(form), touched: i, multi });
    // Skip focus on phones so the on-screen keyboard does not cover options.
    putDown(state, !multi && !PHONE.matches && state.o.length > 0);
  }
  // Uncheck all when leaving multi-choice so hidden selections never submit.
  function putMulti(yes: boolean) {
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

  armEnter(cardForm);

  const card = h('article', { class: `pt-card above pt-tier-${q.tier || 'normal'}`, dataset: { rid: String(rid) },
    'aria-label': title ? refPlainText(title) : tp('pt.decision_aria') },
  ...cardTop(q),
  title ? h('h2', { class: 'pt-ctitle' }, refNodes(title)) : null,
  bodyEl,
  eachAnswerStateEl(q.answer_state, {
    variant: 'active',
    optionTexts: options,
    formatTime: when,
    renderOptionText: (label) => refNodes(label, true),
  }),
  opts, h('div', { class: 'pt-free' }, form), stat);
  card.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key !== 'Escape' || !checkedList(form).length) return;
    ev.preventDefault();
    ev.stopPropagation();
    putDown(selectionState({ checked: checkedList(form), cancel: true }));
  });
  // A draft from the thread may hold multiple checks; switch to multi-choice.
  if (ptState.multi.has(rid) || checkedList(form).length > 1) putMulti(true);
  else redraw();
  const hasRecommended = q.recommended != null && q.recommended >= 0 && q.recommended < options.length;
  armSwipe(card, {
    onLeft: () => push('suivante'),
    canLeft: () => nextEnabled(card, zone),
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

function remindAction(q: Question, zone: HTMLElement) {
  const wrap = h('div', { class: 'pt-remind' });
  const err = h('span', { class: 'pt-remind-err', role: 'alert' });
  const main = h('button', { class: 'pt-g rappel', type: 'button', 'aria-expanded': 'false',
    onclick: () => {
      const open = wrap.classList.toggle('open');
      main.setAttribute('aria-expanded', String(open));
    } }, h('span', { class: 'pt-circle' }, doIcon('rappel')), h('span', { text: t('pt.remind_me') }));
  const menu = h('div', { class: 'pt-remind-menu', role: 'group', 'aria-label': t('pt.remind_me') },
    ...REMIND_DELAYS.map((d) => h('button', { class: 'btn', type: 'button', text: t(`pt.remind_${d}`),
      onclick: () => {
        err.textContent = '';
        return later({ type: 'remind_pressed', rid: q.request_id, delay: d });
      } })));
  const later = createForYouGestures(ptState, {
    post: (path, body) => api('POST', path, body),
    following: (rid) => ptState.callbacks.followingRow?.(rid) ?? null,
    show: (effect) => {
      if (effect.type === 'remind_error') {
        const { status, message } = errorInfo(effect.refusal);
        if (status !== 401) err.textContent = message || t('pt.remind_failed');
      }
      if (effect.type === 'badge') ptState.callbacks.applyBadge(effect.count);
      if (effect.type === 'leave') ptState.callbacks.leaveFor(effect.next);
      if (effect.type === 'redraw_pile') { ptState.callbacks.redrawOpen?.(zone); ptState.callbacks.showCurrent?.(); }
    },
  });
  wrap.append(main, menu, err);
  return wrap;
}
