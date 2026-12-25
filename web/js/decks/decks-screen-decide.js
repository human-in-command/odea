/*
 * Odea v2 — the user's interface, decks-screen-decide.js:
 * the gestures on a block in the deck screen: the signal line, choosing a block, going to the next, turning a card, deciding and its buttons, and where the focus goes after a decision.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { choicesElsewhere } from './decks-answer-pure.js';
import { api } from '../core/core.js';
import { authorName } from '../messages/messages.js';
import { archivedDocumentMessage } from '../documents/documents-pure.js';
import { blockChoices, conflict, focusAfterDecision, mergeConflict, replaceBlock, mergeBlockUpdate, clickStatus, nextAfter, neighbor } from './decks-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { choiceHolder, screenBlock } from './decks-screen-work.js';
import { focusOfChosenPanel } from './decks-fields-pure.js';
import { onVersion } from './decks-version-pure.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-screen-work.js').ScreenBlock} ScreenBlock */
/** @typedef {import('./decks-screen-work.js').DeckWords} DeckWords */
/** @typedef {import('./decks-screen-work.js').FocusRequest} FocusRequest */
/** @typedef {import('./decks-screen-work.js').Failure} Failure */
/**
 * @template {keyof import('../../../tests/front/types/api.generated').Routes} R
 * @typedef {import('../../../tests/front/types/api.generated').Routes[R]} Reply
 */

/**
 * @typedef {{
 *   signal: HTMLElement, setCurrent: (id: number) => void,
 *   panelOf: (id: number) => number, draw: (force?: boolean) => void, state: DeckState,
 *   center: HTMLElement, ids: () => number[], stack: HTMLElement,
 *   block: (id: number | null) => ScreenBlock | null, canWrite: () => boolean,
 *   syncLiveDrafts: () => void, tid: number, docId: number, words: () => DeckWords, read: () => Promise<boolean>,
 * }} DecideContext
 */

/**
 * The way through the cards: choosing a block, the next one, turning a card, putting it later.
 * @param {DecideContext} ctx
 */
function createCardMoves({ setCurrent, panelOf, draw, state, center, ids, stack }) {
  function choose(/** @type {number | null | undefined} */ id, /** @type {boolean} [scroll] */ scroll) {
    if (id === null || id === undefined) return;
    setCurrent(panelOf(id));
    draw();
    if (scroll && state.mode === 'bureau') {
      const el = center.querySelector(`[data-bloc="${id}"]`);
      if (el && el.scrollIntoView) el.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    }
  }

  function go(/** @type {number} */ direction) {
    const v = neighbor(ids(), state.current, direction);
    if (v !== null) {
      stack.dataset.sens = direction > 0 ? 'suivant' : 'precedent';
      const focus = focusOfChosenPanel(state.mode, v);
      if (focus) state.focus = focus;
      choose(v, true);
    }
  }

  /** Go to the next card; at the end, on phones, the end of the pile. */
  function nextOrEnd(/** @type {number} */ id) {
    const v = neighbor(ids(), id, 1);
    if (v !== null) { stack.dataset.sens = 'suivant'; setCurrent(v); } else if (state.mode === 'mobile') state.atEnd = true;
  }

  /** Phones: turn to the next card (the end of the pile after the last) or the previous. */
  function turnCard(/** @type {number} */ direction) {
    if (state.atEnd) { // swiping back from the end returns to the last card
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

/**
 * Where the focus goes after a decision.
 * @param {DecideContext} ctx
 */
function createDecisionFocus({ state, ids }) {
  /**
   * The decision button `clique` of the block (on the card on desktop, at the bottom of the
   * screen on phones), the card failing that.
   */
  function decisionButton(/** @type {number | string} */ id, /** @type {string} */ clicked) {
    return { f: state.mode === 'mobile' ? `o-st-${clicked}` : `s${id}-${clicked}`, repli: `c${id}` };
  }

  /**
   * Where focus goes after a successful decision: the next card; without a next, the button
   * itself (it used to fall back onto the page).
   * @param {number[]} before
   * @param {number} id
   * @param {string} clicked
   * @param {boolean} advance
   * @returns {FocusRequest | null}
   */
  function focusDecision(before, id, clicked, advance) {
    if (state.atEnd) return { f: 'fin' };
    if (advance) return state.current !== id ? { f: `c${state.current}` } : decisionButton(id, clicked);
    const x = focusAfterDecision(before, id, ids(), clicked);
    if (!x) return null;
    return x.what === 'carte' ? { f: `c${x.block}` } : decisionButton(x.block, clicked);
  }

  return { decisionButton, focusDecision };
}

/**
 * the gestures on a block in the deck screen: the signal line, choosing a block, going to the next, turning a card, deciding and its buttons, and where the focus goes after a decision.
 * @param {DecideContext} ctx
 */
export function createDeckDecide({
  signal, setCurrent, panelOf, draw, state, center, ids, stack, block, canWrite, syncLiveDrafts, tid, docId, words,
  read,
}) {
  const ctx = {
    signal, setCurrent, panelOf, draw, state, center, ids, stack, block, canWrite, syncLiveDrafts, tid, docId, words,
    read,
  };
  const { choose, go, nextOrEnd, turnCard, doLater } = createCardMoves(ctx);
  const { decisionButton, focusDecision } = createDecisionFocus(ctx);

  /**
   * A brief status line (a deposit refused in the contents); `ok`: a successful action
   * (correction applied, proposal decided).
   */
  let signalTimer = /** @type {ReturnType<typeof setTimeout> | undefined} */ (undefined);
  function doSignal(/** @type {string} */ m, tone = '') {
    clearTimeout(signalTimer);
    signal.classList.toggle('ok', tone === 'ok');
    signal.textContent = m;
    signal.hidden = false;
    signalTimer = setTimeout(() => { signal.hidden = true; }, 6000);
  }

  // -- actions
  /**
   * Sets status `clique` on the block (the already set button puts back "to see").
   * `avancer`: then go to the next card (shortcut, phone). `souris`: focus follows without
   * scrolling.
   */
  async function decide(
    /** @type {number} */ id, /** @type {string} */ clicked, /** @type {boolean} */ advance, mouse = false,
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
      /** @type {Reply<'POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/status'>} */
      const r = await api('POST', onVersion(`/api/v3/ui/threads/${tid}/blocks/${id}/status`, state.doc?.round), { status, version: b.version, silent: true });
      if (r && r.block) {
        state.blocks = replaceBlock(state.blocks, mergeBlockUpdate(block(id), screenBlock(r.block), { preserveProposals: true }));
      }
      state.silentChoices = (state.silentChoices || 0) + 1;
      state.later.delete(id);
      state.sending.delete(id);
      if (advance && status !== 'to_review') { // putting back to see keeps the card in sight
        const after = ids();
        const next = nextAfter(before, id, after);
        // at the end of the pile (nothing after): the end, on phones
        if (next === null || before.indexOf(next) < before.indexOf(id)) {
          if (state.mode === 'mobile') state.atEnd = true; else if (next !== null) setCurrent(next);
        } else if (next === id) nextOrEnd(id);
        else { setCurrent(next); stack.dataset.sens = 'suivant'; }
      }
      state.focus = focusDecision(before, id, clicked, advance);
      if (mouse && state.focus) state.focus.defiler = false;
    } catch (err) {
      const e = /** @type {Failure} */ (err);
      state.sending.delete(id);
      const c = conflict(e, authorName, blockChoices(choiceHolder(e.body && e.body.block)));
      let reread = false;
      if (c) {
        // the refusal brings no remarks: keep the known ones and reread right away
        state.blocks = replaceBlock(state.blocks, mergeConflict(block(id), c.block));
        state.notes.set(id, c.message);
        reread = true;
      } else {
        const light = archivedDocumentMessage(e, words());
        // an invalid verdict is explained in English, for agents: say it in the interface's words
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

  /**
   * Sets several panels in one call, all or none ("Follow the recommendations"). Nothing is
   * sent to the author before "Send".
   */
  async function decideMany(/** @type {{ block_id: number, status: string, version: number | undefined }[]} */ verdicts) {
    if (!verdicts.length || !canWrite() || choicesElsewhere(state.doc) || verdicts.some((v) => state.sending.has(v.block_id))) return;
    syncLiveDrafts();
    for (const v of verdicts) { state.sending.add(v.block_id); state.notes.delete(v.block_id); }
    draw();
    const settle = () => { for (const v of verdicts) state.sending.delete(v.block_id); };
    try {
      /** @type {Reply<'POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/verdicts'>} */
      const r = await api('POST', onVersion(`/api/v3/ui/threads/${tid}/decks/${docId}/verdicts`, state.doc?.round), { verdicts });
      settle();
      for (const x of (r && r.blocks) || []) {
        state.blocks = replaceBlock(state.blocks, mergeBlockUpdate(block(x.id), screenBlock(x), { preserveProposals: true }));
        state.later.delete(x.id);
      }
      state.silentChoices = (state.silentChoices || 0) + verdicts.length;
      draw();
    } catch (err) {
      const e = /** @type {Failure} */ (err);
      settle();
      doSignal(archivedDocumentMessage(e, words()) || (e.body && e.body.why) || e.message || tp('te.status_failed'));
      draw();
      read();
    }
  }

  return { doSignal, choose, go, turnCard, doLater, decide, decideMany };
}
