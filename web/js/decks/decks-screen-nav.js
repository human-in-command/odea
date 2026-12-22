/*
 * Odea v2 — the user's interface, decks-screen-nav.js:
 * the Back handling of the deck screen on phones: one history entry while something is open over the card (the remark sheet, the review menu), its removal, and the exits (Back, quit, close the leave question).
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { clear, h } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { leaveQuestion } from './decks-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-screen-work.js').DeckLocal} DeckLocal */
/** @typedef {import('./decks-screen-work.js').DeckDrafts} DeckDrafts */

/**
 * @typedef {{
 *   state: DeckState, openSheet: (open: boolean) => void, setReviewMore: (open: boolean) => void,
 *   local: DeckLocal, leaveScreen: () => void, brs: DeckDrafts, docId: number,
 *   box: HTMLElement, withoutBack: boolean, backB: HTMLElement,
 * }} NavContext
 */

/**
 * the Back handling of the deck screen on phones: one history entry while something is open over the card (the remark sheet, the review menu), its removal, and the exits (Back, quit, close the leave question).
 * @param {NavContext} ctx
 */
export function createDeckNav({
  state, openSheet, setReviewMore, local, leaveScreen, brs, docId, box, withoutBack, backB,
}) {
  // -- phones: Back closes what is open over the card (the remark sheet, the other exits)
  // before leaving the deck. A history entry at the same address is set at opening; its
  // removal is handled here before the router (capture listening), like the viewer's.
  let backMark = /** @type {string | null} */ (null); // the mark of our entry, while it is in history
  let backPending = /** @type {(() => void) | null} */ (null); // what follows the removal of our entry, while it is under way
  const onBackGesture = (/** @type {PopStateEvent} */ ev) => {
    if (backPending) {
      ev.stopImmediatePropagation();
      const then = backPending;
      backPending = null;
      then();
      syncBack();
      return;
    }
    // landing on our entry: what closes was opened above it (the viewer)
    if (!backMark || (ev.state && ev.state.deckOver === backMark)) return;
    ev.stopImmediatePropagation();
    backMark = null;
    if (state.sheetOpen) openSheet(false); else setReviewMore(false);
    syncBack();
  };
  window.addEventListener('popstate', onBackGesture, true);
  function syncBack() {
    if (state.unmounted || backPending) return;
    const open = state.mode === 'mobile' && (state.sheetOpen || local.reviewMore);
    if (open && !backMark) {
      backMark = `${Date.now()}-${Math.random()}`;
      history.pushState({ ...(history.state || {}), deckOver: backMark }, '', location.href);
    } else if (!open && backMark) {
      backMark = null;
      backPending = () => {};
      history.back();
    }
  }
  /** Leaves the deck, our history entry removed first (leaving is a step back too). */
  function back() { afterBack(leaveScreen); }
  function afterBack(/** @type {() => void} */ then) {
    state.sheetOpen = false;
    local.reviewMore = false;
    syncBack();
    if (backPending) backPending = then; else then();
  }

  /** @type {ReturnType<typeof openDialog> | null} */
  let leaveCtrl = null;

  /**
   * Leave the document. A draft storage does not keep would be lost on page reload: ask on
   * screen (no browser confirm()); in all other cases, leave.
   */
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

  return { onBackGesture, syncBack, back, afterBack, quit, closeLeave };
}
