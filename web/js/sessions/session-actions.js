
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

// Menu lives on document (fixed position) so heartbeat/reread DOM rebuilds do not destroy it.

/** @type {Awaited<ReturnType<typeof openFloatingMenu>> | null} */
let openMenuCtrl = null;
/** @type {HTMLElement | null} */
let openMenuAnchor = null;

/** @returns {boolean} */
export function menuIsOpen() { return Boolean(openMenuCtrl && openMenuCtrl.isOpen()); }

export function closeMenu() {
  if (openMenuCtrl) openMenuCtrl.close(false);
}

// Re-read "end" effect when opening the menu, not at card render.
/**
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

/** @type {ReturnType<typeof openDialog> | null} */
let effortDialog = null;
/** @type {(() => void) | null} */
let effortResize = null;
/** @type {HTMLElement | null} */
let menuAnchor = null;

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
 * @param {ActionSession | null | undefined} s
 * @param {SessionActionContext} ctx
 * @returns {ReturnType<typeof pureSessionItems>}
 */
export function sessionItems(s, ctx) {
  const c = 'effort' in ctx ? ctx : { ...ctx, effort: s ? () => setEffort(s) : null };
  return pureSessionItems(s, c);
}
