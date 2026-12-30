
import { choicesElsewhere, readerGesture } from './decks-answer-pure.ts';
import { api } from '../core/core.ts';
import { authorName } from '../messages/messages.ts';
import { archivedDocumentMessage } from '../documents/documents-pure.ts';
import { blockChoices, conflict, focusAfterDecision, mergeConflict, replaceBlock, mergeBlockUpdate, clickStatus, nextAfter, neighbor, withFavorites } from './decks-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { choiceHolder, screenBlock } from './decks-screen-work.ts';
import { focusOfChosenPanel } from './decks-fields-pure.ts';
import { onVersion } from './decks-version-pure.ts';
import { nextUndecided, undecidedIds } from './decks-carousel-pure.ts';

export type DeckState = import('./decks-screen-work.ts').DeckState;
export type ScreenBlock = import('./decks-screen-work.ts').ScreenBlock;
export type DeckWords = import('./decks-screen-work.ts').DeckWords;
export type FocusRequest = import('./decks-screen-work.ts').FocusRequest;
export type Failure = import('./decks-screen-work.ts').Failure;
export type Reply<R extends keyof import('../../../tests/front/types/api.generated').Routes> = import('../../../tests/front/types/api.generated').Routes[R];

export type DecideContext = {
   signal: HTMLElement, setCurrent: (id: number) => void,
   panelOf: (id: number) => number, draw: (force?: boolean) => void, state: DeckState,
   center: HTMLElement, ids: () => number[], stack: HTMLElement,
   block: (id: number | null) => ScreenBlock | null, canWrite: () => boolean,
   syncLiveDrafts: () => void, tid: number, docId: number, words: () => DeckWords, read: () => Promise<boolean>,
 };

function createCardMoves({ setCurrent, panelOf, draw, state, center, ids, stack }: DecideContext) {
  function choose(id: number | null | undefined, scroll: boolean) {
    if (id === null || id === undefined) return;
    setCurrent(panelOf(id));
    draw();
    if (scroll && state.mode === 'bureau') {
      const el = center.querySelector(`[data-bloc="${id}"]`);
      if (el && el.scrollIntoView) el.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    }
  }

  function go(direction: number) {
    const v = neighbor(ids(), state.current, direction);
    if (v !== null) {
      stack.dataset.sens = direction > 0 ? 'suivant' : 'precedent';
      const focus = focusOfChosenPanel(state.mode, v);
      if (focus) state.focus = focus;
      choose(v, true);
    }
  }

  function nextOrEnd(id: number) {
    const v = neighbor(ids(), id, 1);
    if (v !== null) { stack.dataset.sens = 'suivant'; setCurrent(v); } else if (state.mode === 'mobile' && !state.oneAtATime) state.atEnd = true;
  }

  function turnCard(direction: number) {
    if (state.oneAtATime) { go(direction); return; }
    if (state.atEnd) {
      if (direction > 0) return;
      state.atEnd = false;
      stack.dataset.sens = 'precedent';
    } else if (direction < 0) { go(-1); return; } else if (state.current !== null) nextOrEnd(state.current);
    state.sig = '';
    draw();
  }

  function doLater() {
    if (state.current === null) return;
    state.later.add(state.current);
    nextOrEnd(state.current);
    state.sig = '';
    draw();
  }

  return { choose, go, nextOrEnd, turnCard, doLater };
}

function createDecisionFocus({ state, ids }: DecideContext) {
  function decisionButton(id: number | string, clicked: string) {
    return { f: state.mode === 'mobile' ? `o-st-${clicked}` : `s${id}-${clicked}`, repli: `c${id}` };
  }

  function focusDecision(before: number[], id: number, clicked: string, advance: boolean): FocusRequest | null {
    if (state.atEnd) return { f: 'fin' };
    if (advance) return state.current !== id ? { f: `c${state.current}` } : decisionButton(id, clicked);
    const x = focusAfterDecision(before, id, ids(), clicked);
    if (!x) return null;
    return x.what === 'carte' ? { f: `c${x.block}` } : decisionButton(x.block, clicked);
  }

  return { decisionButton, focusDecision };
}

function createFavoriteToggle({ state, block, canWrite, syncLiveDrafts, draw, tid, words, read }: DecideContext, doSignal: (m: string) => void) {
  async function toggleFavorite(id: number) {
    const b = block(id);
    if (!b || b.archived || !canWrite() || choicesElsewhere(state.doc) || state.sending.has(id)) return;
    syncLiveDrafts();
    state.sending.add(id);
    state.notes.delete(id);
    draw();
    try {
      const r: Reply<'POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/favorite'> = await readerGesture(state, read, () => api('POST', onVersion(`/api/v3/ui/threads/${tid}/blocks/${id}/favorite`, state.doc?.round), { favorite: !b.favorite }));
      state.blocks = withFavorites(state.blocks, r.favorites || []);
      state.sending.delete(id);
    } catch (err) {
      const e = (err as Failure);
      state.sending.delete(id);
      doSignal(archivedDocumentMessage(e, words()) || tp('te.status_failed'));
      read();
    }
    state.focus = { f: `fav${id}`, repli: `c${id}` };
    draw();
  }

  return toggleFavorite;
}

export function createDeckDecide({
  signal, setCurrent, panelOf, draw, state, center, ids, stack, block, canWrite, syncLiveDrafts, tid, docId, words,
  read,
}: DecideContext) {
  const ctx = {
    signal, setCurrent, panelOf, draw, state, center, ids, stack, block, canWrite, syncLiveDrafts, tid, docId, words,
    read,
  };
  const { choose, go, nextOrEnd, turnCard, doLater } = createCardMoves(ctx);
  const { decisionButton, focusDecision } = createDecisionFocus(ctx);

  let signalTimer = (undefined as ReturnType<typeof setTimeout> | undefined);
  function doSignal(m: string, tone = '') {
    clearTimeout(signalTimer);
    signal.classList.toggle('ok', tone === 'ok');
    signal.textContent = m;
    signal.hidden = false;
    signalTimer = setTimeout(() => { signal.hidden = true; }, 6000);
  }

  async function decide(
    id: number, clicked: string, advance: boolean, mouse = false,
  ) {
    const b = block(id);
    if (!b || b.archived || !canWrite() || choicesElsewhere(state.doc) || state.sending.has(id)) return;
    const status = clickStatus(b.status, clicked);
    if (!status) return;
    const before = ids();
    syncLiveDrafts();
    state.sending.add(id);
    state.notes.delete(id);
    draw();
    try {
      const r: Reply<'POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/status'> = await readerGesture(state, read, () => api('POST', onVersion(`/api/v3/ui/threads/${tid}/blocks/${id}/status`, state.doc?.round), { status, version: b.version }));
      if (r && r.block) {
        state.blocks = replaceBlock(state.blocks, mergeBlockUpdate(block(id), screenBlock(r.block), { preserveProposals: true }));
      }
      state.later.delete(id);
      state.sending.delete(id);
      // Keep card visible when reset to to_review.
      if (state.oneAtATime) {
        const next = status !== 'to_review' && state.current === id ? nextUndecided(before, undecidedIds(state.blocks), id) : null;
        if (next !== null) setCurrent(next);
      } else if (advance && status !== 'to_review') {
        const after = ids();
        const next = nextAfter(before, id, after);
        if (next === null || before.indexOf(next) < before.indexOf(id)) {
          if (state.mode === 'mobile') state.atEnd = true; else if (next !== null) setCurrent(next);
        } else if (next === id) nextOrEnd(id);
        else { setCurrent(next); stack.dataset.sens = 'suivant'; }
      }
      state.focus = focusDecision(before, id, clicked, advance || (state.oneAtATime && state.current !== id));
      if (mouse && state.focus) state.focus.defiler = false;
    } catch (err) {
      const e = (err as Failure);
      state.sending.delete(id);
      const c = conflict(e, authorName, blockChoices(choiceHolder(e.body && e.body.block)));
      let reread = false;
      if (c) {
        // 409 block omits remarks; merge known remarks and refresh immediately.
        state.blocks = replaceBlock(state.blocks, mergeConflict(block(id), c.block));
        state.notes.set(id, c.message);
        reread = true;
      } else {
        const light = archivedDocumentMessage(e, words());
        // Server invalid_field message is for agents; show localized fallback instead.
        const invalid = e.body && e.body.error === 'invalid_field';
        state.notes.set(id, light || (invalid && tp('te.status_failed')) || (e.body && e.body.why) || e.message || tp('te.status_failed'));
        if (light) read();
      }
      state.focus = { ...decisionButton(id, clicked), defiler: !mouse };
      draw();
      if (reread) read();
      return;
    }
    draw();
  }

  const toggleFavorite = createFavoriteToggle(ctx, doSignal);

  // "Follow recommendations": all panels or none; nothing goes to the author before Send.
  async function decideMany(verdicts: { block_id: number, status: string, version: number | undefined }[]) {
    if (!verdicts.length || !canWrite() || choicesElsewhere(state.doc) || verdicts.some((v) => state.sending.has(v.block_id))) return;
    syncLiveDrafts();
    for (const v of verdicts) { state.sending.add(v.block_id); state.notes.delete(v.block_id); }
    draw();
    const settle = () => { for (const v of verdicts) state.sending.delete(v.block_id); };
    try {
      const r: Reply<'POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/verdicts'> = await readerGesture(state, read, () => api('POST', onVersion(`/api/v3/ui/threads/${tid}/decks/${docId}/verdicts`, state.doc?.round), { verdicts }));
      settle();
      for (const x of (r && r.blocks) || []) {
        state.blocks = replaceBlock(state.blocks, mergeBlockUpdate(block(x.id), screenBlock(x), { preserveProposals: true }));
        state.later.delete(x.id);
      }
      draw();
    } catch (err) {
      const e = (err as Failure);
      settle();
      doSignal(archivedDocumentMessage(e, words()) || (e.body && e.body.why) || e.message || tp('te.status_failed'));
      draw();
      read();
    }
  }

  return { doSignal, choose, go, turnCard, doLater, decide, decideMany, toggleFavorite };
}
