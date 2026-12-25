/*
 * Odea v2 — the user's interface, session-actions.js:
 * Shared session action hub: floating `...` menu (`menuButton`, `doOpenMenu`, `closeMenu`),
 * floating effort popover, `sessionItems` wiring, and re-exports of the sessions read cache
 * & termination strips (`session-actions-core.js`) and action strips (`session-actions-strips.js`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

/** @typedef {import('./session-actions-core.js').ActionSession} ActionSession */
/** @typedef {import('./session-actions-pure.js').SessionActionContext} SessionActionContext */
/** @typedef {Parameters<typeof openFloatingMenu>[0]['fill']} MenuFill */

import { h } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { tp } from '../i18n/i18n-pure.js';
import { openFloatingMenu, positionFloatingMenu } from '../core/menu.js';
import { sessionItems as pureSessionItems } from './session-actions-pure.js';
import { forgetSessions } from './session-actions-core.js';
import { effortStrip } from './session-actions-strips.js';

export { canEndEffect, endEffect, openThreads, humanItems, threadSessionItems, endText } from './session-actions-pure.js';
export { forgetSessions, orphelinesStrip, readScreenSessions, readSessions, strip,
  terminateSessions, terminateStrip } from './session-actions-core.js';
export { batchHandoffStrip, effortStrip, handoffNoteStrip, handoffStrip, openThreadWith,
  renameStrip, threadAAddStrip } from './session-actions-strips.js';
export { welcomeStrip } from './session-welcome.js';

// -- the "..." menu -----------------------------------------------------------------------
//
// Only one menu open at a time, placed on the document (fixed position, under the button):
// the participants card is rebuilt at the thread heartbeat, the Network sheet at each
// reread; the menu does not live in those nodes and does not disappear with them.

/** @type {Awaited<ReturnType<typeof openFloatingMenu>> | null} */
let openMenuCtrl = null;
/** @type {HTMLElement | null} */
let openMenuAnchor = null;

/** @returns {boolean} */
export function menuIsOpen() { return Boolean(openMenuCtrl && openMenuCtrl.isOpen()); }

export function closeMenu() {
  if (openMenuCtrl) openMenuCtrl.close(false);
}

/**
 * The "..." button of a session. `fill()` returns (or promises) `{title, items}` at opening
 * time: the effect of "end" is read again then, not at the rendering of the card.
 * @param {string} label
 * @param {MenuFill} fill
 * @returns {HTMLButtonElement}
 */
export function menuButton(label, fill) {
  /** @type {HTMLButtonElement} */
  const b = h('button', { class: 'gs-more', type: 'button', 'aria-haspopup': 'menu',
    'aria-expanded': 'false', title: tp('gs.actions_on', { nom: label }), 'aria-label': tp('gs.actions_on', { nom: label }) },
    h('span', { 'aria-hidden': 'true', text: '⋯' }));
  b.addEventListener('click', (ev) => {
    ev.stopPropagation();
    if (openMenuCtrl && openMenuCtrl.isOpen() && openMenuAnchor === b) { closeMenu(); return; }
    doOpenMenu(b, fill);
  });
  return b;
}

/**
 * Opens the menu under `anchor`. Items: `{label, aide, danger, desactive, action}` or `'-'`
 * (separator).
 * @param {HTMLElement} anchor
 * @param {MenuFill} fill
 */
export async function doOpenMenu(anchor, fill) {
  closeMenu();
  closeEffort();
  menuAnchor = anchor;
  openMenuAnchor = anchor;
  openMenuCtrl = await openFloatingMenu({
    anchor,
    fill,
    loadingText: tp('gs.loading_lower'),
    unavailableTitle: tp('gs.unavailable'),
    unavailableText: tp('gs.no_answer'),
    onClose: () => {
      openMenuCtrl = null;
      openMenuAnchor = null;
    },
  });
}

// -- the effort panel ---------------------------------------------------------------------

/** @type {ReturnType<typeof openDialog> | null} */
let effortDialog = null;
/** @type {(() => void) | null} */
let effortResize = null;
/** @type {HTMLElement | null} */
let menuAnchor = null; // the anchor of the last opened menu (the "...")

function closeEffort() {
  if (!effortDialog) return;
  const dlg = effortDialog;
  effortDialog = null;
  dlg.close({ restoreFocus: false });
}

/**
 * @param {ActionSession} s
 */
function setEffort(s) {
  closeEffort();
  const b = effortStrip(s, { fermer: closeEffort, apres: forgetSessions });
  const el = h('div', { class: 'gs-menu' }, b);
  effortResize = () => closeEffort();
  window.addEventListener('resize', effortResize);
  effortDialog = openDialog({
    role: 'dialog',
    modal: false,
    label: tp('gs.actions_on', { nom: s.role || s.code || '' }),
    panelEl: el,
    returnFocus: menuAnchor,
    closeOnOutsideClick: true,
    initialFocus: null,
    onClose: () => {
      if (effortResize) window.removeEventListener('resize', effortResize);
      effortResize = null;
      effortDialog = null;
    },
  });
  if (menuAnchor && menuAnchor.isConnected) positionFloatingMenu(el, menuAnchor, { maxWidth: 300 });
  else {
    el.style.setProperty('width', '300px');
    el.style.setProperty('right', '16px');
    el.style.setProperty('bottom', '16px');
  }
  b.focusGeste();
}

/**
 * `sessionItems`, the effort action wired for the three screens (they import it from here).
 * @param {ActionSession | null | undefined} s
 * @param {SessionActionContext} ctx
 * @returns {ReturnType<typeof pureSessionItems>}
 */
export function sessionItems(s, ctx) {
  const c = 'effort' in ctx ? ctx : { ...ctx, effort: s ? () => setEffort(s) : null };
  return pureSessionItems(s, c);
}
