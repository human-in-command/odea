
import { clear, h } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { leaveQuestion } from './decks-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-screen-work.js').DeckDrafts} DeckDrafts */

/**
 * @typedef {{
 *   state: DeckState, openSheet: (open: boolean) => void, leaveScreen: () => void, brs: DeckDrafts, docId: number,
 *   box: HTMLElement, withoutBack: boolean, backB: HTMLElement,
 * }} NavContext
 */

/** @param {NavContext} ctx */
export function createDeckNav({
  state, openSheet, leaveScreen, brs, docId, box, withoutBack, backB,
}) {
  // Push a history entry while mobile sheet is open so Back closes the sheet before leaving
  // (handled in capture phase before the router).
  let backMark = /** @type {string | null} */ (null);
  let backPending = /** @type {(() => void) | null} */ (null);
  const onBackGesture = (/** @type {PopStateEvent} */ ev) => {
    if (backPending) {
      ev.stopImmediatePropagation();
      const then = backPending;
      backPending = null;
      then();
      syncBack();
      return;
    }
    // Ignore popstate landing back on our own entry (e.g. closing the viewer above it).
    if (!backMark || (ev.state && ev.state.deckOver === backMark)) return;
    ev.stopImmediatePropagation();
    backMark = null;
    if (state.sheetOpen) openSheet(false);
    syncBack();
  };
  window.addEventListener('popstate', onBackGesture, true);
  function syncBack() {
    if (state.unmounted || backPending) return;
    const open = state.mode === 'mobile' && state.sheetOpen;
    if (open && !backMark) {
      backMark = `${Date.now()}-${Math.random()}`;
      history.pushState({ ...(history.state || {}), deckOver: backMark }, '', location.href);
    } else if (!open && backMark) {
      backMark = null;
      backPending = () => {};
      history.back();
    }
  }
  function back() {
    state.sheetOpen = false;
    syncBack();
    if (backPending) backPending = leaveScreen; else leaveScreen();
  }

  /** @type {ReturnType<typeof openDialog> | null} */
  let leaveCtrl = null;

  function quit() {
    const q = leaveQuestion(brs.persistent(), brs.blocks(), state.blocks.map((b) => b.id), brs.hasDocument(docId));
    if (!q) { back(); return; }
    if (leaveCtrl && leaveCtrl.isOpen()) leaveCtrl.close({ restoreFocus: false });
    state.leaveOpen = true;
    const stay = h('button', { class: 'btn primary', type: 'button', text: tp('te.stay') });
    const leave = h('button', { class: 'btn', type: 'button', text: tp('te.leave_anyway') });
    stay.addEventListener('click', () => closeLeave());
    leave.addEventListener('click', () => { closeLeave(false); back(); });
    const panel = h('div', { class: 'trv-leave-c' },
      h('p', { class: 'trv-leave-q', id: 'trv-quitter-q', text: q }),
      h('p', { class: 'faint', id: 'trv-quitter-d', text: tp('te.no_persist_warn') }),
      h('div', { class: 'trv-leave-b' }, leave, stay));
    clear(box).append(panel);
    leaveCtrl = openDialog({
      panelEl: panel,
      backdropEl: box,
      role: 'alertdialog',
      modal: true,
      labelledBy: 'trv-quitter-q',
      describedBy: 'trv-quitter-d',
      returnFocus: withoutBack ? null : backB,
      initialFocus: stay,
      closeOnBackdrop: false,
      onClose: () => {
        state.leaveOpen = false;
        leaveCtrl = null;
        clear(box);
      },
    });
  }

  function closeLeave(restoreFocus = true) {
    if (leaveCtrl) {
      leaveCtrl.close({ restoreFocus: restoreFocus && !state.unmounted && !withoutBack });
      return;
    }
    state.leaveOpen = false;
    box.hidden = true;
    clear(box);
  }

  return { onBackGesture, syncBack, back, quit, closeLeave };
}
