
import { $, $$, clear, h } from '../core/core.ts';
import { ptDone, ptState } from '../for-you/for-you-shared.ts';
import { ptQuestion } from '../for-you/for-you-questions.ts';
import { t as tr } from '../i18n/i18n.ts';
import { bubbleLabel, questionBubbles } from './question-bubble-pure.ts';
import { current, threadId } from '../shell/state.js';

export type TrackedThread = import('./thread-prefs.ts').TrackedThread;
export type Question = Parameters<typeof ptQuestion>[0] & {thread_id: number, request_id: number,
  options?: unknown[]|null};

function setQuestionsThread(f: TrackedThread) {
  // ptState.data is typed null until For You is typed.
  const data = ((ptState.data as unknown) as {all_questions?: Question[], questions?: Question[]}|null);
  const all = (data && (data.all_questions || data.questions)) || [];
  const qs = all.filter((q) => q.thread_id === f.id && !ptDone.has(q.request_id));
  const ids = new Set(qs.map((q) => q.request_id));
  for (const zone of $$('.pt-q-thread', f.box)) {
    if (ids.has(Number(zone.dataset.rid)) || zone.classList.contains('envoi')) continue;
    const card = zone.closest('.msg');
    if (card) card.classList.remove('attend');
    if (zone.contains(document.activeElement)) continue;
    zone.remove();
  }
  for (const card of $$('.msg.attend', f.box)) {
    if (ids.has(Number(card.dataset.mid)) || $('.pt-q-thread.envoi', card)) continue;
    card.classList.remove('attend');
  }
  for (const q of qs) {
    const card = $(`.msg.request[data-mid="${q.request_id}"]`, f.box);
    if (!card || $('.pt-q-thread', card)) continue;
    card.classList.add('attend');
    card.appendChild(ptQuestion(q, { inThread: true, rows: '2',
      placeholder: q.options && q.options.length ? tr('pt.opt_placeholder') : tr('pt.free_placeholder') }));
  }
}

function goQuestion(f: TrackedThread, skipA: (el: HTMLElement) => void, rid: number) {
  const el = $(`.msg[data-mid="${rid}"]`, f.box);
  if (!el) return;
  skipA(el);
  el.classList.add('ancre');
  setTimeout(() => el.classList.remove('ancre'), 2600);
}

function setBubbles(f: TrackedThread, skipA: (el: HTMLElement) => void) {
  const { stream, bubbles, col } = f;
  if (!bubbles || !stream.isConnected) return;
  const attendCards = ($$('.msg.attend', f.box) as HTMLElement[]);
  if (!attendCards.length) {
    if (bubbles.dataset.sig) {
      bubbles.dataset.sig = '';
      clear(bubbles);
    }
    return;
  }
  const rf = stream.getBoundingClientRect();
  const rc = col.getBoundingClientRect();
  const cards = attendCards.map((el) => {
    const r = el.getBoundingClientRect();
    return { rid: Number(el.dataset.mid), top: stream.scrollTop + r.top - rf.top, height: r.height };
  });
  const list = questionBubbles(cards, { scrollTop: stream.scrollTop, clientHeight: stream.clientHeight,
    scrollHeight: stream.scrollHeight });
  const topPx = `${Math.round(rf.top - rc.top)}px`;
  const heightPx = `${Math.round(rf.height)}px`;
  const rightPx = `${Math.round(rc.right - rf.right + (stream.offsetWidth - stream.clientWidth) + 6)}px`;
  const posSig = `${topPx}|${heightPx}|${rightPx}`;
  if (bubbles.dataset.posSig !== posSig) {
    bubbles.dataset.posSig = posSig;
    bubbles.style.top = topPx;
    bubbles.style.height = heightPx;
    bubbles.style.right = rightPx;
  }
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

export function createThreadQuestions({ getTrackingThread, skipA }: { getTrackingThread: () => TrackedThread|null, skipA: (el: HTMLElement) => void }) {
  let obsQuestions: Array<{disconnect: () => void}>|null = null;

  function followQuestions(f: TrackedThread) {
    if (obsQuestions) obsQuestions.forEach((o) => o.disconnect());
    obsQuestions = [];
    let planned = 0;
    const update = (putDown: boolean) => {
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
      mo.observe(f.box, { childList: true });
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
