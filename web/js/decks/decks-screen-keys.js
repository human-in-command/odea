
import { api } from '../core/core.js';
import { whatsNewLabel } from '../documents/documents-pure.js';
import { recordVisitDocument } from '../documents/documents-rail-store.js';
import { blockChoices, visitOnOpen, keyStroke } from './decks-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { BUREAU_WIDTH } from './decks-screen-shared.js';
import { remarkKeyTarget } from './decks-fields-pure.js';
import { choiceHolder } from './decks-screen-work.js';
import { onVersion } from './decks-version-pure.js';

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
 *   openSheet: (open: boolean) => void,
 *   canEscapeUpload: () => boolean, closeRepo: () => void, quit: () => void,
 *   choose: (id: number, scroll: boolean) => void,
 *   block: (id: number | null) => ScreenBlock | null, isNatureReading: () => boolean,
 *   decide: (id: number, clicked: string, advance: boolean) => void, doLater: () => void,
 *   go: (direction: number) => void,
 *   commentCurrentCardSelection: () => boolean, canWrite: () => boolean, drawRemarks: () => void,
 *   focusInput: () => void, openInlineField: (id: number) => boolean, bar: HTMLElement | null, placeTray: () => void,
 *   showBar: (selection: null) => void, tid: number, docId: number, signalDoc: () => void,
 *   drawActions: () => void, visitLine: HTMLElement,
 * }} KeysContext
 */

/** The element a key is typed in, or null. @param {KeyboardEvent} ev @param {string} selector */
const typedIn = (ev, selector) => /** @type {Element | null} */ (ev.target instanceof Element ? ev.target.closest(selector) : null);

/**
 * @param {KeysContext} ctx
 * @param {KeyboardEvent} ev
 * @returns {boolean}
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

/** @param {KeysContext} ctx */
function takeRemarkKey({ state, commentCurrentCardSelection, canWrite, block, openBlockModal, openSheet, drawRemarks, focusInput, openInlineField }) {
  if (state.mode === 'bureau' && commentCurrentCardSelection()) return;
  const id = state.sectionHeader != null ? state.sectionHeader : state.current;
  if (!canWrite()) {
    const b = id != null ? block(id) : null;
    if (id != null && b && (b.remarks || []).length > 0) openBlockModal(id);
    return;
  }
  if (id != null) { state.target = id; state.composerSig = ''; }
  const target = remarkKeyTarget({ mode: state.mode, id, archived: id != null && !!block(id)?.archived });
  if (target === 'sheet') openSheet(true);
  else if (target === 'field' && id != null && openInlineField(id)) return;
  else { drawRemarks(); focusInput(); }
}

/**
 * @param {KeysContext} ctx
 * @param {KeyboardEvent} ev
 * @returns {boolean}
 */
function takeShortcut(ctx, ev) {
  const { state, block, isNatureReading, decide, doLater, go } = ctx;
  const g = keyStroke(ev.key, blockChoices(choiceHolder(block(state.current))));
  if (!g) return false;
  if (ev.key === ' ' && typedIn(ev, 'button')) return false;
  ev.preventDefault();
  if (isNatureReading() && (g.status || g.later)) return true;
  // Section headings have no verdict status; swallow verdict shortcut.
  if (g.status && state.sectionHeader !== null) return true;
  if (g.status && state.current !== null) decide(state.current, g.status, true);
  else if (g.later) doLater();
  else if (g.move) go(g.move);
  else if (g.remark) takeRemarkKey(ctx);
  return true;
}

/** @param {KeysContext} ctx */
function createKeyboard(ctx) {
  const { state, hostName, canEscapeUpload, closeRepo, quit } = ctx;
  function takeKey(/** @type {KeyboardEvent} */ ev) {
    // Let dialog.js handle Escape/Tab while leave/window modals are open.
    if (state.leaveOpen || state.windowOpen) return false;
    if (state.modalBlock !== null) return takeModalKey(ctx, ev);
    const input = /** @type {HTMLElement | null} */ (typedIn(ev, 'input, textarea, select'));
    if (ev.key === 'Escape' && input && hostName.contains(input)) { ev.preventDefault(); input.blur(); return true; }
    if (canEscapeUpload() && ev.key === 'Escape') { ev.preventDefault(); closeRepo(); return true; }
    if (ev.key === 'Escape') { ev.preventDefault(); quit(); return true; }
    if (ev.ctrlKey || ev.metaKey || ev.altKey) return false;
    if (input) return false;
    return takeShortcut(ctx, ev);
  }
  return takeKey;
}

/** @param {KeysContext} ctx */
function createLayout({ state, hostName, bar, placeTray, showBar, openSheet, drawMenu, draw }) {
  function setMode(/** @type {DeckState['mode']} */ mode) {
    state.mode = mode;
    hostName.dataset.mode = mode;
    if (bar) bar.dataset.mode = mode;
  }

  let width = innerWidth;
  function resize() {
    const mode = innerWidth >= BUREAU_WIDTH ? 'bureau' : 'mobile';
    if (mode === state.mode) {
      if (mode === 'mobile' && innerWidth !== width) { width = innerWidth; draw(true); }
      return;
    }
    width = innerWidth;
    setMode(mode);
    placeTray();
    // Drop active selection and mobile sheet state when switching desktop/mobile layout.
    showBar(null);
    state.remarksSig = '';
    openSheet(false);
    drawMenu();
    draw(true);
  }

  return { setMode, resize };
}

/** @param {KeysContext} ctx */
export function createDeckKeys({
  state, visible, openBlockModal, draw, hostName, drawMenu, openSheet, canEscapeUpload,
  closeRepo, quit, choose, block, isNatureReading, decide,
  doLater, go, commentCurrentCardSelection, canWrite, drawRemarks, focusInput, openInlineField, bar, placeTray,
  showBar, tid, docId, signalDoc, drawActions, visitLine,
}) {
  const ctx = {
    state, visible, openBlockModal, draw, hostName, drawMenu, openSheet, canEscapeUpload,
    closeRepo, quit, choose, block, isNatureReading, decide,
    doLater, go, commentCurrentCardSelection, canWrite, drawRemarks, focusInput, openInlineField, bar, placeTray,
    showBar, tid, docId, signalDoc, drawActions, visitLine,
  };
  const takeKey = createKeyboard(ctx);
  const { setMode, resize } = createLayout(ctx);

  async function announceVisit() {
    // Record visit for every document: marks opened without filing.
    if (!visitOnOpen(state.doc)) return;
    /** @type {Reply<'POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/visit'>} */
    let rep;
    try {
      rep = await api('POST', onVersion(`/api/v3/ui/threads/${tid}/decks/${docId}/visit`, state.doc?.round));
    } catch (e) {
      return;
    }
    if (state.unmounted) return;
    recordVisitDocument(tid, docId);
    state.seenAt = new Date().toISOString();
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
