/*
 * Odea v2 — thread-questions.js:
 * The questions of an open thread: the answer controls under each question, and the bubbles
 * that lead back to the ones off screen.
 *
 * Native ES module, no build tool; imported by thread-live.js.
 */

import { $, $$, clear, h } from '../core/core.js';
import { ptDone, ptState } from '../for-you/for-you-shared.js';
import { ptQuestion } from '../for-you/for-you-questions.js';
import { t as tr } from '../i18n/i18n.js';
import { bubbleLabel, questionBubbles } from './question-bubble-pure.js';
import { current, threadId } from '../shell/state.js';

/** @typedef {import('./thread-prefs.js').TrackedThread} TrackedThread */
/**
 * A question of "For You", as far as the thread places it.
 * @typedef {Parameters<typeof ptQuestion>[0] & {thread_id: number, request_id: number,
 *   options?: unknown[]|null}} Question
 */

/**
 * Puts the answer controls under each pending question, and takes away the answered ones.
 * @param {TrackedThread} f
 */
function setQuestionsThread(f) {
  // Cast: `ptState.data` is declared from its `null` start until "For You" is typed.
  const data = /** @type {{all_questions?: Question[], questions?: Question[]}|null} */ (/** @type {unknown} */ (ptState.data));
  const all = (data && (data.all_questions || data.questions)) || [];
  const qs = all.filter((q) => q.thread_id === f.id && !ptDone.has(q.request_id));
  const ids = new Set(qs.map((q) => q.request_id));
  for (const zone of $$('.pt-q-thread', f.box)) {
    if (ids.has(Number(zone.dataset.rid))) continue;
    if (zone.contains(document.activeElement) || zone.classList.contains('envoi')) continue;
    const card = zone.closest('.msg');
    zone.remove();
    if (card) card.classList.remove('attend');
  }
  for (const q of qs) {
    const card = $(`.msg.request[data-mid="${q.request_id}"]`, f.box);
    if (!card || $('.pt-q-thread', card)) continue;
    card.classList.add('attend');
    card.appendChild(ptQuestion(q, { dansLeFil: true, rows: '2',
      placeholder: q.options && q.options.length ? tr('pt.opt_placeholder') : tr('pt.free_placeholder') }));
  }
}

/**
 * @param {TrackedThread} f
 * @param {(el: HTMLElement) => void} skipA
 * @param {number} rid
 */
function goQuestion(f, skipA, rid) {
  const el = $(`.msg[data-mid="${rid}"]`, f.box);
  if (!el) return;
  skipA(el);
  el.classList.add('ancre');
  setTimeout(() => el.classList.remove('ancre'), 2600);
}

/**
 * Places the bubbles of the questions that are off screen.
 * @param {TrackedThread} f
 * @param {(el: HTMLElement) => void} skipA
 */
function setBubbles(f, skipA) {
  const { stream, bubbles, col } = f;
  if (!bubbles || !stream.isConnected) return;
  const rf = stream.getBoundingClientRect();
  const rc = col.getBoundingClientRect();
  const cards = /** @type {HTMLElement[]} */ ($$('.msg.attend', f.box)).map((el) => {
    const r = el.getBoundingClientRect();
    return { rid: Number(el.dataset.mid), top: stream.scrollTop + r.top - rf.top, height: r.height };
  });
  const list = questionBubbles(cards, { scrollTop: stream.scrollTop, clientHeight: stream.clientHeight,
    scrollHeight: stream.scrollHeight });
  bubbles.style.top = `${Math.round(rf.top - rc.top)}px`;
  bubbles.style.height = `${Math.round(rf.height)}px`;
  bubbles.style.right = `${Math.round(rc.right - rf.right + (stream.offsetWidth - stream.clientWidth) + 6)}px`;
  const sig = list.map((b) => `${b.rids.join('+')}@${b.y}${b.direction}`).join(',');
  if (bubbles.dataset.sig === sig) return;
  bubbles.dataset.sig = sig;
  clear(bubbles);
  for (const b of list) {
    const n = b.rids.length;
    const title = bubbleLabel(n, b.direction);
    const bt = h('button', { class: 'q-bubble ' + b.direction, type: 'button', title, 'aria-label': title,
      onclick: () => goQuestion(f, skipA, b.direction === 'haut' ? b.rids[n - 1] : b.rids[0]) },
    h('span', { class: 'q-bulle-g', text: '?', 'aria-hidden': 'true' }),
    n > 1 ? h('span', { class: 'q-bubble-n', text: String(n) }) : null);
    bt.style.top = `${b.y}px`;
    bubbles.appendChild(bt);
  }
}

/**
 * The question controller of the thread screen.
 * @param {object} screen
 * @param {() => TrackedThread|null} screen.getTrackingThread
 * @param {(el: HTMLElement) => void} screen.skipA
 */
export function createThreadQuestions({ getTrackingThread, skipA }) {
  /** @type {Array<{disconnect: () => void}>|null} */
  let obsQuestions = null;

  /** @param {TrackedThread} f */
  function followQuestions(f) {
    if (obsQuestions) obsQuestions.forEach((o) => o.disconnect());
    obsQuestions = [];
    let planned = 0;
    /** @param {boolean} putDown */
    const update = (putDown) => {
      if (putDown) f.questionsStale = true;
      if (planned) return;
      planned = requestAnimationFrame(() => {
        planned = 0;
        if (getTrackingThread() !== f) return;
        if (f.questionsStale) { f.questionsStale = false; setQuestionsThread(f); }
        setBubbles(f, skipA);
      });
    };
    f.updateQuestions = update;
    f.stream.addEventListener('scroll', () => update(false), { passive: true });
    if (typeof MutationObserver !== 'undefined') {
      const mo = new MutationObserver(() => update(true));
      mo.observe(f.box, { childList: true, subtree: true });
      obsQuestions.push(mo);
    }
    if (typeof ResizeObserver !== 'undefined') {
      const ro = new ResizeObserver(() => update(false));
      ro.observe(f.stream);
      ro.observe(f.box);
      obsQuestions.push(ro);
    }
    update(true);
  }

  window.addEventListener('odea:pourtoi', () => {
    const f = getTrackingThread();
    if (f && f.updateQuestions && current === 'threads' && threadId === f.id) f.updateQuestions(true);
  });

  return { followQuestions };
}
