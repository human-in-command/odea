/*
 * Odea v2 — the user's interface, decks-screen-keys.js:
 * the keyboard, the layout mode and the size of the deck screen, and the announcement of the visit when the document opens.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { api } from '../core/core.js';
import { whatsNewLabel } from '../documents/documents-pure.js';
import { recordVisitDocument } from '../documents/documents-rail-store.js';
import { blockChoices, visitOnOpen, keyStroke } from './decks-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { gridNeighbor } from './decks-pure.js';
import { BUREAU_WIDTH } from './decks-screen-shared.js';
import { choiceHolder } from './decks-screen-work.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-screen-work.js').ScreenBlock} ScreenBlock */
/**
 * @template {keyof import('../../../tests/front/types/api.generated').Routes} R
 * @typedef {import('../../../tests/front/types/api.generated').Routes[R]} Reply
 */
/** @typedef {import('./decks-blocks-pure.js').DeckView} DeckView */

/**
 * @typedef {{
 *   state: DeckState, visible: () => DeckView, openBlockModal: (id: number) => void,
 *   draw: (force?: boolean) => void, hostName: HTMLElement, drawMenu: () => void,
 *   setReviewMore: (open: boolean) => void, openSheet: (open: boolean) => void,
 *   canEscapeUpload: () => boolean, closeRepo: () => void, quit: () => void, grid: () => boolean,
 *   gridGroups: () => number[][], viewsColumns: () => number,
 *   choose: (id: number, scroll: boolean) => void, openInList: (id: number) => void,
 *   block: (id: number | null) => ScreenBlock | null, isNatureReading: () => boolean,
 *   decide: (id: number, clicked: string, advance: boolean) => void, doLater: () => void,
 *   go: (direction: number) => void, setView: (view: string, byHand?: boolean) => void,
 *   commentCurrentCardSelection: () => boolean, canWrite: () => boolean, drawRemarks: () => void,
 *   focusInput: () => void, bar: HTMLElement | null, placeTray: () => void,
 *   showBar: (selection: null) => void, tid: number, docId: number, signalDoc: () => void,
 *   drawActions: () => void, visitLine: HTMLElement,
 * }} KeysContext
 */

/** The element a key is typed in, or null. @param {KeyboardEvent} ev @param {string} selector */
const typedIn = (ev, selector) => /** @type {Element | null} */ (ev.target instanceof Element ? ev.target.closest(selector) : null);

/**
 * The block modal: Left and Right turn to the neighbor blocks without closing it.
 * @param {KeysContext} ctx
 * @param {KeyboardEvent} ev
 * @returns {boolean} true if the key is taken.
 */
function takeModalKey({ state, visible, openBlockModal }, ev) {
  const inInput = typedIn(ev, 'input, textarea, select');
  if (!inInput && (ev.key === 'ArrowLeft' || ev.key === 'ArrowRight')) {
    ev.preventDefault();
    const cards = (visible().cards || []);
    const idx = cards.findIndex((x) => x.id === state.modalBlock);
    const nextIdx = ev.key === 'ArrowRight' ? idx + 1 : idx - 1;
    if (idx >= 0 && nextIdx >= 0 && nextIdx < cards.length) openBlockModal(cards[nextIdx].id);
    return true;
  }
  return false;
}

/**
 * The grid: arrows follow rows, Enter opens the block in the list.
 * @param {KeysContext} ctx
 * @param {KeyboardEvent} ev
 * @returns {boolean} true if the key is taken.
 */
function takeGridKey({ state, grid, gridGroups, viewsColumns, choose, openInList }, ev) {
  if (grid() && /^Arrow(Left|Right|Up|Down)$/.test(ev.key)) {
    ev.preventDefault();
    const id = gridNeighbor(gridGroups(), /** @type {number} */ (state.current), ev.key, viewsColumns());
    if (id !== null) { state.focus = { f: `c${id}` }; choose(id, true); }
    return true;
  }
  if (grid() && ev.key === 'Enter' && !typedIn(ev, 'button, a')) {
    if (state.current === null) return false;
    ev.preventDefault();
    openInList(state.current);
    return true;
  }
  return false;
}

/**
 * The remark key: on the selected passage, else on the chosen block.
 * @param {KeysContext} ctx
 */
function takeRemarkKey({ state, commentCurrentCardSelection, canWrite, block, openBlockModal, openSheet, drawRemarks, focusInput }) {
  // a selected passage in a card is commented
  if (state.mode === 'bureau' && commentCurrentCardSelection()) return;
  const id = state.sectionHeader != null ? state.sectionHeader : state.current;
  if (!canWrite()) {
    const b = id != null ? block(id) : null;
    if (id != null && b && (b.remarks || []).length > 0) openBlockModal(id);
    return;
  }
  if (id != null) { state.target = id; state.composerSig = ''; }
  if (state.mode === 'mobile') openSheet(true);
  else { drawRemarks(); focusInput(); }
}

/**
 * A key of the decision shortcuts: a status, later, a move, the view or the remark.
 * @param {KeysContext} ctx
 * @param {KeyboardEvent} ev
 * @returns {boolean} true if the key is taken.
 */
function takeShortcut(ctx, ev) {
  const { state, block, isNatureReading, decide, doLater, go, setView, grid } = ctx;
  const g = keyStroke(ev.key, blockChoices(choiceHolder(block(state.current))));
  if (!g) return false;
  if (ev.key === ' ' && typedIn(ev, 'button')) return false;
  ev.preventDefault();
  if (isNatureReading() && (g.status || g.later)) return true;
  if (g.status && state.sectionHeader !== null) return true; // a section title has no status
  if (g.status && state.current !== null) decide(state.current, g.status, true);
  else if (g.later) doLater();
  else if (g.move) go(g.move);
  else if (g.view && !isNatureReading()) setView(grid() ? tp('te.sc_list') : tp('te.sc_grid'), true);
  else if (g.remark) takeRemarkKey(ctx);
  return true;
}

/**
 * The keyboard (desktop).
 * @param {KeysContext} ctx
 */
function createKeyboard(ctx) {
  const { state, hostName, canEscapeUpload, closeRepo, quit } = ctx;
  function takeKey(/** @type {KeyboardEvent} */ ev) {
    // Modal dialogs (`quit`, `fenetre`, `modalBloc`) manage Escape and Tab in `dialog.js`.
    if (state.leaveOpen || state.windowOpen) return false;
    // Block modal: Left/Right navigate blocks without closing.
    if (state.modalBlock !== null) return takeModalKey(ctx, ev);
    const input = /** @type {HTMLElement | null} */ (typedIn(ev, 'input, textarea, select'));
    // Escape in an input leaves it, without closing the document
    if (ev.key === 'Escape' && input && hostName.contains(input)) { ev.preventDefault(); input.blur(); return true; }
    // Escape closes the file tray (not during sending) before leaving
    if (canEscapeUpload() && ev.key === 'Escape') { ev.preventDefault(); closeRepo(); return true; }
    if (ev.key === 'Escape') { ev.preventDefault(); quit(); return true; }
    if (ev.ctrlKey || ev.metaKey || ev.altKey) return false;
    if (input) return false;
    return takeGridKey(ctx, ev) || takeShortcut(ctx, ev);
  }
  return takeKey;
}

/**
 * The layout mode and the size of the screen.
 * @param {KeysContext} ctx
 */
function createLayout({ state, hostName, bar, placeTray, showBar, openSheet, setReviewMore, drawMenu, draw }) {
  function setMode(/** @type {DeckState['mode']} */ mode) {
    state.mode = mode;
    hostName.dataset.mode = mode;
    if (bar) bar.dataset.mode = mode;
  }

  function resize() {
    const mode = innerWidth >= BUREAU_WIDTH ? 'bureau' : 'mobile';
    if (mode === state.mode) return;
    setMode(mode);
    placeTray();
    // the input of a passage and the selection do not pass from one mode to the other
    showBar(null);
    state.remarksSig = '';
    openSheet(false);
    setReviewMore(false);
    drawMenu();
    draw(true);
  }

  return { setMode, resize };
}

/**
 * the keyboard, the layout mode and the size of the deck screen, and the announcement of the visit when the document opens.
 * @param {KeysContext} ctx
 */
export function createDeckKeys({
  state, visible, openBlockModal, draw, hostName, drawMenu, setReviewMore, openSheet, canEscapeUpload,
  closeRepo, quit, grid, gridGroups, viewsColumns, choose, openInList, block, isNatureReading, decide,
  doLater, go, setView, commentCurrentCardSelection, canWrite, drawRemarks, focusInput, bar, placeTray,
  showBar, tid, docId, signalDoc, drawActions, visitLine,
}) {
  const ctx = {
    state, visible, openBlockModal, draw, hostName, drawMenu, setReviewMore, openSheet, canEscapeUpload,
    closeRepo, quit, grid, gridGroups, viewsColumns, choose, openInList, block, isNatureReading, decide,
    doLater, go, setView, commentCurrentCardSelection, canWrite, drawRemarks, focusInput, bar, placeTray,
    showBar, tid, docId, signalDoc, drawActions, visitLine,
  };
  const takeKey = createKeyboard(ctx);
  const { setMode, resize } = createLayout(ctx);

  /**
   * Once per opening: the visit marks the document, then the line says what was so before.
   * The body is empty.
   */
  async function announceVisit() {
    // every document; the visit marks "opened", it does not file.
    if (!visitOnOpen(state.doc)) return;
    /** @type {Reply<'POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/visit'>} */
    let rep;
    try {
      rep = await api('POST', `/api/v3/ui/threads/${tid}/decks/${docId}/visit`);
    } catch (e) {
      return;
    }
    if (state.unmounted) return;
    recordVisitDocument(tid, docId);
    state.seenAt = new Date().toISOString();
    // opened, if it was not filed (the visit does not file)
    if (!state.human || state.human.state !== 'filed') {
      state.human = { ...(state.human || {}), state: 'open', comment: null, filed_at: null };
      state.humanAt = Date.now();
    }
    if (state.doc) {
      state.doc = { ...state.doc, seen_at: state.seenAt };
      signalDoc();
      drawActions();
    }
    const lib = whatsNewLabel(rep && rep.news);
    if (!lib || state.sinceFeedback) return;
    visitLine.textContent = tp('te.since_visit', { lib });
    visitLine.hidden = false;
  }

  return { takeKey, setMode, resize, announceVisit };
}
